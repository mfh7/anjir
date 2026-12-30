package watchdog

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestUnreasonedRow(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	now := time.Date(2026, 11, 14, 23, 0, 0, 0, time.UTC)
	live := []Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working", LastOutput: now, Launched: true, HasAgent: true, StartedAt: now.Add(-time.Hour)}}
	in := Input{Now: now, ManagerIdle: true, OpenTasks: 1, Runs: live, UnreasonedIdle: now}
	var nudges int
	for _, a := range Evaluate(in) {
		if a.Kind == "nudge" && a.Text == UnreasonedNudgeText && a.Pane == "" {
			nudges++
		}
	}
	if nudges != 1 {
		t.Fatalf("got %d no-reason nudges with a live run, want 1", nudges)
	}
	in.UnreasonedIdle = time.Time{}
	for _, a := range Evaluate(in) {
		if a.Text == UnreasonedNudgeText {
			t.Error("nudge without a due period")
		}
	}
	in.OpenTasks, in.UnreasonedIdle = 0, now
	for _, a := range Evaluate(in) {
		if a.Text == UnreasonedNudgeText {
			t.Error("nudge with no open task")
		}
	}
}
