package loop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// --- fakes ------------------------------------------------------------------

// fakeProbe is a CheckoutProbe that answers what the test set and counts its
// calls.
type fakeProbe struct {
	clean bool
	err   error
	calls int
}

func (p *fakeProbe) Clean(context.Context) (bool, error) {
	p.calls++
	return p.clean, p.err
}

// fakeStarter is an ApplyStarter that records the tasks it started.
type fakeStarter struct {
	ids []string
	err error
}

func (s *fakeStarter) StartApply(_ context.Context, task string) error {
	s.ids = append(s.ids, task)
	return s.err
}

// failingTasks is an ApplySource whose Tasks fails; the rest comes from the
// real ledger it wraps.
type failingTasks struct{ ApplySource }

func (failingTasks) Tasks() ([]ledger.Task, error) { return nil, errors.New("boom") }

// fakeApplyTicker is an ApplyTicker that answers what the test set and records
// the now of every call.
type fakeApplyTicker struct {
	waiting bool
	err     error
	nows    []time.Time
}

func (f *fakeApplyTicker) Tick(_ context.Context, now time.Time) (bool, error) {
	f.nows = append(f.nows, now)
	return f.waiting, f.err
}

// --- fixture ----------------------------------------------------------------

// applyNow is the fixture time of the trigger tests.
var applyNow = time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)

// applyFixture is a real temp ledger with a clean probe and a fake starter.
type applyFixture struct {
	l     *ledger.Ledger
	probe *fakeProbe
	st    *fakeStarter
	tr    *ApplyTrigger
}

// newApplyFixture opens a temp ledger and builds a trigger over it.
func newApplyFixture(t *testing.T) *applyFixture {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	probe := &fakeProbe{clean: true}
	st := &fakeStarter{}
	return &applyFixture{
		l:     l,
		probe: probe,
		st:    st,
		tr:    &ApplyTrigger{Source: l, Checkout: probe, Starter: st},
	}
}

// readyLine is the line flow records when a task ends at the ready stage.
func readyLine(sha string) string {
	return "ready: verified " + sha + ", waits for a clean checkout"
}

// heldLine is the line flow records when a held squash task ends at the ready
// stage.
func heldLine(sha string) string {
	return "ready: held " + sha + ", continue lands it as a squash commit"
}

// task makes a task in the given status and returns its id.
func (f *applyFixture) task(t *testing.T, status string) string {
	t.Helper()
	id, err := f.l.NewTask("t", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if status != "open" {
		if err := f.l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus %s %s: %v", id, status, err)
		}
	}
	return id
}

// readyTask makes a task with a ready line and the ready status.
func (f *applyFixture) readyTask(t *testing.T, sha string) string {
	t.Helper()
	id := f.task(t, "open")
	f.event(t, id, "merge", readyLine(sha))
	if err := f.l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus %s ready: %v", id, err)
	}
	return id
}

// event adds one event to a task.
func (f *applyFixture) event(t *testing.T, id, kind, line string) {
	t.Helper()
	if err := f.l.AddEvent(id, kind, line); err != nil {
		t.Fatalf("AddEvent %s %s: %v", id, kind, err)
	}
}

// events returns the events of a task.
func (f *applyFixture) events(t *testing.T, id string) []ledger.Event {
	t.Helper()
	events, err := f.l.Events(id)
	if err != nil {
		t.Fatalf("Events %s: %v", id, err)
	}
	return events
}

// setLock writes the apply lock value as it is, without Claim's own clock.
func (f *applyFixture) setLock(t *testing.T, value string) {
	t.Helper()
	if err := f.l.SetSetting(applyLockKey, value); err != nil {
		t.Fatalf("SetSetting %s: %v", applyLockKey, err)
	}
}

// tick runs one trigger tick at now.
func (f *applyFixture) tick(t *testing.T, now time.Time) bool {
	t.Helper()
	waiting, err := f.tr.Tick(context.Background(), now)
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	return waiting
}

