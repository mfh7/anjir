package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/report"
)

// recordRequest stores what a resume needs before the agent is launched: the
// request as JSON, the worktree path, and the pid of the client process. A
// Request holds no secret (no key, no token), so its JSON goes into the ledger
// as it is. It goes through storeTaskRequest, so a test can fail the store.
func (d Deps) recordRequest(id, worktree string, r Request) error {
	encoded, err := encodeRequest(r)
	if err != nil {
		return err
	}
	if err := d.storeTaskRequest()(id, encoded, worktree); err != nil {
		return err
	}
	return d.Ledger.SetClientPID(id, d.pid())
}

// pid returns the pid of the client process that runs the task.
func (d Deps) pid() int {
	if d.PID != nil {
		return d.PID()
	}
	return os.Getpid()
}

// clientAlive is the source of client liveness a resume uses: the fake or
// override d carries, else proc.Alive.
func (d Deps) clientAlive() func(pid int) bool {
	if d.ClientAlive != nil {
		return d.ClientAlive
	}
	return proc.Alive
}

// resumeRefused prefixes every refusal in the ledger and in the returned
// error, so a refusal is recognisable wherever it is read.
const resumeRefused = "resume refused: "

// Resume picks a task up again after the client that ran it died while the
// writer's pane lived on. It reads the task, its stored request and worktree,
// and PlanResume; only the writer stage continues. It records the new client
// pid, records a dispatch event, adopts the running writer run as it is (no
// new run, pane or worktree), sets the task working, and then follows exactly
// the path Run follows from the wait for the writer's report: the same stall
// guard, timeout, test and scope gate, review, diffstat, land and cleanup.
//
// Every other state is refused: a live or unknown client, a reviewer stage, a
// dead pane, a report already filed, several running runs, a task that is not
// working, an unknown task, a task without a stored request. A refusal
// launches nothing, opens no pane, touches no worktree and changes no status;
// it records one escalate event on the task and returns
// "resume refused: <reason>".
func Resume(ctx context.Context, d Deps, repo string, p config.Project, id string) (string, error) {
	d.Roles = rolesOf(p)
	d.landApply = p.Land.Mode == config.LandApply
	if id == "" {
		return "", errors.New(resumeRefused + "task id is empty")
	}
	task, err := d.Ledger.Task(id)
	if err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("task %s cannot be read: %v", id, err))
	}
	encoded, worktree, ok, err := d.Ledger.TaskRequest(id)
	if err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("the stored request of %s cannot be read: %v", id, err))
	}
	if !ok {
		return id, d.refuseResume(id, fmt.Sprintf("task %s has no stored request; it was not started by anjir2 run", id))
	}
	if worktree == "" {
		return id, d.refuseResume(id, fmt.Sprintf("task %s has no stored worktree; nothing to resume in", id))
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("the stored request of %s is unreadable: %v", id, err))
	}
	// A merge request cannot be resumed in apply mode: apply commits nothing in
	// the worktree, so its merge has nothing to conclude or land. The check runs
	// before the plan, the claim and any pane.
	if d.landApply && r.MergeSHA != "" {
		return id, d.refuseResume(id, "a stored merge request cannot be resumed in apply mode; run the merge in squash mode")
	}
	// An adopted merge whose abort is not recorded may still be mid-merge in the
	// main checkout, so the resume is refused before the plan, the claim and any
	// pane. With the abort recorded the task resumes as an ordinary merge task.
	if r.AdoptMerge {
		events, err := d.Ledger.Events(id)
		if err != nil {
			return id, d.refuseResume(id, fmt.Sprintf("the events of %s cannot be read: %v", id, err))
		}
		if !adoptAborted(events) {
			return id, d.refuseResume(id, adoptPending(r.MergeSHA).Error())
		}
	}
	// The spec tier cannot be resumed in M3: its children are tasks of their
	// own, and the parent has no writer stage to pick up. A child task is an
	// ordinary task and resumes like one.
	if r.tier() == TierSpec {
		return id, d.refuseResume(id, "the spec tier cannot be resumed in M3")
	}
	if strings.TrimSpace(r.TestCmd) != "" {
		p.TestCmd = strings.TrimSpace(r.TestCmd)
	}
	r = d.withProjectRules(p, r)

	runs, err := d.Ledger.Runs(id)
	if err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("the runs of %s cannot be read: %v", id, err))
	}
	clientPID, _, err := d.Ledger.ClientPID(id)
	if err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("the client pid of %s cannot be read: %v", id, err))
	}

	plan := PlanResume(PlanInput{
		Task:        task,
		Runs:        runs,
		ClientPID:   clientPID,
		ClientAlive: d.clientAlive(),
		PaneState: func(pane string) (PaneStatus, error) {
			st, err := d.Herdr.PaneState(ctx, pane)
			return PaneStatus{Exists: st.Exists, HasAgent: st.HasAgent}, err
		},
		Worktree:     worktree,
		WriterSeat:   d.writerSeat(r),
		ReviewerSeat: d.reviewerSeat(r),
		Reports:      func(task, role string, since time.Time) bool { return report.Filed(d.ReportDir, task, role, since) },
	})
	// Only the writer stage is resumed. A reviewer stage cannot be picked up in
	// M3: the ledger and the inbox do not say which review round a report
	// answers, so the verdict round cannot be inferred and the review would be
	// run twice. The refusal leaves the reviewer and its pane untouched.
	if plan.Stage != StageWriter {
		return id, d.refuseResume(id, plan.Reason)
	}
	// A resume runs the writer's whole stage chain, review included, so it
	// would give the fix round after a blocking verification a second review
	// and fix (D-577). That writer is refused.
	events, err := d.Ledger.Events(id)
	if err != nil {
		return id, d.refuseResume(id, fmt.Sprintf("the events of %s cannot be read: %v", id, err))
	}
	if verifyFixAt(events) > 0 {
		return id, d.refuseResume(id, "the running writer is the fix round after a blocking verification, which resume cannot pick up; "+verifyFixSpent(id))
	}

	base := p.BaseBranch
	if base == "" {
		base, err = d.Git.CurrentBranch(repo)
		if err != nil {
			return id, d.refuseResume(id, fmt.Sprintf("find base branch: %v", err))
		}
	}

	t := &taskState{
		id:     id,
		repo:   repo,
		base:   base,
		branch: task.Branch,
		dir:    worktree,
		pane:   plan.Pane,
		run:    plan.RunID,
		req:    r,
		p:      p,
		runs:   newRunBook(d.Ledger),
	}
	// Ownership is claimed atomically before anything is adopted or recorded: a
	// second Resume that planned from the same stored pid loses here, so it
	// cannot adopt the writer's run, file a second dispatch or land the work
	// twice. The claim is the compare-and-swap of client_pid from the pid the
	// plan read to this client's pid.
	claimed, err := d.Ledger.ClaimClientPID(id, clientPID, d.pid())
	if err != nil {
		return id, fmt.Errorf("%sclaim the task: %w", resumeRefused, err)
	}
	if !claimed {
		// Nothing belongs to this client: no event, no finalization, no pane and
		// no worktree is touched.
		return id, errors.New(resumeRefused + "another client took the task")
	}

	// The writer's run keeps going: it is adopted as it is, with its harness,
	// model, actor and start time, so the watchdog still sees one run. The
	// Claude home recorded beside that run is the home the pane really runs
	// with: carry it, so a later fix run records it even when this process
	// resolves another one (WATCHHOME).
	t.runs.adopt(plan.RunID)
	if v, ok, err := d.Ledger.Setting(ledger.RunClaudeHomeKey(plan.RunID)); err == nil && ok {
		t.writerHome = v
	}
	if v, ok, err := d.Ledger.Setting(ledger.RunSessionKey(plan.RunID)); err == nil && ok {
		t.session = v
	}
	note := t.noter(d)

	if err := note("dispatch", fmt.Sprintf("resume: reattached to the writer on pane %s", plan.Pane)); err != nil {
		return id, t.fail(ctx, d, err.Error(), err)
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), err)
	}
	return t.finish(ctx, d)
}

