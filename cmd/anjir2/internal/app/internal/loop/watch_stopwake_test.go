package loop_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// stopWakeEnv is the observer fixture with the all-idle settings and the
// STOPWAKE step armed.
type stopWakeEnv struct {
	f   *observerFixture
	set *idleLedger
}

func newStopWakeEnv(t *testing.T) *stopWakeEnv {
	t.Helper()
	now := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	set := &idleLedger{vals: map[string]string{"manager.pane": "m1", "architect.pane": "a1"}, readErr: map[string]error{}}
	f.manager.configured = true
	f.manager.pane = "m1"
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.obs.WithAllIdle(set, "architect.pane", "manager", "architect")
	return &stopWakeEnv{f: f, set: set}
}

// tick parks the all-idle nudge, moves the clock to at, and observes once.
func (e *stopWakeEnv) tick(t *testing.T, at time.Time) loop.TickResult {
	t.Helper()
	e.set.vals["manager.nudged-idle"] = "2026-11-01T00:00:00Z"
	e.f.clock.now = at
	return e.f.tick(t)
}

// readyBlock is a manager screen tail holding one complete stage-1 report.
const readyBlock = "doing things\nTERHALANG: db down\nBUTUH: a decision\nSUDAH DICOBA: ping, failed\n"

func wakeCount(in watchdog.Input) int {
	n := 0
	for _, a := range watchdog.Evaluate(in) {
		if a.Kind == "wake" {
			n++
		}
	}
	return n
}

func hasWarning(ws []string, want string) bool {
	for _, w := range ws {
		if strings.Contains(w, want) {
			return true
		}
	}
	return false
}

func TestTickStopWakeFacts(t *testing.T) {
	base := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)

	t.Run("ready-after-idle transitions active 0 to 1 on the one clock", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.obs.WithStopWake(20*time.Minute, 2)
		e.f.panes.tails["m1"] = "nothing here"
		// First the manager idles with NOTHING active: no facts, no wake.
		e.f.tasks.act = 0
		res := e.tick(t, base)
		if res.Input.ManagerWakeAfter != 0 || res.Input.ActiveTasks != 0 {
			t.Fatalf("no active ticket must feed no wake facts: %+v", res.Input)
		}
		// A ticket becomes ready 25 minutes into the SAME idle episode: the
		// idle is measured from the episode start, so the first active tick is
		// already due (D-2833 finding 2, one clock).
		e.f.tasks.act = 1
		res = e.tick(t, base.Add(25*time.Minute))
		in := res.Input
		if in.ManagerWakeAfter != 20*time.Minute || in.ManagerWakeRetries != 2 || in.ActiveTasks != 1 {
			t.Fatalf("wake facts = %+v", in)
		}
		if !in.ManagerWakePeriod.Equal(res.ManagerIdleSince) {
			t.Fatalf("period %v, want the idle start %v", in.ManagerWakePeriod, res.ManagerIdleSince)
		}
		if wakeCount(in) != 1 {
			t.Fatalf("the tick the ticket turns ready is due: %d", wakeCount(in))
		}
	})

	t.Run("not idle reads nothing", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.obs.WithStopWake(20*time.Minute, 2)
		e.f.tasks.act = 1
		e.f.manager.state.Status = "working"
		e.f.panes.tails["m1"] = readyBlock
		res := e.tick(t, base.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || res.Input.ManagerBlocked || res.Input.ActiveTasks != 0 {
			t.Fatalf("a working manager feeds no wake facts: %+v", res.Input)
		}
	})

	t.Run("failed reads hold, fail closed", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.obs.WithStopWake(20*time.Minute, 2)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = readyBlock
		e.tick(t, base)
		e.f.tasks.actErr = errors.New("db locked")
		res := e.tick(t, base.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || !hasWarning(res.Warnings, "active tasks") {
			t.Fatalf("unknown active count must hold: %+v %v", res.Input, res.Warnings)
		}
		e.f.tasks.actErr = nil
		e.f.panes.tailErr["m1"] = errors.New("pane_not_found")
		res = e.tick(t, base.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || res.Input.ManagerBlocked || !hasWarning(res.Warnings, "manager wake tail") {
			t.Fatalf("a failed tail read holds and claims no block: %+v %v", res.Input, res.Warnings)
		}
		e.f.panes.tailErr["m1"] = nil
		e.set.readErr["seat.manager.api-error"] = errors.New("read locked")
		res = e.tick(t, base.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || !hasWarning(res.Warnings, "manager api-error") {
			t.Fatalf("a failed api-error read must hold: %+v %v", res.Input, res.Warnings)
		}
	})

	t.Run("seat api-error holds the wake only", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.obs.WithStopWake(20*time.Minute, 2)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		e.set.vals["seat.manager.api-error"] = "overloaded_error"
		res := e.tick(t, base.Add(25*time.Minute))
		if !res.Input.ManagerAPIError || res.Input.ManagerWakeAfter == 0 || wakeCount(res.Input) != 0 {
			t.Fatalf("api-error must hold the wake only: %+v", res.Input)
		}
	})

	t.Run("blocked holds and boards", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.obs.WithStopWake(20*time.Minute, 2)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = readyBlock
		res := e.tick(t, base.Add(25*time.Minute))
		if !res.Input.ManagerBlocked || res.Input.ManagerWakeAfter == 0 || wakeCount(res.Input) != 0 {
			t.Fatalf("a readable TERHALANG block holds the wake: %+v", res.Input)
		}
		if got := e.set.vals[watchdogstate.ManagerWaitKey]; got != board.BlockedLine("db down") {
			t.Fatalf("manager-wait = %q, want the blocked line", got)
		}
	})
}

