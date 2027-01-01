package flow

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
)

// fakeClock is a clock the test moves by hand.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// guardEnv is newEnv with a short stall bound and an activity source that
// returns activity for the harness: the worker's harness is "fake", the
// reviewer's "other".
func guardEnv(t *testing.T, activity func(h string) (time.Time, error)) env {
	t.Helper()
	e := newEnv(t)
	e.deps.StallAfter = 50 * time.Millisecond
	e.deps.Activity = func(h, _ string) (time.Time, error) { return activity(h) }
	return e
}

// reviewerGuardEnv is guardEnv with the reviewer's own activity source: the
// reviewer's session, never the writer's.
func reviewerGuardEnv(t *testing.T, activity func(h string) (time.Time, error)) env {
	t.Helper()
	e := guardEnv(t, activity)
	e.deps.ReviewerActivity = func(h, _ string) (time.Time, error) { return activity(h) }
	return e
}

// reportLater files the worker's report for the task named in the launch
// prompt after d, from a goroutine, as a slow worker does.
func (e env) reportLater(d time.Duration, text string) func(dir string, argv []string) {
	return func(_ string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		id := m[1]
		go func() {
			time.Sleep(d)
			_ = report.Write(e.reportDir, id, "", text)
		}()
	}
}

// stallLines counts the watchdog events with the given line prefix.
func stallLines(t *testing.T, e env, id, prefix string) int {
	t.Helper()
	n := 0
	for _, line := range eventLines(t, e.led, id, "watchdog") {
		if strings.HasPrefix(line, prefix) {
			n++
		}
	}
	return n
}

func TestGuardActivityKeepsMovingNoInterrupt(t *testing.T) {
	e := guardEnv(t, func(string) (time.Time, error) { return time.Now(), nil })
	e.herdr.onRun = e.reportLater(200*time.Millisecond, "slow but moving")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.interrupts) != 0 {
		t.Fatalf("interrupts = %v, want none while activity moves", e.herdr.interrupts)
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Fatalf("watchdog events = %v, want none", got)
	}
	wantStatus(t, e.led, id, "done")
}

