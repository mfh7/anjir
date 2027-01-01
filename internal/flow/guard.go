package flow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/report"
)

// defaultStallAfter is how long a waiting agent may show no activity before
// the stall guard interrupts it; Deps.StallAfter overrides it.
const defaultStallAfter = 10 * time.Minute

// stallError ends a wait whose agent stalled twice: no activity for the stall
// bound, one interrupt, then a second silence or a second provider error. A
// second odd mark and a second idle stretch of a reviewer pane end a wait the
// same way. It is the cause the task stops with; runReasonOf turns it into the
// run's exit reason.
type stallError struct {
	after time.Duration
	// api is the provider error label when the second action came from the
	// transient API path; "" for the plain stall rule.
	api string
	// odd is the odd-output kind when the second action came from an odd mark
	// (DEGEN1); "" otherwise.
	odd string
	// idle is set when the second action came from the reviewer pane idle rule
	// (RVSTALL1).
	idle bool
}

func (e stallError) Error() string {
	if e.idle {
		return fmt.Sprintf("stalled: reviewer idle for %s after the interrupt", e.after)
	}
	if e.odd != "" {
		return fmt.Sprintf("stalled: odd output (%s) after the interrupt", e.odd)
	}
	if e.api != "" {
		return fmt.Sprintf("stalled: provider error %s again after the interrupt (waited %s); worktree kept", e.api, e.after)
	}
	return fmt.Sprintf("stalled: no activity for %s after the interrupt", e.after)
}

// watched is what the stall guard watches while it waits for one report: the
// task, the agent's pane and harness, the worktree its session files are keyed
// by, the event recorder, the seat the resumed agent fills (the stall resume
// must keep a reader read-only and a writer pinned to its worktree), and the
// source of that agent's own activity.
type watched struct {
	id, pane, harness, dir string
	seat                   string
	note                   func(kind, line string) error
	// activity is the source of this agent's own activity, never another
	// agent's: the writer's session files for a writer wait, the reviewer's own
	// session for a reviewer wait. Nil turns the guard off for the wait.
	activity func(harness, dir string) (time.Time, error)
	// apiError is the source of this agent's newest provider error record: the
	// writer's session for a writer wait, the reviewer's own for a reviewer
	// wait. Nil turns the API check off for the wait.
	apiError func(harness, dir string) (APIRecord, bool, error)
	// paneIdle turns on the pane idle rule (checkIdle) for a wait with no
	// activity source: a reviewer wait with Deps.ReviewerIdleStall.
	paneIdle bool
}

// resumePrompt is the prompt that resumes the agent of w after a stall: the
// code-writer's worktree rule, or the code-reviewer's read-only rule when the
// interrupted agent is a reader.
func (w watched) resumePrompt(d Deps) string {
	reader := w.seat == d.roles().Reviewer
	return stallPromptFor(d.agentPrompt(w.id, w.dir), reader, w.inProgress(d))
}

// inProgress is what the interrupted agent was doing, for its resume prompt.
func (w watched) inProgress(d Deps) string {
	if w.seat == d.roles().Writer || w.seat == "" {
		return "the task"
	}
	return "the review"
}

// stallState is the guard's state for one wait. mark is when the wait began or
// when the last interrupt was sent; stalls counts the interrupts of this wait.
// unknownSince is when the current stretch of unreadable activity began (zero
// while activity is readable); unknownNoted records that the wait has already
// written its "activity unknown" line, which is written once per wait. off is
// set once activity has stayed unreadable for longer than the stall bound,
// which disables the guard for the rest of the wait. afterOutside is set when
// the wait's first stall action answered an outside cause, a transient
// provider error; DEGEN1's odd-output action sets it too.
type stallState struct {
	mark         time.Time
	stalls       int
	unknownSince time.Time
	unknownNoted bool
	off          bool
	afterOutside bool
	// apiKey is the error record of the current API error episode ("" when
	// none); apiSince is when its grace started, apiBlocked is set for a
	// non-transient episode (the stall clock is paused while it lasts),
	// apiNoted records that the api-block event was written, and apiActed is
	// set for a transient one whose prompt has been sent.
	apiKey     string
	apiSince   time.Time
	apiBlocked bool
	apiNoted   bool
	apiActed   bool
	// oddKnown is set once the wait read a readable odd answer, which makes it
	// the wait's baseline; oddID is that baseline, the newest mark's id (0 when
	// the answer carried none); oddActed is set when the wait spent its first
	// action on an odd mark.
	oddKnown bool
	oddID    int64
	oddActed bool
	// idleSince is the first idle sample of the current idle stretch of the
	// reviewer pane, zero while the pane works; idleRead is the time of the last
	// pane read. The idle rule lives in guard_idle.go.
	idleSince time.Time
	idleRead  time.Time
	// deadline is when the worker timeout ends the wait and blockedRead the
	// last pane read of timedOut, which moves it (guard_timeout.go).
	deadline    time.Time
	blockedRead time.Time
}

