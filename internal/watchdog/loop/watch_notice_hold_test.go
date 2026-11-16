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
	want := "what next? (T-264 stopped: blocking after the hand writer; no ticket is open; close, continue or relaunch it; if you wait for the user, say so in one line and keep waiting)"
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
