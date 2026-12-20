package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/handseat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// SeatOpenRequest is one `anjir2 seat open`: the task, the reviewing seat and
// the prompt file, with optional lane overrides.
type SeatOpenRequest struct {
	Task       string
	Seat       string
	PromptFile string
	Harness    string
	Model      string
	Effort     string
	Decision   string
	NoWatchdog bool
}

// SeatOpen opens a reviewing seat by hand on a stopped or done task. The seat
// runs as a hand run, so the watchdog watches it and close ends it.
func (a *App) SeatOpen(ctx context.Context, repo string, req SeatOpenRequest) error {
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()

	task, err := l.Task(req.Task)
	if err != nil {
		return err
	}
	encoded, worktree, _, err := l.TaskRequest(req.Task)
	if err != nil {
		return err
	}
	seat, ok := p.Seat(req.Seat)
	if !ok {
		return fmt.Errorf("seat open: unknown seat %q; the seats are %s", req.Seat, strings.Join(p.SeatNames(), ", "))
	}
	writerSeat := writerSeatOf(encoded, p.Role(config.RoleWriter))
	if err := handseat.CheckSeat(seat, writerSeat); err != nil {
		return err
	}
	var stored *flow.Request
	if seat.Does == config.DoesWrite && encoded != "" {
		var r flow.Request
		if err := json.Unmarshal([]byte(encoded), &r); err != nil {
			return fmt.Errorf("seat open: the stored request of %s is unreadable: %w", req.Task, err)
		}
		stored = &r
	}
	writer := lastWriterRun(l, req.Task, writerSeat)
	// A reviewing seat outside the reviewer role picks and falls back in its own
	// lanes, never on the task writer's model (D-2634).
	var skip *flow.Lane
	if writer != nil && seat.Does == config.DoesReview {
		skip = &flow.Lane{Harness: writer.Harness, Model: writer.Model}
	}
	lane, actor, err := a.handLane(ctx, l, p, seat, flow.Lane{Harness: req.Harness, Model: req.Model, Effort: req.Effort}, skip, func() error {
		return fmt.Errorf("seat open: seat %q has no lane: pass --harness and --model with --decision D-n, set seat.%s.harness, or set harness under [seats.%s] in .anjir2/project.toml", seat.Name, seat.Name, seat.Name)
	})
	if err != nil {
		return err
	}
	if err := checkSeatModels(p, seat.Name, lane); err != nil {
		return err
	}
	if err := checkModelTime(p, lane, time.Now()); err != nil {
		return err
	}
	overrides := seatOpenOverrides(req)
	table, err := a.harnessTable()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("seat open: find executable: %w", err)
	}
	d := handseat.Deps{
		Ledger:    l,
		Herdr:     a.herdrClient(repo),
		Git:       flow.Gitx{},
		Harnesses: table,
		Exe:       exe,
		CheckDecision: func(given []handseat.Override, decision string) error {
			id, err := checkOverrideDecision(l, overrideRequest(given), decision)
			if err != nil {
				return err
			}
			role := config.RoleReviewer
			if seat.Does == config.DoesWrite {
				role = config.RoleWriter
			}
			return checkOverrideSeat(l, p, id, seat.Name, role)
		},
		SameModel: func(writer, reviewer config.Lane) bool { return lanekeys.SameModel(writer, reviewer) },
		Stderr:    a.stderr(),
	}
	in := handseat.Input{
		Repo:       repo,
		Task:       task,
		Worktree:   worktree,
		Seat:       seat,
		Lane:       lane,
		Actor:      actor,
		Writer:     writer,
		WriterSeat: writerSeat,
		Stored:     stored,
		Overrides:  overrides,
		Decision:   req.Decision,
		PromptFile: req.PromptFile,
	}
	if err := handseat.Open(ctx, in, d); err != nil {
		return err
	}
	if req.NoWatchdog {
		return nil
	}
	stall := time.Duration(p.StallAfterMinutes) * time.Minute
	if a.opts.StallAfter > 0 {
		stall = a.opts.StallAfter
	}
	a.ensureWatchdog(l, repo, exe, stall)
	return nil
}

// seatOpenOverrides lists the lane flags of a seat open that carry a value.
func seatOpenOverrides(req SeatOpenRequest) []handseat.Override {
	var out []handseat.Override
	for _, o := range []handseat.Override{
		{Flag: "--harness", Value: req.Harness},
		{Flag: "--model", Value: req.Model},
		{Flag: "--effort", Value: req.Effort},
	} {
		if o.Value != "" {
			out = append(out, o)
		}
	}
	return out
}

// overrideRequest is the flow request the run override check reads: the same
// flags in the same fields.
func overrideRequest(overrides []handseat.Override) flow.Request {
	var req flow.Request
	for _, o := range overrides {
		switch o.Flag {
		case "--harness":
			req.Harness = o.Value
		case "--model":
			req.Model = o.Value
		case "--effort":
			req.Effort = o.Value
		}
	}
	return req
}

// writerSeatOf is the writer seat the stored request names, else fallback.
func writerSeatOf(encoded, fallback string) string {
	if encoded == "" {
		return fallback
	}
	var stored flow.Request
	if json.Unmarshal([]byte(encoded), &stored) != nil || stored.Seat == "" {
		return fallback
	}
	return stored.Seat
}

// lastWriterRun is the task's newest flow run of the writer seat, or nil.
func lastWriterRun(l *ledger.Ledger, task, writerSeat string) *ledger.Run {
	runs, err := l.Runs(task)
	if err != nil {
		return nil
	}
	var found *ledger.Run
	for i := range runs {
		if runs[i].Role == writerSeat && runs[i].Origin != ledger.OriginHand {
			found = &runs[i]
		}
	}
	return found
}