// --- tests ------------------------------------------------------------------

// TestApplyTriggerStartsTheOldestReady: the oldest ready line ranks the task,
// not the task's age, and a start writes no row.
func TestApplyTriggerStartsTheOldestReady(t *testing.T) {
	f := newApplyFixture(t)
	t1 := f.task(t, "open")
	t2 := f.task(t, "open")
	// T-2's ready line comes first, so its event id is the lower one.
	f.event(t, t2, "merge", readyLine("aaaa"))
	f.event(t, t1, "merge", readyLine("bbbb"))
	for _, id := range []string{t1, t2} {
		if err := f.l.SetStatus(id, "ready"); err != nil {
			t.Fatalf("SetStatus %s ready: %v", id, err)
		}
	}

	if !f.tick(t, applyNow) {
		t.Fatalf("Tick waiting = false, want true")
	}
	if len(f.st.ids) != 1 || f.st.ids[0] != t2 {
		t.Fatalf("started %v, want [%s] (the oldest ready line)", f.st.ids, t2)
	}
	if f.probe.calls != 1 {
		t.Fatalf("probe calls = %d, want 1", f.probe.calls)
	}
	if got := len(f.events(t, t1)); got != 1 {
		t.Fatalf("T-1 events = %d, want 1 (a start writes no row)", got)
	}
	if got := len(f.events(t, t2)); got != 1 {
		t.Fatalf("T-2 events = %d, want 1 (a start writes no row)", got)
	}
}

// TestApplyTriggerUsesTheNewestReadyLine: a task ranks by its newest ready
// line, and a ready task without one is no candidate.
func TestApplyTriggerUsesTheNewestReadyLine(t *testing.T) {
	t.Run("newest ready line ranks the task", func(t *testing.T) {
		f := newApplyFixture(t)
		t1 := f.task(t, "open")
		t2 := f.task(t, "open")
		f.event(t, t1, "merge", readyLine("aaaa"))
		f.event(t, t2, "merge", readyLine("bbbb"))
		f.event(t, t1, "merge", readyLine("cccc"))
		for _, id := range []string{t1, t2} {
			if err := f.l.SetStatus(id, "ready"); err != nil {
				t.Fatalf("SetStatus %s ready: %v", id, err)
			}
		}

		if !f.tick(t, applyNow) {
			t.Fatalf("Tick waiting = false, want true")
		}
		if len(f.st.ids) != 1 || f.st.ids[0] != t2 {
			t.Fatalf("started %v, want [%s] (T-1 counts from its newest ready line)", f.st.ids, t2)
		}
	})

	t.Run("a ready task without a ready line is no candidate", func(t *testing.T) {
		f := newApplyFixture(t)
		f.task(t, "ready")

		if !f.tick(t, applyNow) {
			t.Fatalf("Tick waiting = false, want true")
		}
		if f.probe.calls != 0 {
			t.Fatalf("probe calls = %d, want 0", f.probe.calls)
		}
		if len(f.st.ids) != 0 {
			t.Fatalf("started %v, want none", f.st.ids)
		}
	})
}

// TestApplyTriggerSkipsHeldBehindVerified: the newest ready line decides,
// even when an older verified line exists. A newer held line makes the task no
// candidate: no start, no dry-run row, and the ready status still reports
// waiting.
func TestApplyTriggerSkipsHeldBehindVerified(t *testing.T) {
	for _, dry := range []bool{false, true} {
		name := "start"
		if dry {
			name = "dry run"
		}
		t.Run(name, func(t *testing.T) {
			f := newApplyFixture(t)
			f.tr.DryRun = dry
			id := f.task(t, "open")
			f.event(t, id, "merge", readyLine("aaaa"))
			f.event(t, id, "merge", heldLine("bbbb"))
			if err := f.l.SetStatus(id, "ready"); err != nil {
				t.Fatalf("SetStatus %s ready: %v", id, err)
			}

			if !f.tick(t, applyNow) {
				t.Fatalf("Tick waiting = false, want true")
			}
			if len(f.st.ids) != 0 {
				t.Fatalf("started %v, want none (the newest ready line is held)", f.st.ids)
			}
			if got := len(f.events(t, id)); got != 2 {
				t.Fatalf("T-1 events = %d, want 2 (held task writes no row)", got)
			}
		})
	}
}

