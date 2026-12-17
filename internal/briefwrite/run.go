package briefwrite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/check"
	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/outfile"
	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/prompt"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// role is the run role of a brief-writing call, and the name of the seat that
// fills it.
const role = "brief-writer"

// Lane is where the brief-writer seat runs: its harness, model, effort and the
// actor name the ledger records.
type Lane struct {
	Harness string
	Model   string
	Effort  string
	Actor   string
}

// PromptSeat is the brief-writer seat as the prompt builder needs it. The
// caller fills it, because it cannot name the prompt package's own seat type.
type PromptSeat struct {
	Position string
	Duties   string
	Profile  string
	TextRule string
}

// Result is the outcome of one brief-writing call: the task id, and, once the
// brief is at the output, the output path, its sha256 and its size in bytes.
type Result struct {
	ID    string
	Out   string
	SHA   string
	Bytes int
}

// Run runs one brief-writing call after the caller parsed the arguments, read
// and refused the input, and passed its own CheckOut.
//
// It takes the output lock before anything else, so a second call on one output
// refuses even when both calls already passed CheckOut. Under the lock it checks
// the output again, and in fix mode it checks that the brief still holds the
// bytes the caller read, so a second fix on one brief cannot overwrite the first
// from stale input. Then it creates the task row, stores the request on it,
// records the task id on the lock and sets the task to working.
//
// From that row Run goes on to the branch, the worktree, the scratch folder,
// the pane, the run row and the dispatch, then waits for the seat's report
// and, on one, checks the draft, moves it to the output, closes the task and
// removes its pane, worktree, branch and scratch folder. The lock is held until
// Run returns. An output inside the worktrees folder or the scratch root is
// refused before the task row, because the cleanup removes both. Every failure
// after the task row stops the task (see stop). Run records no OK, opens no
// decision and launches no run.
func Run(ctx context.Context, d Deps, repo string, lane Lane, seat PromptSeat, rules string, req Request, in Inputs) (res Result, err error) {
	held, err := lock.Take(req.Out)
	if err != nil {
		return Result{}, err
	}
	defer func() {
		if releaseErr := held.Release(); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()

	// The caller's CheckOut can be stale: another call may have moved its
	// output between that check and the lock. This one wins the lock and sees
	// the output, so a refusal here leaves the output as it was.
	if err := CheckOut(req); err != nil {
		return Result{}, err
	}
	if err := check.CheckOutTrees(req.Out, d.WorktreesDir, scratch.Root(repo)); err != nil {
		return Result{}, err
	}

	if req.Mode == ModeFix {
		sha, err := FileSHA256(req.Brief)
		if err != nil {
			return Result{}, err
		}
		if sha != check.Sum([]byte(in.Brief)) {
			return Result{}, fmt.Errorf("brief write: the brief %s changed after it was read; call brief write again", req.Brief)
		}
	}

	id, err := d.Ledger.NewTask("brief write: "+filepath.Base(inputPath(req)), "one-shot", "")
	if err != nil {
		return Result{}, err
	}
	// The kind is stored first, so a task that stops at any later step still
	// reads as a brief task. The pane starts in the worktree, so a path relative
	// to the caller's folder would name another file there or none at all. Out
	// stays as the caller gave it for every step of this process; the stored
	// output is absolute, because Abandon takes its lock from another folder.
	// It is joined as raw text, never cleaned, so it names the lock Take made.
	absReq, err := absInputs(req)
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	absOut, err := rawAbs(req.Out)
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	stored, err := json.Marshal(storedRequest{
		Kind:  storedKind,
		Mode:  string(absReq.Mode),
		From:  absReq.From,
		Brief: absReq.Brief,
		Fix:   absReq.Fix,
		Out:   absOut,
	})
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	if err := d.Ledger.SetTaskRequest(id, string(stored), filepath.Join(d.WorktreesDir, id)); err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	// The client pid registers the task with a detached start's parent, which
	// waits for a new task with its child's pid; the kind is stored by then.
	if err := d.Ledger.SetClientPID(id, os.Getpid()); err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	if err := held.SetTask(id); err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return Result{ID: id}, stop(ctx, d, id, seatRun{}, err)
	}
	sr, err := dispatch(ctx, d, repo, id, lane, seat, rules, absReq, in)
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, err)
	}
	return finish(ctx, d, repo, id, req, in, sr)
}