func TestTickStopWakeStaleReport(t *testing.T) {
	base := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	e := newStopWakeEnv(t)
	e.f.obs.WithStopWake(20*time.Minute, 2)
	e.f.tasks.act = 1
	e.f.panes.tails["m1"] = readyBlock
	e.tick(t, base)
	if got := e.set.vals[watchdogstate.ManagerWaitKey]; got != board.BlockedLine("db down") {
		t.Fatalf("manager-wait = %q", got)
	}
	// A working turn moves the screen away from the block.
	e.f.manager.state.Status = "working"
	e.tick(t, base.Add(30*time.Second))
	e.f.panes.tails["m1"] = "new turn output, no report"
	e.f.manager.state.Status = "idle"
	res := e.tick(t, base.Add(time.Minute))
	if res.Input.ManagerBlocked {
		t.Fatal("the same-tick parse must lose a block the screen moved away from")
	}
	if got := e.set.vals[watchdogstate.ManagerWaitKey]; got == board.BlockedLine("db down") {
		t.Fatalf("manager-wait still holds the gone block: %q", got)
	}
	if !res.Input.ManagerWakePeriod.Equal(res.ManagerIdleSince) {
		t.Fatalf("episode did not restart from the new idle start: %+v", res.Input)
	}
	if wakeCount(res.Input) != 0 {
		t.Fatalf("the fresh episode is not due yet: %d", wakeCount(res.Input))
	}
}

func TestTickStopWakeStaleBlockIntact(t *testing.T) {
	base := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	e := newStopWakeEnv(t)
	e.f.obs.WithStopWake(20*time.Minute, 2)
	e.f.tasks.act = 1
	e.f.panes.tails["m1"] = readyBlock
	e.tick(t, base)
	// A working turn leaving the block INSIDE the 40-line tail keeps the
	// hold: the bound is the tail window (D-2829 correction 2).
	e.f.manager.state.Status = "working"
	e.tick(t, base.Add(30*time.Second))
	e.f.manager.state.Status = "idle"
	res := e.tick(t, base.Add(time.Minute))
	if !res.Input.ManagerBlocked {
		t.Fatal("an intact block in the tail must keep holding")
	}
	if got := e.set.vals[watchdogstate.ManagerWaitKey]; got != board.BlockedLine("db down") {
		t.Fatalf("manager-wait = %q, want the blocked line restored", got)
	}
	// The hold ENDS when the block leaves the window.
	e.f.panes.tails["m1"] = strings.Repeat("output line\n", 41) + "done with it"
	res = e.tick(t, base.Add(2*time.Minute))
	if res.Input.ManagerBlocked || res.Input.ManagerWakeAfter == 0 {
		t.Fatalf("a block gone from the tail must release the hold: %+v", res.Input)
	}
}

const wokenKey = "manager.woken-since"

func countKind(in watchdog.Input, kind string) int {
	n := 0
	for _, a := range watchdog.Evaluate(in) {
		if a.Kind == kind {
			n++
		}
	}
	return n
}

// wakelessEvents is an EventSource that does not answer WakeRowsSince: the
// recount source is absent and the observer must hold, never arm a wake.
type wakelessEvents struct{}