// TestApplyTriggerNoReadyTask: with no ready task the trigger reads nothing
// else and starts nothing.
func TestApplyTriggerNoReadyTask(t *testing.T) {
	f := newApplyFixture(t)
	f.task(t, "working")
	f.task(t, "done")
	f.task(t, "stopped")

	if f.tick(t, applyNow) {
		t.Fatalf("Tick waiting = true, want false")
	}
	if f.probe.calls != 0 {
		t.Fatalf("probe calls = %d, want 0", f.probe.calls)
	}
	if len(f.st.ids) != 0 {
		t.Fatalf("started %v, want none", f.st.ids)
	}
	if got := len(f.events(t, "T-1")); got != 0 {
		t.Fatalf("T-1 events = %d, want 0", got)
	}
}

// TestApplyTriggerQuietOnADirtyCheckout: a dirty main checkout writes nothing
// and starts nothing, and the next tick tries again with no wait.
func TestApplyTriggerQuietOnADirtyCheckout(t *testing.T) {
	f := newApplyFixture(t)
	id := f.readyTask(t, "aaaa")
	f.probe.clean = false

	if !f.tick(t, applyNow) {
		t.Fatalf("Tick waiting = false, want true")
	}
	if len(f.st.ids) != 0 {
		t.Fatalf("started %v on a dirty checkout, want none", f.st.ids)
	}
	if got := len(f.events(t, id)); got != 1 {
		t.Fatalf("T-1 events = %d, want 1 (a dirty checkout writes no row)", got)
	}

	f.probe.clean = true
	if !f.tick(t, applyNow) {
		t.Fatalf("second Tick waiting = false, want true")
	}
	if len(f.st.ids) != 1 || f.st.ids[0] != id {
		t.Fatalf("started %v, want [%s] (retried, nothing had started)", f.st.ids, id)
	}
}

// TestApplyTriggerQuietWhileTheLockIsHeld: an unexpired apply lock keeps the
// trigger quiet; an expired lock, a lock value without an expiry and a value
// that does not parse all count as free, as Claim's own rule does.
func TestApplyTriggerQuietWhileTheLockIsHeld(t *testing.T) {
	lock := func(expiry time.Time) string {
		return fmt.Sprintf("%d:T-9", expiry.Unix())
	}

	t.Run("held", func(t *testing.T) {
		f := newApplyFixture(t)
		id := f.readyTask(t, "aaaa")
		f.setLock(t, lock(applyNow.Add(time.Hour)))

		if !f.tick(t, applyNow) {
			t.Fatalf("Tick waiting = false, want true")
		}
		if f.probe.calls != 0 {
			t.Fatalf("probe calls = %d, want 0 under a held lock", f.probe.calls)
		}
		if len(f.st.ids) != 0 {
			t.Fatalf("started %v under a held lock, want none", f.st.ids)
		}
		if got := len(f.events(t, id)); got != 1 {
			t.Fatalf("T-1 events = %d, want 1 (a held lock writes no row)", got)
		}
	})

	free := []struct {
		name  string
		value string
	}{
		{"expired", lock(applyNow.Add(-time.Minute))},
		{"no expiry", "x:T-9"},
		{"no colon", "x"},
	}
	for _, tc := range free {
		t.Run(tc.name, func(t *testing.T) {
			f := newApplyFixture(t)
			id := f.readyTask(t, "aaaa")
			f.setLock(t, tc.value)

			if !f.tick(t, applyNow) {
				t.Fatalf("Tick waiting = false, want true")
			}
			if len(f.st.ids) != 1 || f.st.ids[0] != id {
				t.Fatalf("started %v with lock %q, want [%s]", f.st.ids, tc.value, id)
			}
		})
	}
}