// seatRun is what dispatch leaves for the wait and the cleanup: the pane, the
// run row, the branch, the worktree and the draft path in the scratch folder.
type seatRun struct {
	pane   string
	run    int64
	branch string
	wtDir  string
	draft  string
}

// dispatch takes a task from its stored request to the dispatch event: the
// branch, the worktree, the scratch folder, the prompt and the argv, then the
// pane, its label, the command, the run row and the dispatch event. Every write
// the seat may read is made before the pane starts, and the run row only after
// its command runs. It returns what the wait and the cleanup need, and on a
// failure the part that exists so far, which the stop reads. A git,
// scratch-folder or herdr failure is marked outside, as the flow marks it.
func dispatch(ctx context.Context, d Deps, repo, id string, lane Lane, seat PromptSeat, rules string, req Request, in Inputs) (seatRun, error) {
	var sr seatRun
	branch := "t/" + id + "-brief-write"
	if err := d.Ledger.SetBranch(id, branch); err != nil {
		return sr, err
	}
	wtDir := filepath.Join(d.WorktreesDir, id)
	base := d.BaseBranch
	if base == "" {
		cur, err := d.Git.CurrentBranch(repo)
		if err != nil {
			return sr, outsideError{err}
		}
		base = cur
	}
	if err := d.Git.AddWorktree(repo, wtDir, branch, base); err != nil {
		return sr, outsideError{err}
	}
	sr.wtDir = wtDir

	scratchDir, err := scratch.Create(repo, id)
	if err != nil {
		return sr, outsideError{err}
	}
	text, err := prompt.Build(prompt.Seat(seat), promptTask(d, id, wtDir, scratchDir, req, in), rules)
	if err != nil {
		return sr, err
	}
	argv, err := harness.Build(d.Harnesses[lane.Harness], harness.Opts{
		Model:  lane.Model,
		Effort: lane.Effort,
		Prompt: text,
	})
	if err != nil {
		return sr, err
	}
	argv = scratch.WithEnv(argv, scratchDir)

	pane, err := d.Herdr.NewPane(ctx, wtDir)
	if err != nil {
		return sr, outsideError{err}
	}
	sr.pane = pane
	label := id + " " + role
	if err := d.Herdr.Rename(ctx, pane, label); err != nil {
		warn := fmt.Sprintf("warning: pane %s not labeled %q: %v", pane, label, err)
		if err := d.Ledger.AddEvent(id, "watchdog", warn); err != nil {
			return sr, err
		}
	}
	if err := d.Herdr.RunCommand(ctx, pane, argv); err != nil {
		return sr, outsideError{err}
	}
	if sr.run, err = d.Ledger.StartRun(id, role, lane.Harness, lane.Model, pane, lane.Actor); err != nil {
		return sr, err
	}
	line := fmt.Sprintf("seat %s on %s %s", role, lane.Harness, lane.Model)
	if err := d.Ledger.AddEvent(id, "dispatch", line); err != nil {
		return sr, err
	}
	sr.branch, sr.draft = branch, filepath.Join(scratchDir, "brief.md")
	return sr, nil
}

