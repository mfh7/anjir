package loop_test

import (
	"strings"
	"testing"
)

// TestFinishedNudgeNotHeldByFocus: a focused manager pane holds the all-idle
// row but not the per-task nudge after a new stop (D-348).
func TestFinishedNudgeNotHeldByFocus(t *testing.T) {
	e, _ := newHeldEnv(t, true)
	e.f.tasks.newest, e.f.tasks.status, e.f.tasks.reason = "T-264", "stopped", "blocking after the hand writer"
	e.f.tasks.stopped = nil
	e.ticks(t, 6)
	e.wantNudges(t, 1)
	want := "what next? (T-264 stopped: blocking after the hand writer; no ticket is open; close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	if e.prompter.typed[0] != "m1: "+want {
		t.Errorf("typed %q, want %q", e.prompter.typed[0], want)
	}
	if strings.Contains(e.prompter.typed[0], "nobody is working") {
		t.Errorf("the held all-idle row typed: %q", e.prompter.typed[0])
	}
	if got := e.set.vals["watchdog.idle-held"]; !strings.HasPrefix(got, "manager pane focused (until ") {
		t.Errorf("idle-held = %q, want the focus hold still recorded", got)
	}
}

// TestFinishedNudgeWaitsSixtySeconds: a new stop is not nudged at 30 s of
// manager idleness and is nudged at the first tick at or after 60 s.
func TestFinishedNudgeWaitsSixtySeconds(t *testing.T) {
	e, _ := newHeldEnv(t, true) // focus holds only the all-idle row
	e.f.tasks.newest, e.f.tasks.status, e.f.tasks.reason = "T-264", "stopped", "stalled twice"
	e.tick(t) // idle episode starts
	e.tick(t) // 30 s
	e.wantNudges(t, 0)
	e.tick(t) // 60 s
	e.wantNudges(t, 1)
	if !strings.Contains(e.prompter.typed[0], "T-264 stopped") {
		t.Errorf("typed %q, want the row (f) text", e.prompter.typed[0])
	}
}