func (wakelessEvents) WatchdogEvents(string) ([]string, error)        { return nil, nil }
func (wakelessEvents) ManagerEventsSince(time.Time) ([]string, error) { return nil, nil }
func (wakelessEvents) LastWatchdogAction(string, string, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func TestTickStopWakeMarkPacing(t *testing.T) {
	base := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	rfc := func(at time.Time) string { return at.UTC().Format(time.RFC3339) }
	arm := func(e *stopWakeEnv) { e.f.obs.WithStopWake(20*time.Minute, 2) }

	t.Run("mark feeds the rule and paces", func(t *testing.T) {
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		last := first.Input.ManagerWakePeriod
		e.set.vals[wokenKey] = rfc(last) + "|1|" + rfc(last.Add(20*time.Minute)) + "|"
		res := e.tick(t, last.Add(25*time.Minute))
		if res.Input.ManagerWakes != 1 || !res.Input.ManagerLastWake.Equal(last.Add(20*time.Minute)) {
			t.Fatalf("mark facts = %d/%v", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
		if got := countKind(res.Input, "wake"); got != 0 {
			t.Fatalf("a five-minute-old row must pace the retry: %d", got)
		}
		res = e.tick(t, last.Add(40*time.Minute))
		if got := countKind(res.Input, "wake"); got != 1 {
			t.Fatalf("after a full threshold the second wake is due: %d", got)
		}
	})

	t.Run("stale mark with a newer accepted row counts from the rows", func(t *testing.T) {
		// Attempt 2 was written as a row but its mark store failed: the valid
		// old mark (1 attempt) must not hide the new row, or every eligible
		// tick would re-offer attempt 2 past the cap.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.set.vals[wokenKey] = rfc(p) + "|1|" + rfc(p.Add(time.Minute)) + "|"
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute)},
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(21 * time.Minute)},
		}
		res := e.tick(t, p.Add(22*time.Minute))
		if res.Input.ManagerWakes != 2 || !res.Input.ManagerLastWake.Equal(p.Add(21*time.Minute)) {
			t.Fatalf("reconciled state = %d/%v, want 2 and the newer row", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
		if countKind(res.Input, "wake") != 0 || countKind(res.Input, "stopwake-escalate") != 1 {
			t.Fatalf("spent attempts escalate once offered, never a third wake: %+v", res.Input)
		}
	})

	t.Run("subsecond episode start matches its second-precision mark", func(t *testing.T) {
		// SystemClock carries subseconds and RFC3339 drops them: the reader
		// must match the mark at second precision (the contract the C5 writer
		// keeps by storing ledger row times).
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base.Add(400*time.Millisecond))
		p := first.Input.ManagerWakePeriod
		if p.Nanosecond() == 0 {
			t.Fatal("fixture lost the subsecond")
		}
		e.set.vals[wokenKey] = rfc(p) + "|1|" + rfc(p) + "|"
		res := e.tick(t, base.Add(10*time.Minute))
		if res.Input.ManagerWakes != 1 || !res.Input.ManagerLastWake.Equal(p.Truncate(time.Second)) {
			t.Fatalf("second-precision mark of the same episode must stand: %+v", res.Input)
		}
		if countKind(res.Input, "wake") != 0 {
			t.Fatal("a stored attempt 1 ten minutes old must pace, not re-arm")
		}
		if got := countKind(e.tick(t, base.Add(25*time.Minute)).Input, "wake"); got != 1 {
			t.Fatalf("after the full threshold the matched mark still wakes: %d", got)
		}
	})

	t.Run("malformed field four leaves the mark unusable", func(t *testing.T) {
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.set.vals[wokenKey] = rfc(p) + "|2|" + rfc(p.Add(time.Minute)) + "|not-a-time"
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(2 * time.Minute)},
		}
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakes != 1 || !res.Input.ManagerLastWake.Equal(p.Add(2*time.Minute)) {
			t.Fatalf("an unusable mark reads as no mark: state %d/%v, want the rows alone", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
	})

	t.Run("history read error holds even with a usable mark", func(t *testing.T) {
		// The T-1303 follow-up ruling: a STALE same-episode mark (attempt 1,
		// old row time) must not stand on its own when the history read fails,
		// or attempt 2 becomes re-offerable past what the rows recorded.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.set.vals[wokenKey] = rfc(p) + "|1|" + rfc(p) + "|"
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute)},
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(21 * time.Minute)},
		}
		e.f.events.wakeErr = errors.New("db locked")
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || res.Input.ManagerWakes != 0 ||
			!hasWarning(res.Warnings, "manager wake rows") {
			t.Fatalf("stale mark + failed history must hold, never re-arm from the mark: %+v %v", res.Input, res.Warnings)
		}
		if got := countKind(res.Input, "wake"); got != 0 {
			t.Fatalf("no facts means no wake: %d", got)
		}
		e.set.vals[wokenKey] = ""
		res = e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || !hasWarning(res.Warnings, "manager wake rows") {
			t.Fatalf("no mark + failed history must hold: %+v %v", res.Input, res.Warnings)
		}
	})

	t.Run("no wake-row source holds the wake", func(t *testing.T) {
		e := newStopWakeEnv(t)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		e.tick(t, base)
		obs := loop.NewObserver(e.f.runs, e.f.panes, e.f.reports, e.f.tasks, wakelessEvents{},
			e.f.manager, e.f.clock, 10*time.Minute).
			WithRoles("code-writer", "code-reviewer").
			WithAllIdle(e.set, "architect.pane", "manager", "architect")
		obs.WithStopWake(20*time.Minute, 2)
		e.set.vals["manager.nudged-idle"] = "2026-11-01T00:00:00Z"
		e.f.clock.now = base.Add(25 * time.Minute)
		res, err := obs.Tick(context.Background())
		if err != nil {
			t.Fatalf("Tick: %v", err)
		}
		if res.Input.ManagerWakeAfter != 0 || !hasWarning(res.Warnings, "manager wake rows: no recount source") {
			t.Fatalf("an unverifiable wake state must hold, never arm a first wake: %+v %v", res.Input, res.Warnings)
		}
	})

	t.Run("a row with a malformed time holds the wake", func(t *testing.T) {
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.set.vals[wokenKey] = rfc(p) + "|1|" + rfc(p) + "|"
		e.f.events.wake = []fakeManagerRow{{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute), badTime: true}}
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakeAfter != 0 || !hasWarning(res.Warnings, "manager wake rows") {
			t.Fatalf("a row whose time cannot be read leaves the state unknown: hold even with a usable mark: %+v %v", res.Input, res.Warnings)
		}
	})

	t.Run("a failed row paces the recount without counting an attempt", func(t *testing.T) {
		// Data-level pin of the row shape under the architect's row contract:
		// a manager-wake-failed sibling with no provisional row left to cancel
		// dates the pacing clock and never raises the counted attempts.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(20 * time.Minute)},
		}
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakes != 0 || !res.Input.ManagerLastWake.Equal(p.Add(20*time.Minute)) {
			t.Fatalf("failed row: state %d/%v, want 0 attempts and the failed row time", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
		if countKind(res.Input, "wake") != 0 {
			t.Fatal("the failed row must pace the next wake")
		}
		if countKind(e.tick(t, p.Add(40*time.Minute)).Input, "wake") != 1 {
			t.Fatal("a full threshold past the failed row makes the wake due again")
		}
	})

	t.Run("paired failures spend nothing and only pace", func(t *testing.T) {
		// Row contract pin 1: two provisional/failed pairs leave the cap of
		// two untouched, and the next wake is eligible only a full threshold
		// past the last failure row.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(time.Minute)},
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(2 * time.Minute)},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(3 * time.Minute)},
		}
		res := e.tick(t, p.Add(21*time.Minute))
		if res.Input.ManagerWakes != 0 || !res.Input.ManagerLastWake.Equal(p.Add(3*time.Minute)) {
			t.Fatalf("two pairs must spend zero attempts: %d/%v", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
		if countKind(res.Input, "wake") != 0 || countKind(res.Input, "stopwake-escalate") != 0 {
			t.Fatalf("paired failures pace, never exhaust the cap: %+v", res.Input)
		}
		if got := countKind(e.tick(t, p.Add(23*time.Minute)).Input, "wake"); got != 1 {
			t.Fatalf("a full threshold past the last failure row wakes again: %d", got)
		}
	})

	t.Run("an unmatched provisional row counts as accepted", func(t *testing.T) {
		// Row contract pin 2: the record-first row without its failure sibling
		// (a crash before the Prompt outcome) spends one attempt.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute)},
		}
		res := e.tick(t, p.Add(20*time.Minute))
		if res.Input.ManagerWakes != 1 || !res.Input.ManagerLastWake.Equal(p.Add(time.Minute)) {
			t.Fatalf("an unmatched provisional row must count conservatively: %d/%v", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
		if countKind(res.Input, "wake") != 0 {
			t.Fatal("the counted attempt paces like an accepted one")
		}
		if got := countKind(e.tick(t, p.Add(21*time.Minute)).Input, "wake"); got != 1 {
			t.Fatalf("one of two spent leaves the cap open: %d", got)
		}
	})

	t.Run("interleaved panes pair by pane", func(t *testing.T) {
		// Row contract pin 3: wake m1, wake m2, failed m1 — m1 is matched
		// (zero spent), m2's unmatched row spends one attempt.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute)},
			{line: "manager-wake m2 " + watchdog.ManagerWakeText, at: p.Add(2 * time.Minute)},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(3 * time.Minute)},
		}
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakes != 1 {
			t.Fatalf("the failure row cancels only its own pane: %d", res.Input.ManagerWakes)
		}
		if !res.Input.ManagerLastWake.Equal(p.Add(3 * time.Minute)) {
			t.Fatalf("the failure row dates the clock: %v", res.Input.ManagerLastWake)
		}
	})

	t.Run("one failed sibling cancels one row only", func(t *testing.T) {
		// Row contract pin 5: with two provisional rows one failure leaves one
		// attempt spent; a repeated failure row cancels nothing further and
		// the count never goes below zero.
		e := newStopWakeEnv(t)
		arm(e)
		e.f.tasks.act = 1
		e.f.panes.tails["m1"] = "nothing here"
		first := e.tick(t, base)
		p := first.Input.ManagerWakePeriod
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p},
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p.Add(time.Minute)},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(2 * time.Minute)},
		}
		res := e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakes != 1 {
			t.Fatalf("one failure cancels the nearest provisional row only: %d", res.Input.ManagerWakes)
		}
		e.f.events.wake = []fakeManagerRow{
			{line: "manager-wake m1 " + watchdog.ManagerWakeText, at: p},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(time.Minute)},
			{line: "manager-wake-failed m1: prompt failed", at: p.Add(2 * time.Minute)},
		}
		res = e.tick(t, p.Add(25*time.Minute))
		if res.Input.ManagerWakes != 0 || !res.Input.ManagerLastWake.Equal(p.Add(2*time.Minute)) {
			t.Fatalf("a repeated failure row cancels nothing more: %d/%v", res.Input.ManagerWakes, res.Input.ManagerLastWake)
		}
	})
}