// finish takes a dispatched call from the worker report to the closed task: the
// report wait, EndRun done, the report event, Draft, Move, the close event and
// the status, then the cleanup, with Run's deferred Release last. A worker
// report present when the wait reads wins, even after the deadline. The output
// changes only at Move, and a cleanup error is joined with the Result kept.
// Every other failure stops the task, after the move with the full Result.
func finish(ctx context.Context, d Deps, repo, id string, req Request, in Inputs, sr seatRun) (Result, error) {
	timeout := d.WorkerTimeout
	if timeout <= 0 {
		timeout = DefaultWorkerTimeout
	}
	waitCtx, cancel := context.WithTimeoutCause(ctx, timeout, errWorkerTimeout)
	defer cancel()
	rep, err := report.Wait(waitCtx, d.ReportDir, id, "", d.Poll)
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, waitFailure(waitCtx, timeout, err))
	}
	// The run is over once its report is read, as the flow ends a writer run.
	if err := d.Ledger.EndRun(sr.run, "done", ""); err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, err)
	}
	sr.run = 0 // a later stop leaves the run done
	if err := d.Ledger.AddEvent(id, "report", rep); err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, err)
	}
	inputSHA := ""
	if req.Mode == ModeFix {
		// in.Brief holds the bytes Run checked under the lock, so its sum is the
		// input brief's.
		inputSHA = check.Sum([]byte(in.Brief))
	}
	draft, err := Draft(sr.draft, req.Mode == ModeFix, inputSHA)
	if err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, err)
	}
	if err := outfile.Move(draft, req.Out); err != nil {
		return Result{ID: id}, stop(ctx, d, id, sr, err)
	}
	res := Result{ID: id, Out: req.Out, SHA: check.Sum(draft), Bytes: len(draft)}
	if err := d.Ledger.AddEvent(id, "close", req.Out); err != nil {
		return res, stop(ctx, d, id, sr, err)
	}
	if err := d.Ledger.SetStatus(id, "closed"); err != nil {
		return res, stop(ctx, d, id, sr, err)
	}
	var paneErr, worktreeErr, scratchErr error
	if !d.KeepPanes {
		paneErr = closePane(ctx, d, sr.pane)
	}
	worktreeErr = d.Git.RemoveWorktree(repo, sr.wtDir, sr.branch)
	scratchErr = scratch.Remove(repo, id)
	return res, errors.Join(paneErr, worktreeErr, scratchErr)
}

// storedKind is the kind of a brief-writing call's stored request.
const storedKind = "brief-write"

// storedRequest is the request a brief-writing call stores on its task. Its
// kind marks the task as a brief-writing call, so resume and continue can refuse
// it and name a fresh `anjir2 brief write` call instead.
type storedRequest struct {
	Kind  string `json:"kind"`
	Mode  string `json:"mode"`
	From  string `json:"from,omitempty"`
	Brief string `json:"brief,omitempty"`
	Fix   string `json:"fix,omitempty"`
	Out   string `json:"out"`
}

// absInputs makes the input paths absolute in the caller's folder. Parse keeps
// them as given, and an empty field is skipped. A decision id is not a path and
// stays as it is.
func absInputs(req Request) (Request, error) {
	var err error
	if req.Mode == ModeNew {
		if req.From, err = absPath(req.From); err != nil {
			return req, err
		}
		return req, nil
	}
	if req.Brief, err = absPath(req.Brief); err != nil {
		return req, err
	}
	if !check.IsDecisionID(req.Fix) {
		if req.Fix, err = absPath(req.Fix); err != nil {
			return req, err
		}
	}
	return req, nil
}

// absPath returns the absolute form of path, or path itself when it is empty.
func absPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	return filepath.Abs(path)
}

// promptTask builds the task the prompt describes, with the paths after
// absInputs. The decision case is checked first, so a decision fix prints no fix
// list.
func promptTask(d Deps, id, wtDir, scratchDir string, req Request, in Inputs) prompt.Task {
	task := prompt.Task{
		ID:       id,
		Worktree: wtDir,
		Draft:    filepath.Join(scratchDir, "brief.md"),
		Exe:      d.Exe,
		Fix:      req.Mode == ModeFix,
		Note:     req.From,
		Brief:    req.Brief,
	}
	if in.Decision != nil {
		task.DecisionID = req.Fix
		task.DecisionAnswer = in.Decision.Answer
	} else if req.Mode == ModeFix {
		task.FixList = req.Fix
	}
	return task
}

// inputPath is the file a call reads: the design note of new mode, the brief of
// fix mode. It names the task, and the prompt quotes it.
func inputPath(req Request) string {
	if req.Mode == ModeFix {
		return req.Brief
	}
	return req.From
}