// endHandRuns ends the running hand runs of a task as closed and closes their
// panes; a herdr failure is one warning. It returns the number it ended.
func (a *App) endHandRuns(l *ledger.Ledger, repo, task string) (int, error) {
	panes, err := l.EndHandRuns(task, "", "closed")
	if err != nil {
		return 0, fmt.Errorf("close: end the hand runs of %s: %w", task, err)
	}
	hc := a.herdrClient(repo)
	for _, pane := range panes {
		if pane == "" {
			continue
		}
		if err := closeHandPane(hc, pane); err != nil {
			fmt.Fprintf(a.stderr(), "anjir2: warning: close pane %s (hand run of %s): %v\n", pane, task, err)
		}
	}
	a.removeReviewTree(l, repo, task, 0)
	return len(panes), nil
}

// removeReviewTree removes the review worktree and branch of a done hand task
// when this feature made it and no other run still uses it.
func (a *App) removeReviewTree(l *ledger.Ledger, repo, task string, except int64) {
	t, err := l.Task(task)
	if err != nil || t.Status != "done" {
		return
	}
	events, err := l.Events(task)
	if err != nil {
		return
	}
	made := false
	for _, e := range events {
		if e.Kind == "dispatch" && strings.HasPrefix(e.Line, handseat.ReviewTreeEventPrefix) {
			made = true
			break
		}
	}
	if !made {
		return
	}
	if otherRunRunning(l, task, except) {
		fmt.Fprintf(a.stderr(), "anjir2: %s: another run still uses the review worktree; leaving it\n", task)
		return
	}
	_, worktree, _, err := l.TaskRequest(task)
	if err != nil || strings.TrimSpace(worktree) == "" {
		return
	}
	if err := gitx.RemoveLandWorktree(repo, worktree, handseat.ReviewBranch(task)); err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: warning: remove the review worktree %s: %v\n", worktree, err)
	}
}

// otherRunRunning reports whether a run of task is running, other than except.
func otherRunRunning(l *ledger.Ledger, task string, except int64) bool {
	runs, err := l.Runs(task)
	if err != nil {
		return false
	}
	for _, run := range runs {
		if run.Status == "running" && run.ID != except {
			return true
		}
	}
	return false
}

// closeHandRuns ends the hand runs a close may end. A done task with one stays
// done and is reported; any other status is left to CloseTask as today.
func (a *App) closeHandRuns(l *ledger.Ledger, repo string, t ledger.Task) (bool, error) {
	switch t.Status {
	case "open", "stopped", "done":
	default:
		return false, nil
	}
	n, err := a.endHandRuns(l, repo, t.ID)
	if err != nil {
		return false, err
	}
	if t.Status == "done" && n > 0 {
		fmt.Fprintf(a.stderr(), "%s is done and stays done; ended %d hand run(s)\n", t.ID, n)
		return true, nil
	}
	return false, nil
}

// closeTask is Close's work: end the hand runs a close may end, then close the
// task as before. A done task with a running hand run stays done. A blank
// reason is refused before anything changes. An open or working
// brief-writing task goes through its output's lock first
// (briefwrite.Abandon): a live call refuses the close, and a task its dead
// client left working is stopped, so it can be closed; its output stays.
func (a *App) closeTask(repo, taskID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("close: reason is empty")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	t, err := l.Task(taskID)
	if err != nil {
		return err
	}
	if t.Status == "open" || t.Status == "working" {
		// Abandon ends every running run, so no hand run is left for below.
		if err := briefwrite.Abandon(l, taskID, reason); err != nil {
			return err
		}
	}
	done, err := a.closeHandRuns(l, repo, t)
	if err != nil {
		return err
	}
	if done {
		a.closeHandPanes(l, repo, taskID)
		return nil
	}
	if err := l.CloseTask(taskID, reason); err != nil {
		return err
	}
	a.closeHandPanes(l, repo, taskID)
	if err := a.closeScratch(l, repo, taskID); err != nil {
		return err
	}
	a.removeTicketWork(l, repo, taskID)
	return nil
}

// endReportedHandRun ends the newest running hand run the report answers as
// done: a worker report the writer seat's run, a reviewer report a reviewer's.
func (a *App) endReportedHandRun(l *ledger.Ledger, repo, task, role, text string) error {
	if role != "" && role != "reviewer" {
		return nil
	}
	runs, err := l.Runs(task)
	if err != nil {
		return err
	}
	var running []int
	for i := range runs {
		if runs[i].Status == "running" && runs[i].Origin == ledger.OriginHand {
			running = append(running, i)
		}
	}
	if len(running) == 0 {
		return nil
	}
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if role == "" {
		encoded, _, _, err := l.TaskRequest(task)
		if err != nil {
			return err
		}
		writerSeat := writerSeatOf(encoded, p.Role(config.RoleWriter))
		for i := len(running) - 1; i >= 0; i-- {
			run := runs[running[i]]
			if run.Role == writerSeat {
				if err := l.EndRun(run.ID, "done", ""); err != nil {
					return err
				}
				a.queueHandNotice(l, task, run.Role, role, text)
				a.removeReviewTree(l, repo, task, run.ID)
				return nil
			}
		}
		return nil
	}
	for i := len(running) - 1; i >= 0; i-- {
		run := runs[running[i]]
		seat, ok := p.Seat(run.Role)
		if ok && seat.Does == config.DoesReview {
			if err := l.EndRun(run.ID, "done", ""); err != nil {
				return err
			}
			a.queueHandNotice(l, task, run.Role, role, text)
			a.removeReviewTree(l, repo, task, run.ID)
			return nil
		}
	}
	return nil
}