// TestApplyTriggerReadErrors: a probe error and a Tasks error are returned
// wrapped, and neither starts anything or writes a row.
func TestApplyTriggerReadErrors(t *testing.T) {
	t.Run("probe", func(t *testing.T) {
		f := newApplyFixture(t)
		id := f.readyTask(t, "aaaa")
		f.probe.err = errors.New("git status failed")

		_, err := f.tr.Tick(context.Background(), applyNow)
		if err == nil || !strings.Contains(err.Error(), "read the main checkout") {
			t.Fatalf("Tick error = %v, want it to name the main checkout read", err)
		}
		if len(f.st.ids) != 0 {
			t.Fatalf("started %v after a probe error, want none", f.st.ids)
		}
		if got := len(f.events(t, id)); got != 1 {
			t.Fatalf("T-1 events = %d, want 1 (a probe error writes no row)", got)
		}
	})

	t.Run("tasks", func(t *testing.T) {
		f := newApplyFixture(t)
		f.tr.Source = failingTasks{f.l}

		_, err := f.tr.Tick(context.Background(), applyNow)
		if err == nil || !strings.Contains(err.Error(), "read the tasks") {
			t.Fatalf("Tick error = %v, want it to name the tasks read", err)
		}
	})
}

// TestApplyTriggerRetryWait: a start that left no event waits applyRetryAfter;
// a new event frees the task at once; a failed start waits too.
func TestApplyTriggerRetryWait(t *testing.T) {
	f := newApplyFixture(t)
	t1 := f.task(t, "open")
	t2 := f.task(t, "open")
	f.event(t, t1, "merge", readyLine("aaaa"))
	f.event(t, t2, "merge", readyLine("bbbb"))
	for _, id := range []string{t1, t2} {
		if err := f.l.SetStatus(id, "ready"); err != nil {
			t.Fatalf("SetStatus %s ready: %v", id, err)
		}
	}

	f.tick(t, applyNow)
	if len(f.st.ids) != 1 || f.st.ids[0] != t1 {
		t.Fatalf("started %v, want [%s]", f.st.ids, t1)
	}

	// One minute later T-1 still waits, so the next oldest goes.
	f.tick(t, applyNow.Add(time.Minute))
	if len(f.st.ids) != 2 || f.st.ids[1] != t2 {
		t.Fatalf("started %v at +1m, want T-2 next", f.st.ids)
	}

	// Both wait now: nothing starts.
	f.tick(t, applyNow.Add(2*time.Minute))
	if len(f.st.ids) != 2 {
		t.Fatalf("started %v at +2m, want no new start", f.st.ids)
	}

	// A new event on T-1 ends its wait at once.
	f.event(t, t1, "dispatch", "apply: the main checkout is not clean; T-1 stays ready")
	f.tick(t, applyNow.Add(3*time.Minute))
	if len(f.st.ids) != 3 || f.st.ids[2] != t1 {
		t.Fatalf("started %v at +3m, want T-1 again after its new event", f.st.ids)
	}

	// T-2's five minutes are over at +6m, while T-1 waits from +3m.
	f.tick(t, applyNow.Add(6*time.Minute))
	if len(f.st.ids) != 4 || f.st.ids[3] != t2 {
		t.Fatalf("started %v at +6m, want T-2 again (its wait is over)", f.st.ids)
	}

	t.Run("a failed start waits too", func(t *testing.T) {
		g := newApplyFixture(t)
		id := g.readyTask(t, "aaaa")
		g.st.err = errors.New("spawn failed")

		_, err := g.tr.Tick(context.Background(), applyNow)
		if err == nil || !strings.Contains(err.Error(), "start the apply of "+id) {
			t.Fatalf("Tick error = %v, want it to name the failed start", err)
		}
		g.tick(t, applyNow.Add(time.Minute))
		if len(g.st.ids) != 1 {
			t.Fatalf("started %v within the wait after a failed start, want one try", g.st.ids)
		}
	})
}