// countNotifier records how many lines reached the manager.
type countNotifier struct{ n int }

func (c *countNotifier) Notify(context.Context, string, string) error { c.n++; return nil }

// TestStopWakeRowReopensRowFEscalate pins the dedupe invariant the route
// accepts: a taskless wake row - accepted or failed - ends a RunID-0 escalate
// episode, so row (f) may carry exactly ONE further escalate and notify per
// such row, never one per tick. The wake rows are written here as the C5
// wake executor writes them.
func TestStopWakeRowReopensRowFEscalate(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	not := &countNotifier{}
	exec := &loop.Executor{Prompter: &stopWakePrompter{}, Notify: not, Recorder: l, Manager: "m1"}
	rowf := watchdog.Action{Kind: "escalate", Text: "what next?", Reason: "manager idle with open tasks after a nudge"}
	escalates := func() int {
		events, err := l.Events("")
		if err != nil {
			t.Fatalf("Events: %v", err)
		}
		n := 0
		for _, ev := range events {
			if ev.Kind == "escalate" {
				n++
			}
		}
		return n
	}
	add := func(line string) {
		if err := l.AddEvent("", "watchdog", line); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
	}
	runf := func(why string) {
		if err := exec.Execute(context.Background(), rowf); err != nil {
			t.Fatalf("%s: %v", why, err)
		}
	}
	runf("first")
	if escalates() != 1 || not.n != 1 {
		t.Fatalf("the first escalate: rows %d notifies %d", escalates(), not.n)
	}
	runf("repeat")
	if escalates() != 1 || not.n != 1 {
		t.Fatalf("the ordinary dedupe must hold before any wake row: rows %d notifies %d", escalates(), not.n)
	}
	add("manager-wake m1 " + watchdog.ManagerWakeText)
	runf("after accepted row")
	if escalates() != 2 || not.n != 2 {
		t.Fatalf("the wake row must end the episode, notify once with it: rows %d notifies %d", escalates(), not.n)
	}
	runf("again")
	if escalates() != 2 || not.n != 2 {
		t.Fatalf("one reopen per wake row, never per tick: rows %d notifies %d", escalates(), not.n)
	}
	add("manager-wake-failed m1: prompt failed")
	runf("after failed row")
	if escalates() != 3 || not.n != 3 {
		t.Fatalf("a manager-wake-failed row is episode-ending too, notify once each: rows %d notifies %d", escalates(), not.n)
	}
	runf("repeat after failed row")
	if escalates() != 3 || not.n != 3 {
		t.Fatalf("still one reopen per wake row after the failed one: rows %d notifies %d", escalates(), not.n)
	}
}

// stopWakePrompter answers nil, like a Prompt accepted on enqueue.
type stopWakePrompter struct{}

func (p *stopWakePrompter) Prompt(_ context.Context, _ string, _ string) error { return nil }
