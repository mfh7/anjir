package loop_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/board"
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
