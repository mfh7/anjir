package loop_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// heldLedger is the idle settings store plus the open decisions the hold reads.
type heldLedger struct {
	*idleLedger
	open []int64
}

func (h *heldLedger) OpenDecisionIDs() ([]int64, error) { return h.open, nil }

// newHeldEnv is the all-idle fixture whose observer reads open decisions from a
// fake, and whose manager pane is focused or not.
func newHeldEnv(t *testing.T, focused bool) (*idleEnv, *heldLedger) {
	t.Helper()
	e := newIdleEnv(t)
	h := &heldLedger{idleLedger: e.set}
	e.f.obs.WithAllIdle(h, "architect.pane", "manager", "architect")
	e.f.manager.state.Focused = focused
	return e, h
}

// TestIdleHeldFocusedManager: a focused manager pane gives no nudge and leaves
// manager.nudged-idle alone.
func TestIdleHeldFocusedManager(t *testing.T) {
	e, _ := newHeldEnv(t, true)
	e.set.vals["manager.nudged-idle"] = "kept"
	e.ticks(t, 6)
	e.wantNudges(t, 0)
	if e.set.vals["manager.nudged-idle"] != "kept" {
		t.Errorf("nudged-idle = %q, want it untouched", e.set.vals["manager.nudged-idle"])
	}
	if got := e.set.vals["watchdog.idle-held"]; !strings.HasPrefix(got, "manager pane focused (until ") {
		t.Errorf("idle-held = %q", got)
	}
}

// TestIdleHeldFocusLimit: the hold lasts 30 minutes from the period start; then
// the normal two-tick rule nudges once.
func TestIdleHeldFocusLimit(t *testing.T) {
	e, _ := newHeldEnv(t, true)
	e.tick(t) // period starts here
	start := e.f.clock.now
	e.f.clock.now = start.Add(29*time.Minute - 30*time.Second)
	e.tick(t) // 29 minutes
	e.wantNudges(t, 0)
	e.f.clock.now = start.Add(30*time.Minute - 30*time.Second)
	e.tick(t) // 30 minutes: hold over, first idle tick
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
	e.ticks(t, 4)
	e.wantNudges(t, 1)
	if got := e.set.vals["watchdog.idle-held"]; got != "" {
		t.Errorf("idle-held = %q after the hold ended", got)
	}
}

// TestIdleHeldFocusFlapDoesNotRenew: focus off and on inside a period keeps the
// period start, so the limit still counts from the first tick.
func TestIdleHeldFocusFlapDoesNotRenew(t *testing.T) {
	e, _ := newHeldEnv(t, true)
	e.tick(t)
	start := e.f.clock.now
	e.f.manager.state.Focused = false
	e.f.clock.now = start.Add(10*time.Minute - 30*time.Second)
	e.tick(t) // idle tick 1 of the normal rule, not yet due
	e.f.manager.state.Focused = true
	e.f.clock.now = start.Add(20*time.Minute - 30*time.Second)
	e.tick(t) // held again
	e.wantNudges(t, 0)
	e.f.clock.now = start.Add(30*time.Minute - 30*time.Second)
	e.tick(t)
	e.tick(t)
	e.wantNudges(t, 1)
}

// TestIdleHeldOpenDecision: an open decision holds with no time limit, and
// answering it brings back the normal two-tick nudge.
func TestIdleHeldOpenDecision(t *testing.T) {
	e, h := newHeldEnv(t, false)
	h.open = []int64{9}
	e.tick(t)
	e.f.clock.now = e.f.clock.now.Add(2 * time.Hour)
	e.tick(t)
	e.f.clock.now = e.f.clock.now.Add(5 * time.Hour)
	e.tick(t)
	e.wantNudges(t, 0)
	if got, want := e.set.vals["watchdog.idle-held"], "D-9 open (waiting for the user)"; got != want {
		t.Errorf("idle-held = %q, want %q", got, want)
	}
	h.open = nil
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
}

// TestIdleHeldBusyBeatsHeld: a busy part wins over a hold.
func TestIdleHeldBusyBeatsHeld(t *testing.T) {
	e, h := newHeldEnv(t, true)
	h.open = []int64{1}
	e.set.vals["manager.nudged-idle"] = "x"
	e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	e.ticks(t, 3)
	e.wantNudges(t, 0)
	if e.set.vals["manager.nudged-idle"] != "" {
		t.Error("busy did not clear nudged-idle")
	}
	if got := e.set.vals["watchdog.idle-held"]; got != "" {
		t.Errorf("idle-held = %q while busy", got)
	}
}

// TestIdleHeldArchitectFocusIgnored: only the manager pane's focus holds.
func TestIdleHeldArchitectFocusIgnored(t *testing.T) {
	e, _ := newHeldEnv(t, false)
	e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle", Focused: true}
	e.ticks(t, 2)
	e.wantNudges(t, 1)
}

// TestIdleHeldWaitUntilMark: a manager wait-until mark in the future holds the
// all-idle nudge and shows its line; once the mark is past, the normal two-tick
// rule nudges once and the held line is cleared.
func TestIdleHeldWaitUntilMark(t *testing.T) {
	e, _ := newHeldEnv(t, false)
	mark := e.f.clock.now.Add(2 * time.Hour)
	e.set.vals["seat.manager.wait-until"] = strconv.FormatInt(mark.Unix(), 10) + "|waiting for the provider reset"
	want := "manager waits until " + mark.Local().Format("15:04") + ": waiting for the provider reset"

	for _, at := range []time.Time{e.f.clock.now, e.f.clock.now.Add(time.Hour), e.f.clock.now.Add(119 * time.Minute)} {
		e.f.clock.now = at
		e.tick(t)
		e.wantNudges(t, 0)
		if got := e.set.vals["watchdog.idle-held"]; got != want {
			t.Errorf("idle-held at %s = %q, want %q", at.Format("15:04"), got, want)
		}
	}

	e.f.clock.now = mark.Add(time.Minute)
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
	if got := e.set.vals["watchdog.idle-held"]; got != "" {
		t.Errorf("idle-held = %q after the mark passed", got)
	}
}
