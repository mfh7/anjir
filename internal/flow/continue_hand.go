package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The two dispatch lines a hand writer leaves: the seat open's base and the
// flow's own commit of the hand writer's work.
const (
	handWriterPrefix = "hand writer "
	handCommitPrefix = "hand commit: from "
)

// planHandContinue is the continue entry after a hand writer: the newest run is
// a done hand run of the writer seat. It skips the cause and clean checks.
func planHandContinue(in ContinueInput, crash bool) (ContinuePlan, bool) {
	run, ok := newestRun(in.Runs)
	if !ok || run.Origin != ledger.OriginHand || run.Status != "done" {
		return ContinuePlan{}, false
	}
	if in.Request.Seat == "" || run.Role != in.Request.Seat {
		return ContinuePlan{}, false
	}
	refuse := func(format string, args ...any) (ContinuePlan, bool) {
		return ContinuePlan{Reason: fmt.Sprintf(format, args...), HandWriter: true}, true
	}
	if in.Request.tier() == TierSpec {
		return refuse("the spec tier cannot be continued; its tickets run as tasks of their own")
	}
	if !in.HasRequest {
		return refuse("task %s has no stored request; it was not started by anjir2 run", in.Task.ID)
	}
	if in.Worktree == "" {
		return refuse("task %s has no stored worktree; nothing to continue in", in.Task.ID)
	}
	if !in.WorktreeExists {
		return refuse("the worktree %s is missing", in.Worktree)
	}
	for _, r := range in.Runs {
		if r.Status == "running" {
			if crash {
				return refuse("run %d (%s) is still running; a dead client with a running run is anjir2 resume's case", r.ID, r.Role)
			}
			return refuse("run %d (%s) is still running", r.ID, r.Role)
		}
	}
	if in.Continues >= continueLimit {
		return refuse("continue is limited to %d; this task already used %d", continueLimit, in.Continues)
	}

	base, baseID, ok := handBase(in.Events)
	if !ok {
		return refuse("the hand writer's base sha cannot be read")
	}
	if in.Tip == base {
		if in.WorktreeClean {
			return refuse("the hand writer changed nothing")
		}
		return fillFixRounds(in, ContinuePlan{Next: NextHandCommit, HandWriter: true}), true
	}
	if !in.WorktreeClean {
		return refuse("the hand writer committed; nothing lands that the flow did not commit")
	}
	commitID, ok := handCommitAfter(in.Events, baseID)
	if !ok {
		return refuse("the hand writer committed; nothing lands that the flow did not commit")
	}
	cp, ok := checkpointAfter(in.Events, commitID)
	if !ok {
		return fillFixRounds(in, ContinuePlan{Next: NextHandCommit, HandWriter: true}), true
	}
	if cp.SHA != in.Tip {
		return refuse("the branch tip %s differs from the last checkpoint's sha %s", in.Tip, cp.SHA)
	}
	if cp.Stage == "written" {
		return fillFixRounds(in, ContinuePlan{Next: NextGate, Stage: cp.Stage, HandWriter: true}), true
	}
	// A later checkpoint is the normal plan's boundary, still after a hand
	// writer. The fix rounds are the ones the runs and events name: a hand
	// writer that answered no failure started before every failure, so a
	// blocking review after it still gets the review's fix round.
	plan := planFromCheckpoint(in, cp)
	plan.HandWriter = true
	return plan, true
}

// newestRun returns the task's newest run, and false when it has none.
func newestRun(runs []ledger.Run) (ledger.Run, bool) {
	if len(runs) == 0 {
		return ledger.Run{}, false
	}
	return runs[len(runs)-1], true
}

// handBase returns the base sha a hand writer started from and the id of the
// dispatch event that recorded it.
func handBase(events []ledger.Event) (string, int64, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		if event.Kind != "dispatch" || !strings.HasPrefix(event.Line, handWriterPrefix) {
			continue
		}
		line, _, _ := strings.Cut(event.Line, ", dirty: ")
		idx := strings.LastIndex(line, " from ")
		if idx < 0 {
			continue
		}
		sha := strings.TrimSpace(line[idx+len(" from "):])
		if sha == "" {
			continue
		}
		return sha, event.ID, true
	}
	return "", 0, false
}

// handCommitAfter returns the id of the flow's hand commit event after afterID.
func handCommitAfter(events []ledger.Event, afterID int64) (int64, bool) {
	for _, event := range events {
		if event.ID > afterID && event.Kind == "dispatch" && strings.HasPrefix(event.Line, handCommitPrefix) {
			return event.ID, true
		}
	}
	return 0, false
}

// checkpointAfter returns the newest checkpoint after afterID.
func checkpointAfter(events []ledger.Event, afterID int64) (checkpoint, bool) {
	var found checkpoint
	ok := false
	for _, event := range events {
		if event.ID <= afterID || event.Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if json.Unmarshal([]byte(event.Line), &cp) != nil {
			continue
		}
		found, ok = cp, true
	}
	return found, ok
}

// handWriterCommit consumes the hand writer's report, records the flow's own
// hand commit, commits when the tip is the seat-open sha and checkpoints.
func (t *taskState) handWriterCommit(ctx context.Context, d Deps) error {
	note := t.noter(d)
	events, err := d.Ledger.Events(t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the events: %v", err), outside(err))
	}
	base, baseID, ok := handBase(events)
	if !ok {
		return t.fail(ctx, d, "the hand writer's base sha cannot be read", outside(errors.New("no hand writer event")))
	}
	reportID := int64(0)
	committed := false
	for _, event := range events {
		if event.ID <= baseID {
			continue
		}
		if event.Kind == "report" {
			reportID = event.ID
		}
		if event.Kind == "dispatch" && strings.HasPrefix(event.Line, handCommitPrefix) {
			committed = true
		}
	}
	if reportID == 0 {
		if committed {
			return t.fail(ctx, d, "the hand writer's report is missing", outside(errors.New("no report event")))
		}
		rep, err := d.waitReport(ctx, watched{id: t.id, seat: d.roles().Writer, note: note})
		if err != nil {
			return t.fail(ctx, d, reportFailure(ctx, d.workerTimeout(), err), reportCause(err))
		}
		if err := note("report", rep); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		reportID, err = d.Ledger.LastEventID(t.id)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the report id: %v", err), outside(err))
		}
	}
	if !committed {
		if err := note("dispatch", handCommitPrefix+base); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
	}
	tip, err := d.Git.Head(t.dir, t.branch)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
	}
	if tip == base {
		// A merge task's commit must not conclude an open merge on the writer's
		// behalf, as every other commit the flow makes.
		if err := d.mergeConcluded(t.dir, t.req.mergeIdentity()); err != nil {
			return t.fail(ctx, d, err.Error(), err)
		}
		if _, err := d.Git.CommitAll(t.dir, "anjir2: hand writer changes ("+t.id+")"); err != nil {
			return t.fail(ctx, d, fmt.Sprintf("commit hand writer changes: %v", err), outside(err))
		}
	}
	if err := d.writeCheckpoint(t.id, t.dir, t.branch, checkpoint{Stage: "written", ReportID: reportID, Harness: t.req.Harness, Model: t.req.Model, Effort: t.req.Effort}); err != nil {
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	return nil
}