// TestApplyTriggerDryRunOncePerReadyLine: dry run writes one row per ready
// line, never one per tick, and never starts anything.
func TestApplyTriggerDryRunOncePerReadyLine(t *testing.T) {
	f := newApplyFixture(t)
	f.tr.DryRun = true
	id := f.readyTask(t, "aaaa")

	f.tick(t, applyNow)
	events := f.events(t, id)
	if len(events) != 2 {
		t.Fatalf("T-1 events = %d after the first dry-run tick, want 2", len(events))
	}
	row := events[1]
	if row.Kind != "watchdog" || row.Line != "would apply "+id+" [dry-run]" {
		t.Fatalf("row = %q %q, want the would-apply watchdog row", row.Kind, row.Line)
	}
	if len(f.st.ids) != 0 {
		t.Fatalf("started %v in dry run, want none", f.st.ids)
	}

	// The same ready line writes no second row.
	f.tick(t, applyNow.Add(time.Minute))
	if got := len(f.events(t, id)); got != 2 {
		t.Fatalf("T-1 events = %d after the second dry-run tick, want 2", got)
	}

	// A new ready line is one more row.
	f.event(t, id, "merge", readyLine("bbbb"))
	f.tick(t, applyNow.Add(2*time.Minute))
	if got := len(f.events(t, id)); got != 4 {
		t.Fatalf("T-1 events = %d after a new ready line, want 4", got)
	}

	// A dirty checkout and a held lock write nothing.
	f.event(t, id, "merge", readyLine("cccc"))
	f.probe.clean = false
	f.tick(t, applyNow.Add(3*time.Minute))
	if got := len(f.events(t, id)); got != 5 {
		t.Fatalf("T-1 events = %d on a dirty checkout, want 5", got)
	}
	f.probe.clean = true
	f.setLock(t, fmt.Sprintf("%d:T-9", applyNow.Add(time.Hour).Unix()))
	f.tick(t, applyNow.Add(4*time.Minute))
	if got := len(f.events(t, id)); got != 5 {
		t.Fatalf("T-1 events = %d under a held lock, want 5", got)
	}
}

// TestLoopCallsTheApplyTrigger: the loop calls the trigger once per tick with
// the tick's now, and its error becomes a warning.
func TestLoopCallsTheApplyTrigger(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	clock := &loopClock{now: now}
	l := idleLoop(clock, &idleObserver{}, 0)
	fake := &fakeApplyTicker{err: errors.New("boom")}
	l.Apply = fake

	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(fake.nows) != 1 || !fake.nows[0].Equal(now) {
		t.Fatalf("trigger calls at %v, want one at %v", fake.nows, now)
	}
	if !strings.Contains(strings.Join(l.Warnings(), "\n"), "apply trigger: boom") {
		t.Fatalf("warnings = %v, want the apply trigger warning", l.Warnings())
	}
}

// TestLoopReadyKeepsTheWatchdogAlive: a ready task waiting for the trigger is
// a busy source, so the watchdog stays while it waits and exits once it is
// gone.
func TestLoopReadyKeepsTheWatchdogAlive(t *testing.T) {
	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	clock := &loopClock{now: now}
	l := idleLoop(clock, &idleObserver{}, 15*time.Minute)
	fake := &fakeApplyTicker{waiting: true}
	l.Apply = fake

	for _, at := range []time.Time{now, now.Add(15 * time.Minute), now.Add(time.Hour)} {
		clock.set(at)
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick at %s: %v", at, err)
		}
	}

	fake.waiting = false
	clock.set(now.Add(time.Hour + time.Minute))
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("tick that starts the idle clock: %v", err)
	}
	clock.set(now.Add(time.Hour + 16*time.Minute))
	if err := l.Tick(context.Background()); !errors.Is(err, ErrWatchdogIdle) {
		t.Fatalf("tick after the idle duration = %v, want the idle exit", err)
	}
}
