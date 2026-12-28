package flow

import (
	"context"
	"crypto/rand"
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
// store the request and start the new writer with start, whose note tells it of
// the work the stopped one left. A zero answer with no Passed line
// returns moved false and a nil error, so the caller stops the task as today.
func (t *taskState) writerMove(ctx context.Context, d Deps, waitErr error, kind, label string, start func(scratchDir, note string) error) (moved bool, err error) {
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
	if err := start(scratchDir, fmt.Sprintf(continueWriterNote, fork)); err != nil {
		return false, err
	}
	return true, nil
}

// writerMoved reports whether the writer moves in events lead from the lane of a
// writer stage's checkpoint to the writer lane of r. A review checkpoint records
// a reviewer's lane, which no writer move explains.
func writerMoved(events []ledger.Event, cp checkpoint, r Request) bool {
	if cp.Stage == "reviewed" || cp.Stage == "verified" {
		return false
	}
	at := laneName(cp.Harness, cp.Model)
	for _, ev := range events {
		if ev.Kind != "lane" {
			continue
		}
		rest, ok := strings.CutPrefix(ev.Line, "lane writer "+at+" -> ")
		if !ok {
			continue
		}
		if next, _, ok := strings.Cut(rest, ": "); ok {
			at = next
		}
	}
	return at == laneName(r.Harness, r.Model)
}

// stoppedError is an error of a task that is already stopped: the step that
// receives it returns it and stops nothing again.
type stoppedError struct{ err error }

func (e stoppedError) Error() string { return e.err.Error() }
func (e stoppedError) Unwrap() error { return e.err }

// alreadyStopped reports whether the step that returned err has stopped the task.
func alreadyStopped(err error) bool {
	var stopped stoppedError
	return errors.As(err, &stopped)
}

// waitFix waits for the report of the fix run the writer works on in w's pane.
// When its provider stops it, t moves the writer as in the first writing: once
// per fix round, to a new session that gets the fix prompt. Only an error of the
// writer's own session moves it. It returns the run that reported; t holds the
// writer's lane and pane after a move, and a nil t never moves.
func (d Deps) waitFix(ctx context.Context, t *taskState, w watched, run int64, prompt string) (rep string, ran int64, err error) {
	if t == nil {
		rep, err = d.waitReport(ctx, w)
		return rep, run, err
	}
	next := w
	t.run = run
	t.recordSession(d, run)
	own := t.watchSession(d, &w)
	rep, waitErr := d.waitReport(ctx, w)
	if waitErr == nil || !own {
		return rep, run, waitErr
	}
	moved, err := t.moveFix(ctx, d, waitErr, prompt)
	if err != nil {
		return "", run, stoppedError{err}
	}
	if !moved {
		return "", run, waitErr
	}
	next.pane, next.harness = t.pane, t.req.Harness
	if !t.watchSession(d, &next) {
		next.apiError = nil // the newest record may be the stopped writer's
	}
	rep, waitErr = d.waitReport(ctx, next)
	return rep, t.run, waitErr
}

// moveFix moves the writer of a fix round whose wait ended with waitErr, when a
// move answers that error.
func (t *taskState) moveFix(ctx context.Context, d Deps, waitErr error, prompt string) (bool, error) {
	kind, label, ok := movableStop(waitErr)
	if !ok || d.FailoverPick == nil || ctx.Err() != nil {
		return false, nil
	}
	// The round is used from here on, also when the move stops the task: a
	// continue then refuses it, so no round moves twice.
	if err := d.refreshOnStop(t.id, nil); err != nil {
		return false, t.fail(ctx, d, err.Error(), err)
	}
	return t.writerMove(ctx, d, waitErr, kind, label, func(scratchDir, note string) error {
		return t.launchFix(ctx, d, scratchDir, prompt+"\n\n"+note)
	})
}

// launchFix starts a new writer session with a fix prompt; an agent that never
// showed up stops the task.
func (t *taskState) launchFix(ctx context.Context, d Deps, scratchDir, prompt string) error {
	w, err := t.startWriter(ctx, d, workerSession{prompt: prompt, scratchDir: scratchDir, label: "fix"})
	if err != nil {
		return err
	}
	if w.exit == nil {
		return nil
	}
	if w.exit.runReason == "" {
		return t.fail(ctx, d, w.exit.reason, w.exit.cause)
	}
	return d.finalize(ctx, t.repo, t.id, t.runs, t.dir, t.pane, w.exit.reason, w.exit.runReason, w.exit.cause)
}

// watchSession makes w read the provider errors and the activity of the writer's
// own session, found by the id it was launched with. It reports false, and leaves
// w alone, when the session has no id or there is no reader for it.
func (t *taskState) watchSession(d Deps, w *watched) bool {
	if t.session == "" || d.SessionAPIError == nil {
		return false
	}
	home, session, activity := t.writerHome, t.session, w.activity
	w.apiError = func(harness, dir string) (APIRecord, bool, error) {
		return d.SessionAPIError(home, harness, dir, session)
	}
	if activity == nil || d.SessionActivity == nil {
		return true
	}
	w.activity = func(harness, dir string) (time.Time, error) {
		at, err := activity(harness, dir)
		own, ok, ownErr := d.SessionActivity(home, harness, dir, session)
		if ownErr != nil || !ok || err == nil && at.After(own) {
			return at, err
		}
		return own, nil
	}
	return true
}

// recordSession records the writer's home and session beside the run that works
// in it, so a resume of that run finds the session again. A failed write never
// stops the flow: the resumed writer then has no session to read.
func (t *taskState) recordSession(d Deps, run int64) {
	if t.writerHome != "" {
		_ = d.Ledger.SetSetting(ledger.RunClaudeHomeKey(run), t.writerHome)
	}
	if t.session != "" {
		_ = d.Ledger.SetSetting(ledger.RunSessionKey(run), t.session)
	}
}

// newSessionID returns a random UUID, the only form claude takes.
func newSessionID() string {
	var b [16]byte
	rand.Read(b[:]) // never fails: crypto/rand ends the program instead
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// syncWriter copies the writer's lane, pane and home, which a move changes, into
// a review step.
func (t *taskState) syncWriter(s *reviewStep) {
	s.workerPane, s.writerHome = t.pane, t.writerHome
	s.req.Harness, s.req.Model, s.req.Effort = t.req.Harness, t.req.Model, t.req.Effort
	s.req.WriterActor, s.req.WriterClaudeHome = t.req.WriterActor, t.req.WriterClaudeHome
}