// waitReport waits for the agent's report on w, bounded by the worker timeout
// on d's clock. While it waits, the guard polls the agent's activity, its
// provider errors and the odd-output mark of its pane; see checkStall. Without
// any of those sources the wait is the plain report wait.
func (d Deps) waitReport(ctx context.Context, w watched) (string, error) {
	now := d.clock()
	st := stallState{mark: now, blockedRead: now, deadline: now.Add(d.workerTimeout())}
	role := d.reportRole(w.seat)
	if w.activity == nil && w.apiError == nil && !w.paneIdle && (d.OddOutput == nil || w.pane == "") {
		ctx, cancel := context.WithDeadline(ctx, st.deadline)
		defer cancel()
		text, err := report.Wait(ctx, d.ReportDir, w.id, role, d.Poll)
		if err != nil {
			return "", fmt.Errorf("wait for report: %w", err)
		}
		return text, nil
	}
	for {
		slice, end := context.WithTimeout(ctx, min(d.guardTick(), st.deadline.Sub(d.clock())))
		text, err := report.Wait(slice, d.ReportDir, w.id, role, d.Poll)
		end()
		if err == nil {
			return text, nil
		}
		if ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded) {
			return "", fmt.Errorf("wait for report: %w", err)
		}
		if d.timedOut(ctx, w, &st) {
			return "", fmt.Errorf("wait for report: %w", context.DeadlineExceeded)
		}
		// The check may outlast the deadline by one idleSample, no more.
		check, stop := context.WithTimeout(ctx, max(d.idleSample(), st.deadline.Sub(d.clock())))
		text, got, err := d.checkStall(check, w, &st)
		stop()
		if err != nil {
			return "", fmt.Errorf("wait for report: %w", err)
		}
		if got {
			return text, nil
		}
	}
}

// pendingReport takes the agent's report if one is already filed. The guard
// asks before every stall action and again after each of them: a report that
// arrives while the guard decides always wins over the stall, since the agent
// finished and a completed task must never be stopped as stalled.
func (d Deps) pendingReport(ctx context.Context, id, role string) (string, bool) {
	c, cancel := context.WithTimeout(ctx, time.Millisecond)
	defer cancel()
	text, err := report.Wait(c, d.ReportDir, id, role, d.Poll)
	return text, err == nil
}

// checkStall runs once per guard tick. Activity counts from the later of the
// last session-file change and the wait's mark. A first stall interrupts the
// agent and sends the stall prompt; a second stall in the same wait returns a
// stallError. A report that is filed before or while the guard acts is returned
// (got is true) instead of any stall action or error.
//
// An unreadable activity source takes no stall action on its tick: see
// unknownActivity. The stall rules apply only on ticks where activity is
// readable, and a readable tick ends the current stretch of unreadable activity.
// A wait without an activity source runs only the API check; a reviewer wait
// with paneIdle also runs the pane idle rule (checkIdle); the plain stall rule
// and the unknown-activity rule stay off.
//
// The odd-output check comes first, before the guard-off check (D-617), so it
// covers every harness, also those whose activity cannot be read.
func (d Deps) checkStall(ctx context.Context, w watched, st *stallState) (text string, got bool, err error) {
	if d.OddOutput != nil && w.pane != "" {
		text, got, acted, err := d.checkOdd(ctx, w, st, d.reportRole(w.seat))
		if acted || err != nil {
			return text, got, err
		}
	}
	if st.off {
		return "", false, nil
	}
	role := d.reportRole(w.seat)
	var act time.Time
	if w.activity != nil {
		var err error
		act, err = w.activity(w.harness, w.dir)
		if err != nil {
			return "", false, d.unknownActivity(w, st)
		}
		st.unknownSince = time.Time{}
	}
	if w.apiError != nil {
		text, got, held, err := d.checkAPIError(ctx, w, st, role)
		if err != nil || got || held {
			return text, got, err
		}
	}
	if w.activity == nil {
		if w.paneIdle {
			return d.checkIdle(ctx, w, st, role)
		}
		return "", false, nil // no activity source: the stall rule is off
	}
	last := st.mark
	if act.After(last) {
		last = act
	}
	if d.clock().Sub(last) <= d.stallAfter() {
		return "", false, nil
	}
	if d.paneBlocked(ctx, w) {
		st.mark = d.clock()
		return "", false, nil
	}
	return d.stallAction(ctx, w, st, role, d.stallAfter(), "")
}