// refuseResume records the refusal as one escalate event on the task and
// returns the error Resume returns. A refusal that repeats the newest event of
// the task, an escalate with the same line, is the same episode and writes
// nothing: the user sees one row per episode, not one per attempt.
func (d Deps) refuseResume(id, reason string) error {
	line := resumeRefused + reason
	// The ledger keeps the first maxEventRunes runes of an event line, so the
	// dedupe key must be cut the same way: a full-length line never equals the
	// row it was stored as, and the same refusal would be written again.
	stored := eventLine(line)
	if !d.refusalRecorded(id, stored) {
		if err := d.Ledger.AddEvent(id, "escalate", stored); err != nil {
			return fmt.Errorf("%s; record escalate event: %w", line, err)
		}
	}
	return errors.New(line)
}

// refusalDiagnostic reports whether an escalate line only reports a refusal,
// not a stop: refuseResume writes it and changes neither the status nor the
// stop pair before it.
func refusalDiagnostic(line string) bool {
	return strings.HasPrefix(line, resumeRefused)
}

// maxEventRunes is the longest event line the ledger keeps of every kind but
// report: AddEvent stores the first maxEventRunes runes of such a line, so every
// dedupe key is cut the same way.
// It is long enough for a whole recovery refusal, so the ledger keeps the
// instructions a user has to follow, not a cut that loses them.
const maxEventRunes = 1000

// eventLine cuts line to the length the ledger stores.
func eventLine(line string) string {
	runes := []rune(line)
	if len(runes) > maxEventRunes {
		return string(runes[:maxEventRunes])
	}
	return line
}

// refusalRecorded reports whether line is already the newest event of the
// task. A failure to read the events is not recorded: the refusal still fails
// closed, and the caller writes its row.
func (d Deps) refusalRecorded(id, line string) bool {
	events, err := d.Ledger.Events(id)
	if err != nil || len(events) == 0 {
		return false
	}
	last := events[len(events)-1]
	return last.Kind == "escalate" && last.Line == line
}

// encodeRequest renders a request as the JSON the ledger stores for a resume.
func encodeRequest(r Request) (string, error) {
	encoded, err := json.Marshal(r)
	if err != nil {
		return "", fmt.Errorf("encode request: %w", err)
	}
	return string(encoded), nil
}
