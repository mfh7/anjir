package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// movableStop reports whether a failed writer wait ended on provider trouble a
// move answers: a provider block, or a second transient provider error. kind is
// "blocked" or "error" for the event line, label the provider's label.
func movableStop(err error) (kind, label string, ok bool) {
	var pb providerBlock
	if errors.As(err, &pb) {
		return "blocked", pb.label, true
	}
	var se stallError
	if errors.As(err, &se) && se.api != "" {
		return "error", se.api, true
	}
	return "", "", false
}

// writerMoveEvent reports whether events hold a writer move event: a
// "lane writer <from> -> <to>" line. A pass-over line has no arrow and does not
// count.
func writerMoveEvent(events []ledger.Event) bool {
	for _, ev := range events {
		if ev.Kind != "lane" {
			continue
		}
		rest, ok := strings.CutPrefix(ev.Line, "lane writer ")
		if !ok {
			continue
		}
		head, _, ok := strings.Cut(rest, ": ")
		if !ok {
			continue
		}
		if _, _, ok := strings.Cut(head, " -> "); ok {
			return true
		}
	}
	return false
}

// hasCheckpointEvent reports whether events hold a checkpoint.
func hasCheckpointEvent(events []ledger.Event) bool {
	for _, ev := range events {
		if ev.Kind == "checkpoint" {
			return true
		}
	}
	return false
}

// writerMoveLine is the lane event of a move; the board parses it.
func writerMoveLine(from, to Lane, kind, label string) string {
	return fmt.Sprintf("lane writer %s -> %s: provider %s (%s)",
		laneName(from.Harness, from.Model), laneName(to.Harness, to.Model), kind, label)
}

// withMoveSuffix inserts detail before the closing worktree note of reason, so
// the board and the watchdog still cut the stop line at "; worktree kept".
func withMoveSuffix(reason, detail string) string {
	const kept = "; worktree kept"
	add := "; " + detail
	if i := strings.Index(reason, kept); i >= 0 {
		return reason[:i] + add + reason[i:]
	}
	return reason + add
}

// movedRunReason is the reason the old run ends with after a move: the stored
// provider block for a block, the stall error's own text for a provider error,
// so a block is remembered for the lane block TTL and a transient error is not.
func movedRunReason(kind, label string, waitErr error) string {
	if kind == "blocked" {
		return "provider blocked: " + label
	}
	var se stallError
	if errors.As(waitErr, &se) {
		return se.Error()
	}
	return ""
}

// writerRunStart is the start time of the writer run this wait is for, read
// from its row in the ledger as RFC3339Nano.
func (t *taskState) writerRunStart(d Deps) (time.Time, error) {
	runs, err := d.Ledger.Runs(t.id)
	if err != nil {
		return time.Time{}, fmt.Errorf("read the runs: %w", err)
	}
	for _, run := range runs {
		if run.ID != t.run {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, run.StartedAt)
		if err != nil {
			return time.Time{}, fmt.Errorf("parse run %d started_at %q: %w", run.ID, run.StartedAt, err)
		}
		return at, nil
	}
	return time.Time{}, fmt.Errorf("run %d not found", t.run)
}

// writerMove picks the lane a stopped writer moves to and performs the move:
// pick, close the pane, drop old reports, end the run, write the move event,
// store the request and start the new writer. A zero answer with no Passed line
// returns moved false and a nil error, so the caller stops the task as today.
func (t *taskState) writerMove(ctx context.Context, d Deps, waitErr error, kind, label string) (moved bool, err error) {
	encoded, _, ok, err := d.Ledger.TaskRequest(t.id)
	if err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("read the stored request: %v", err), outside(err))
	}
	if !ok {
		msg := "the task has no stored request"
		return false, t.fail(ctx, d, "read the stored request: "+msg, outside(errors.New(msg)))
	}
	var stored Request
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("decode the stored request: %v", err), outside(err))
	}
	stopped := Lane{Harness: t.req.Harness, Model: t.req.Model, Effort: t.req.Effort}
	ans, err := d.FailoverPick(ctx, stored, stopped)
	if err != nil {
		cause := reportCause(waitErr)
		reason := reportFailure(ctx, d.workerTimeout(), waitErr)
		line := withMoveSuffix(reason, fmt.Sprintf("failover list not read: %v", err))
		return false, d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, line, runReasonOf(reason, cause), cause)
	}
	note := t.noter(d)
	for _, passed := range ans.Passed {
		if err := note("lane", "lane writer "+passed); err != nil {
			return false, t.fail(ctx, d, err.Error(), err)
		}
	}
	if ans.Lane == (Lane{}) {
		if len(ans.Passed) == 0 {
			return false, nil
		}
		cause := reportCause(waitErr)
		reason := reportFailure(ctx, d.workerTimeout(), waitErr)
		line := withMoveSuffix(reason, "no failover lane left")
		return false, d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, line, runReasonOf(reason, cause), cause)
	}
	if err := d.Herdr.ClosePane(ctx, t.pane); err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("close writer pane: %v", err), withCause(causeUnset, err))
	}
	t.pane = ""
	// A failed drain stops the task before the old run ends, with no outside
	// cause: a report left behind could answer the next writer, a continue's too.
	if err := d.discardReports(ctx, t.id, d.roles().Writer); err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("drop old reports: %v", err), withCause(causeUnset, err))
	}
	if err := t.runs.end(t.run, "stopped", movedRunReason(kind, label, waitErr)); err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("end writer run: %v", err), outside(err))
	}
	if err := note("lane", writerMoveLine(stopped, ans.Lane, kind, label)); err != nil {
		return false, t.fail(ctx, d, err.Error(), err)
	}
	stored.Harness, stored.Model, stored.Effort = ans.Lane.Harness, ans.Lane.Model, ans.Lane.Effort
	stored.WriterActor = ""
	stored.WriterClaudeHome = ans.ClaudeHome
	out, err := encodeRequest(stored)
	if err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("encode the stored request: %v", err), outside(err))
	}
	if err := d.storeTaskRequest()(t.id, out, t.dir); err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("store the request: %v", err), outside(err))
	}
	t.req.Harness, t.req.Model, t.req.Effort = ans.Lane.Harness, ans.Lane.Model, ans.Lane.Effort
	t.req.WriterActor = ""
	t.req.WriterClaudeHome = ans.ClaudeHome
	scratchDir, err := d.scratchStore().Create(t.repo, t.id)
	if err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("create scratch dir: %v", err), outside(err))
	}
	tip, err := d.Git.Head(t.dir, t.branch)
	if err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("read the branch tip of %s: %v", t.branch, err), outside(err))
	}
	fork, err := d.Git.MergeBase(t.repo, t.base, tip)
	if err != nil {
		return false, t.fail(ctx, d, fmt.Sprintf("read the merge base of %s: %v", t.branch, err), outside(err))
	}
	if err := t.launchWriter(ctx, d, scratchDir, fmt.Sprintf(continueWriterNote, fork)); err != nil {
		return false, err
	}
	return true, nil
}