// paneBlocked reports whether the watched pane waits on a dialog that only a
// person can answer. A failed read is not blocked, so it never hides a stall.
func (d Deps) paneBlocked(ctx context.Context, w watched) bool {
	ps, err := d.Herdr.PaneState(ctx, w.pane)
	return err == nil && ps.Exists && ps.HasAgent && ps.Status == "blocked"
}

// stallAction is what the guard does to an agent that stalled, or whose API
// error was not cured within the backoff: waited is the time the note names. A
// filed report wins. A second action in the same wait returns a stallError, an
// outside one when apiLabel names a provider error or when the wait's first
// action already answered one (afterOutside); the first interrupts the agent,
// sends the stall prompt and counts as the wait's first stall.
func (d Deps) stallAction(ctx context.Context, w watched, st *stallState, role string, waited time.Duration, apiLabel string) (text string, got bool, err error) {
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, nil
	}
	if st.stalls > 0 {
		if err := w.note("watchdog", "stalled twice: stopping"); err != nil {
			return "", false, err
		}
		if text, ok := d.pendingReport(ctx, w.id, role); ok {
			return text, true, nil
		}
		serr := stallError{after: waited, api: apiLabel}
		if apiLabel != "" || st.afterOutside {
			return "", false, outside(serr)
		}
		return "", false, serr
	}
	st.stalls++
	if apiLabel != "" {
		st.afterOutside = true
	}
	if err := w.note("watchdog", fmt.Sprintf("stalled %s: interrupted the agent and asked it to continue (rule)", waited)); err != nil {
		return "", false, err
	}
	return d.interruptAndResume(ctx, w, st, role)
}

// interruptAndResume interrupts the agent of w, sends its resume prompt and
// restarts the wait's stall clock, which is the first stall action of a wait and
// the first odd action of one. A report filed while the agent is interrupted
// wins over the action (an interrupt of an agent that is already gone fails); an
// interrupt or prompt failure is returned as it is.
func (d Deps) interruptAndResume(ctx context.Context, w watched, st *stallState, role string) (text string, got bool, err error) {
	intErr := d.Herdr.Interrupt(ctx, w.pane)
	if intErr == nil {
		intErr = d.Herdr.Prompt(ctx, w.pane, w.resumePrompt(d))
		if intErr != nil {
			intErr = fmt.Errorf("stall prompt failed: %w", intErr)
		}
	} else {
		intErr = fmt.Errorf("interrupt the agent: %w", intErr)
	}
	// The agent may have finished and reported while it was being interrupted
	// (an interrupt of an agent that is already gone fails): the report wins.
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, nil
	}
	if intErr != nil {
		return "", false, intErr
	}
	st.mark = d.clock()
	return "", false, nil
}

// unknownActivity handles a guard tick whose activity cannot be read. It takes
// no stall action: no interrupt, no prompt, no stallError, whatever the wait's
// mark. The first unreadable tick of a stretch starts its clock; the wait
// writes "activity unknown" once, however many stretches it has. When the
// stretch has lasted longer than the stall bound, the guard turns off for the
// rest of the wait with the "activity unknown: guard off" line. A run whose
// activity never becomes readable is therefore never stopped as stalled.
func (d Deps) unknownActivity(w watched, st *stallState) error {
	now := d.clock()
	if st.unknownSince.IsZero() {
		st.unknownSince = now
	}
	if !st.unknownNoted {
		st.unknownNoted = true
		if err := w.note("watchdog", "activity unknown"); err != nil {
			return err
		}
	}
	if now.Sub(st.unknownSince) <= d.stallAfter() {
		return nil
	}
	st.off = true
	return w.note("watchdog", "activity unknown: guard off")
}

// stallAfter is the configured stall bound, or the default when unset.
func (d Deps) stallAfter() time.Duration {
	if d.StallAfter > 0 {
		return d.StallAfter
	}
	return defaultStallAfter
}