func TestGuardOneStallThenReportLands(t *testing.T) {
	e := guardEnv(t, func(string) (time.Time, error) { return time.Time{}, nil })
	// The worker stays silent until it is interrupted and asked to continue.
	// Its report comes a little after the interrupt, so the guard must keep
	// checking: a stall clock that was not reset would stop the task at once.
	e.herdr.onPrompt = func(text string) {
		if !strings.Contains(text, "your last command ran for a long time") {
			t.Errorf("prompt after the stall = %q, want the stall prompt", text)
		}
		go func() {
			time.Sleep(20 * time.Millisecond) // inside the 50 ms window after the interrupt
			_ = report.Write(e.reportDir, "T-1", "", "recovered")
		}()
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want exactly [pane-1]", e.herdr.interrupts)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("prompts = %d, want exactly the stall prompt", len(e.herdr.prompts))
	}
	if n := stallLines(t, e, id, "stalled 50ms: interrupted the agent and asked it to continue (rule)"); n != 1 {
		t.Fatalf("stall watchdog events = %d, want 1; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

func TestGuardStallTwiceStopsKeepingWorktree(t *testing.T) {
	e := newEnv(t)
	// A controllable clock: each activity check advances it one millisecond,
	// and the activity is always old, so the worker never shows progress.
	clk := &fakeClock{now: time.Now()}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 20 * time.Millisecond
	e.deps.Activity = func(string, string) (time.Time, error) {
		clk.now = clk.now.Add(time.Millisecond)
		return time.Time{}, nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run succeeded; want the task stopped by a second stall")
	}
	if len(e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want exactly one", e.herdr.interrupts)
	}
	wantStatus(t, e.led, id, "stopped")
	if n := stallLines(t, e, id, "stalled twice: stopping"); n != 1 {
		t.Fatalf("stalled-twice events = %d; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "stalled: no activity") || !strings.Contains(esc[0], "worktree kept at ") {
		t.Fatalf("escalate = %v, want the stall named and the worktree kept", esc)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || runs[0].Reason.String != "stalled" {
		t.Fatalf("runs = %+v, want one run stopped with reason stalled", runs)
	}
	closedPane(t, e.herdr, "pane-1")
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed %v, want it kept", e.git.removed)
	}
}

func TestGuardReviewerWait(t *testing.T) {
	e := reviewerGuardEnv(t, func(h string) (time.Time, error) {
		if h == "other" {
			return time.Time{}, nil // the reviewer is silent
		}
		return time.Now(), nil
	})
	withOther(&e)
	e.herdr.onRun = func(dir string, argv []string) {
		if !strings.Contains(argv[len(argv)-1], reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run succeeded; want the silent reviewer stopped")
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-2" {
		t.Fatalf("interrupts = %v, want the reviewer pane only", e.herdr.interrupts)
	}
	if n := stallLines(t, e, id, "stalled 50ms"); n != 1 {
		t.Fatalf("stall events = %d; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

func TestGuardFixWait(t *testing.T) {
	e := guardEnv(t, func(string) (time.Time, error) { return time.Time{}, nil })
	e.herdr.onRun = e.workerReports("tried")
	calls := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL", errors.New("exit status 1")
		}
		return "ok", nil
	}
	// The fix prompt gets no answer; the stall prompt that follows the
	// interrupt does.
	e.herdr.onPrompt = func(text string) {
		if strings.Contains(text, "your last command ran for a long time") {
			e.workerReportsAgain("fixed after the stall")(text)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want the worker pane once in the fix wait", e.herdr.interrupts)
	}
	if n := stallLines(t, e, id, "stalled 50ms"); n != 1 {
		t.Fatalf("stall events = %d; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
	wantStatus(t, e.led, id, "done")
}

// A reviewer the stall guard interrupts is resumed with the reviewer's rules,
// not the writer's: the resume must keep the copy-and-never-write instruction
// of a session that is running a review in at most a temporary copy of the
// worktree. A resumed writer gets its own worktree rule back.
func TestGuardStallResumeKeepsTheSeatRules(t *testing.T) {
	t.Run("reviewer", func(t *testing.T) {
		e := reviewerGuardEnv(t, func(h string) (time.Time, error) {
			if h == "other" {
				return time.Time{}, nil // the reviewer goes silent
			}
			return time.Now(), nil
		})
		withOther(&e)
		// The reviewer files nothing at launch and only answers the stall
		// prompt: the wait is interrupted once, and the resume is the
		// interesting part.
		e.herdr.onRun = func(dir string, argv []string) {
			if !strings.Contains(argv[len(argv)-1], reviewerMarker) {
				e.workerReports("did the thing")(dir, argv)
			}
		}
		// The reviewer answers the stall prompt with a verdict, so the task
		// goes on: the resume prompt is the interesting part.
		e.herdr.onPrompt = func(text string) {
			if strings.Contains(text, "your last command ran for a long time") {
				_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
			}
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-2" {
			t.Fatalf("interrupts = %v, want the reviewer pane once", e.herdr.interrupts)
		}
		if len(e.herdr.prompts) != 1 {
			t.Fatalf("prompts = %d, want one resume prompt", len(e.herdr.prompts))
		}
		p := e.herdr.prompts[0]
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		wantSite := strings.ReplaceAll(wantReviewSite, worktreeWithSpace, worktree)
		for _, want := range []string{"you are the read-only reviewer", "this task. do NOT edit files", wantSite, "finish the review"} {
			if !strings.Contains(p, want) {
				t.Errorf("reviewer resume prompt lacks %q: %q", want, p)
			}
		}
		if strings.Contains(p, "Work ONLY there") || strings.Contains(p, "your working directory is") {
			t.Errorf("reviewer resume prompt carries the writer's rule: %q", p)
		}
	})

	t.Run("writer", func(t *testing.T) {
		e := guardEnv(t, func(string) (time.Time, error) { return time.Time{}, nil })
		e.herdr.onRun = e.workerReports("tried")
		calls := 0
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			calls++
			if calls == 1 {
				return "FAIL", errors.New("exit status 1")
			}
			return "ok", nil
		}
		e.herdr.onPrompt = func(text string) {
			if strings.Contains(text, "your last command ran for a long time") {
				e.workerReportsAgain("fixed after the stall")(text)
			}
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.herdr.prompts) != 2 {
			t.Fatalf("prompts = %d, want the fix prompt and one resume prompt", len(e.herdr.prompts))
		}
		p := ""
		for _, got := range e.herdr.prompts {
			if strings.Contains(got, "your last command ran for a long time") {
				p = got
			}
		}
		if p == "" {
			t.Fatalf("no resume prompt among %q", e.herdr.prompts)
		}
		if !strings.Contains(p, "your working directory is "+filepath.Join(e.project.WorktreesDir, "T-1")) {
			t.Errorf("writer resume prompt does not name its worktree: %q", p)
		}
		if !strings.Contains(p, "never write outside it") || !strings.Contains(p, "finish the task") {
			t.Errorf("writer resume prompt lost the worktree rule: %q", p)
		}
		if strings.Contains(p, "read-only reviewer") {
			t.Errorf("writer resume prompt carries the reviewer's rule: %q", p)
		}
	})
}

func TestGuardActivityErrorTurnsGuardOff(t *testing.T) {
	e := guardEnv(t, func(string) (time.Time, error) { return time.Time{}, errors.New("no session dir") })
	e.herdr.onRun = func(dir string, argv []string) {
		fileReport := e.workerReports("done without activity data")
		go func() {
			deadline := time.Now().Add(30 * time.Second)
			for time.Now().Before(deadline) {
				evs, err := e.led.Events("T-1")
				if err == nil {
					for _, ev := range evs {
						if ev.Kind == "watchdog" && ev.Line == "activity unknown: guard off" {
							fileReport(dir, argv)
							return
						}
					}
				}
				time.Sleep(5 * time.Millisecond)
			}
			fileReport(dir, argv)
		}()
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v; an activity error must not fail the task", err)
	}
	// The source stays unreadable for longer than the stall bound: one note
	// for the wait, then the guard-off line.
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 2 || got[0] != "activity unknown" || got[1] != "activity unknown: guard off" {
		t.Fatalf("watchdog events = %v, want the unknown note then the guard-off line", got)
	}
	if len(e.herdr.interrupts) != 0 {
		t.Fatalf("interrupts = %v, want none with the guard off", e.herdr.interrupts)
	}
	wantStatus(t, e.led, id, "done")
}

func TestGuardNilActivityIsUnchanged(t *testing.T) {
	e := newEnv(t)
	e.deps.StallAfter = 50 * time.Millisecond
	e.herdr.onRun = e.reportLater(150*time.Millisecond, "slow, no guard")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.interrupts) != 0 || len(eventLines(t, e.led, id, "watchdog")) != 0 {
		t.Fatalf("guard acted with Activity nil: interrupts %v", e.herdr.interrupts)
	}
	wantStatus(t, e.led, id, "done")
}

func TestRunReasonOfStalledOnly(t *testing.T) {
	if got := runReasonOf("worker timeout", errors.New("x")); got != "worker timeout" {
		t.Fatalf("runReasonOf = %q, want the reason", got)
	}
	if got := runReasonOf("stalled: x", stallError{after: time.Minute}); got != "stalled" {
		t.Fatalf("runReasonOf = %q, want stalled", got)
	}
}

func TestGuardDefaultsAndTick(t *testing.T) {
	var d Deps
	if got := d.stallAfter(); got != 10*time.Minute {
		t.Fatalf("default stallAfter = %v, want 10m", got)
	}
	if got := d.guardTick(); got != time.Second {
		t.Fatalf("guardTick at the default = %v, want the 1s ceiling", got)
	}
	d.StallAfter = 50 * time.Millisecond
	if got := d.guardTick(); got != 5*time.Millisecond {
		t.Fatalf("guardTick for 50ms = %v, want 5ms", got)
	}
	d.StallAfter = time.Millisecond
	if got := d.guardTick(); got != time.Millisecond {
		t.Fatalf("guardTick floor = %v, want 1ms", got)
	}
}

// A report that is filed while the guard is deciding wins over the stall: the
// agent finished, and a completed task must not be stopped as stalled. The
// clock is controlled, so the report is filed in the very activity check that
// makes the guard decide to interrupt.
func TestGuardReportFiledDuringTheActivityCheckBeatsTheStall(t *testing.T) {
	e := newEnv(t)
	t0 := time.Now()
	clk := &fakeClock{now: t0}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 20 * time.Millisecond
	published := false
	e.deps.Activity = func(string, string) (time.Time, error) {
		clk.now = clk.now.Add(time.Millisecond)
		if !published && clk.now.Sub(t0) > 20*time.Millisecond {
			published = true
			_ = report.Write(e.reportDir, "T-1", "", "finished just now")
		}
		return time.Time{}, nil
	}
	e.herdr.intErr = errors.New("agent_not_found")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v (a finished task must not stop as stalled)", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 0 {
		t.Fatalf("interrupts = %v, want none: the report was already there", e.herdr.interrupts)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

func TestGuardReportFiledDuringTheInterruptBeatsTheInterruptError(t *testing.T) {
	e := guardEnv(t, func(string) (time.Time, error) { return time.Time{}, nil })
	e.herdr.intErr = errors.New("agent_not_found") // the agent had already finished
	e.herdr.onInterrupt = func() { _ = report.Write(e.reportDir, "T-1", "", "finished while interrupted") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want exactly one", e.herdr.interrupts)
	}
}

func TestGuardReportFiledBeforeTheSecondDecisionBeatsStalledTwice(t *testing.T) {
	e := newEnv(t)
	clk := &fakeClock{now: time.Now()}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 20 * time.Millisecond
	var interruptedAt time.Time
	e.herdr.onInterrupt = func() { interruptedAt = clk.now }
	published := false
	e.deps.Activity = func(string, string) (time.Time, error) {
		clk.now = clk.now.Add(time.Millisecond)
		if !interruptedAt.IsZero() && !published && clk.now.Sub(interruptedAt) > 20*time.Millisecond {
			published = true // the very check that would decide "stalled twice"
			_ = report.Write(e.reportDir, "T-1", "", "finished after the interrupt")
		}
		return time.Time{}, nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v (a report filed before the second decision must land)", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want exactly one", e.herdr.interrupts)
	}
	if n := stallLines(t, e, id, "stalled twice"); n != 0 {
		t.Fatalf("stalled twice events = %d, want 0", n)
	}
}

// Activity that resumes after the interrupt does not buy a second interrupt:
// when the agent goes silent again the task stops.
func TestGuardResumedActivityThenLaterStallStopsAfterOneInterrupt(t *testing.T) {
	var e env
	var interruptedAt time.Time
	var lastSeen time.Time
	e = guardEnv(t, func(string) (time.Time, error) {
		if len(e.herdr.interrupts) == 0 {
			return time.Time{}, nil
		}
		if interruptedAt.IsZero() {
			interruptedAt = time.Now()
		}
		if time.Since(interruptedAt) < 30*time.Millisecond {
			lastSeen = time.Now() // progress after the interrupt
		}
		return lastSeen, nil
	})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stalled") {
		t.Fatalf("Run error = %v, want a stall stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want exactly one even after progress resumed", e.herdr.interrupts)
	}
	if n := stallLines(t, e, id, "stalled twice"); n != 1 {
		t.Fatalf("stalled twice events = %d, want 1; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
}

// The review fix wait is guarded like every other wait: a worker that goes
// silent while it fixes what the reviewer found is interrupted once.
func TestGuardCoversTheReviewFixWait(t *testing.T) {
	var e env
	e = guardEnv(t, func(h string) (time.Time, error) {
		if h == "fake" && len(e.herdr.prompts) >= 1 {
			return time.Time{}, nil // the worker is silent once it was asked to fix
		}
		return time.Now(), nil
	})
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	prompts := 0
	e.herdr.onPrompt = func(text string) {
		prompts++
		if prompts == 2 { // the stall prompt: now the worker answers
			_ = report.Write(e.reportDir, "T-1", "", "fixed it after the nudge")
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want one interrupt of the worker pane during the review fix", e.herdr.interrupts)
	}
	if prompts != 2 {
		t.Fatalf("prompts = %d, want the review fix prompt and the stall prompt", prompts)
	}
}

// The stall guard of a reviewer wait must judge the reviewer's own activity.
// The reviewer works in a temporary copy of the worktree, so the session files
// keyed by the worktree are the writer's: a writer that filed its report and
// went quiet must never make the reviewer look stalled, whatever harness the
// reviewer runs. Without a source that identifies the reviewer's own session,
// the guard for that wait is off.
func TestGuardReviewerWaitNeverBorrowsTheWriterActivity(t *testing.T) {
	for _, reviewerHarness := range []string{"fake", "other"} {
		t.Run(reviewerHarness, func(t *testing.T) {
			e := newEnv(t)
			e.deps.StallAfter = 50 * time.Millisecond
			// Only the writer's source is wired: it reads the worktree's session
			// files, which belong to the writer, silent since its report.
			e.deps.Activity = func(string, string) (time.Time, error) { return time.Time{}, nil }
			e.deps.Harnesses["fake"] = harness.Harness{Name: "fake", Cmd: "fake-agent",
				ModelArgs: []string{"--model", "{model}"}, PromptArgs: []string{"--prompt", "{prompt}"}}
			withOther(&e)
			e.herdr.onRun = func(dir string, argv []string) {
				if strings.Contains(argv[len(argv)-1], reviewerMarker) {
					go func() {
						time.Sleep(200 * time.Millisecond) // the reviewer works in its copy
						_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
					}()
					return
				}
				e.workerReports("did the thing")(dir, argv)
			}
			req := reviewedReq()
			req.Reviewer = Lane{Harness: reviewerHarness, Model: "rev-model"}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(e.herdr.interrupts) != 0 {
				t.Fatalf("interrupts = %v, want none: the reviewer's own activity is not readable, so its guard is off", e.herdr.interrupts)
			}
			if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
				t.Fatalf("watchdog events = %v, want none", got)
			}
			wantStatus(t, e.led, id, "done")
		})
	}
}

// With a source that identifies the reviewer's own session, the reviewer's own
// activity keeps its wait alive while the writer stays silent, and nothing is
// interrupted.
func TestGuardReviewerOwnActivityKeepsTheWaitAlive(t *testing.T) {
	e := reviewerGuardEnv(t, func(string) (time.Time, error) { return time.Now(), nil })
	withOther(&e)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			go func() {
				time.Sleep(200 * time.Millisecond)
				_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
			}()
			return
		}
		e.workerReports("did the thing")(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.interrupts) != 0 {
		t.Fatalf("interrupts = %v, want none while the reviewer's own activity moves", e.herdr.interrupts)
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Fatalf("watchdog events = %v, want none", got)
	}
	wantStatus(t, e.led, id, "done")
}

// A writer that has not reported is still guarded: one interrupt, then a
// stallError at the second stall of the same wait.
func TestGuardInterruptsASilentWriterWithoutReport(t *testing.T) {
	e := newEnv(t)
	clk := &fakeClock{now: time.Now()}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 20 * time.Millisecond
	e.deps.Activity = func(string, string) (time.Time, error) { return time.Time{}, nil }
	var lines []string
	note := func(kind, line string) error {
		lines = append(lines, line)
		return nil
	}
	w := watched{id: "T-1", pane: "pane-1", harness: "fake", dir: e.repo, seat: seatWriter, note: note, activity: e.deps.Activity}
	st := stallState{mark: clk.now.Add(-time.Hour)}

	if _, got, err := e.deps.checkStall(context.Background(), w, &st); err != nil || got {
		t.Fatalf("first checkStall = %v, %v; want the interrupt", got, err)
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-1" {
		t.Fatalf("interrupts = %v, want the writer pane once", e.herdr.interrupts)
	}
	clk.now = clk.now.Add(time.Hour)
	_, _, err := e.deps.checkStall(context.Background(), w, &st)
	var se stallError
	if !errors.As(err, &se) {
		t.Fatalf("second checkStall error = %v, want a stallError", err)
	}
	if len(e.herdr.interrupts) != 1 {
		t.Fatalf("interrupts = %v, want no second interrupt", e.herdr.interrupts)
	}
}