// guardTick is how often a wait checks the agent's activity: a tenth of the
// stall bound, between one millisecond and one second.
func (d Deps) guardTick() time.Duration {
	return min(max(d.stallAfter()/10, time.Millisecond), time.Second)
}

// runReasonOf is the exit reason of a run stopped by reason with cause: a
// stalled wait ends its run as "stalled", every other failure keeps reason.
func runReasonOf(reason string, cause error) string {
	var se stallError
	if errors.As(cause, &se) {
		return "stalled"
	}
	return reason
}

// checkAPIError runs on a guard tick of a wait with an API error source, before
// the stall rule. It reads the newest message record of the agent's own session.
//
// While that record is a provider error and the agent waits for input, one
// episode runs. A transient error gets one "api error: <label>" watchdog event
// and, after the grace, one stall action (stallAction). A non-transient error
// holds the stall clock during the grace, then writes one api-block event and
// stops the task with an outside cause; nothing is typed into the pane. The
// grace starts at the record's own time, or at the first tick when that time is
// absent or ahead of the clock. A report that is already filed wins over
// everything.
//
// A source error or a pane-state error takes no API action on its tick. It
// holds the stall rule (held is true) only while a non-transient episode is
// active, because the stall clock is paused for that episode. With no episode
// active it holds nothing, so the normal stall rule runs on that tick: a source
// that always fails must not hide a real stall. An episode whose grace has not
// ended holds the stall rule (held is true).
func (d Deps) checkAPIError(ctx context.Context, w watched, st *stallState, role string) (text string, got, held bool, err error) {
	rec, isErr, srcErr := w.apiError(w.harness, w.dir)
	if srcErr != nil {
		return "", false, st.apiBlocked, nil // unreadable: held only while a block episode is active
	}
	if !isErr {
		return "", false, false, d.endAPIEpisode(w, st)
	}
	ps, psErr := d.Herdr.PaneState(ctx, w.pane)
	if psErr != nil {
		return "", false, st.apiBlocked, nil // pane state unknown: held only while a block episode is active
	}
	key := apiEpisodeKey(rec)
	if st.apiKey != "" && st.apiKey != key {
		if err := d.endAPIEpisode(w, st); err != nil {
			return "", false, false, err
		}
	}
	if !herdr.WaitsForInput(ps.Status) {
		return "", false, false, d.endAPIEpisode(w, st)
	}
	if text, ok := d.pendingReport(ctx, w.id, role); ok {
		return text, true, false, nil
	}
	now := d.clock()
	transient := apiTransient(rec)
	if st.apiKey == "" {
		st.apiKey, st.apiSince = key, apiGraceStart(rec, now)
		st.apiBlocked = !transient
		if transient {
			if err := w.note("watchdog", "api error: "+apiLabel(rec)); err != nil {
				return "", false, false, err
			}
		}
	}
	if st.apiActed {
		return "", false, false, nil
	}
	if now.Sub(st.apiSince) < d.apiBackoff() {
		return "", false, true, nil // the grace comes first: no action before it ends
	}
	if !transient {
		if rec.LoginRefused {
			d.recordLoginRefused(w.id, now)
		}
		if err := w.note("api-block", "api error: "+apiLabel(rec)); err != nil {
			return "", false, false, err
		}
		st.apiNoted = true
		label := apiLabel(rec)
		return "", false, false, outside(providerBlock{label: label})
	}
	st.apiActed = true
	text, got, err = d.stallAction(ctx, w, st, role, d.apiBackoff(), apiLabel(rec))
	return text, got, true, err
}

// providerBlock is a non-transient provider error of an agent. Its text is the
// stop reason; a review round finds it with errors.As to move to the next lane.
type providerBlock struct{ label string }

func (e providerBlock) Error() string {
	return fmt.Sprintf("provider error: %s; worktree kept", e.label)
}

// endAPIEpisode ends the current API error episode, if any. An episode whose
// api-block event was written gets one api-clear event, and the stall clock
// restarts from now. afterOutside stays set: the wait spent its one interrupt
// on the provider error, so a later plain stall still ends outside.
func (d Deps) endAPIEpisode(w watched, st *stallState) error {
	if st.apiKey == "" {
		return nil
	}
	noted := st.apiNoted
	st.apiKey, st.apiSince, st.apiBlocked, st.apiNoted, st.apiActed = "", time.Time{}, false, false, false
	if !noted {
		return nil
	}
	st.mark = d.clock()
	return w.note("api-clear", "api error cleared")
}
