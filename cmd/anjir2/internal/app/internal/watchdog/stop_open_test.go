package watchdog

import (
	"strings"
	"testing"
	"time"
)

// stopOpenFixture is an idle manager with open tasks and a stopped newest task.
func stopOpenFixture(now time.Time) Input {
	return Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        2,
		ManagerIdleSince: now.Add(-61 * time.Second),
		NewestFinished:   "T-5",
		NewestStatus:     "stopped",
		NewestReason:     "quota",
		Stopped: []StoppedTask{
			{ID: "T-5", Reason: "quota"},
			{ID: "T-4", Reason: "review"},
		},
	}
}

// TestStopNudgeWithOpenTasks: a stopped newest task gets row (f)'s stop nudge
// after 60 s even while other tasks are open, once per stop.
func TestStopNudgeWithOpenTasks(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	want := "what next? (T-5 stopped: quota; 2 other ticket(s) open; still stopped: T-4 (review); close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"

	got := Evaluate(stopOpenFixture(now))
	if len(got) != 1 || got[0].Kind != "nudge" {
		t.Fatalf("actions = %+v, want one nudge", got)
	}
	if got[0].Text != want {
		t.Errorf("Text = %q, want %q", got[0].Text, want)
	}
	if strings.Contains(got[0].Text, "no ticket is open") {
		t.Errorf("Text = %q, want no \"no ticket is open\" with open tasks", got[0].Text)
	}
	if got[0].FinishedID != "T-5" {
		t.Errorf("FinishedID = %q, want T-5", got[0].FinishedID)
	}

	early := stopOpenFixture(now)
	early.ManagerIdleSince = now.Add(-59 * time.Second)
	if actions := Evaluate(early); len(actions) != 0 {
		t.Errorf("after 59 s: actions = %+v, want none", actions)
	}

	nudged := stopOpenFixture(now)
	nudged.NudgedAfter = "T-5"
	if actions := Evaluate(nudged); len(actions) != 0 {
		t.Errorf("after the nudge: actions = %+v, want none", actions)
	}
}

// TestDoneWithOpenTasksNoFinishedNudge: a done newest task with open tasks gets
// no finished-task nudge; only the plain manager row may fire.
func TestDoneWithOpenTasksNoFinishedNudge(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	in := stopOpenFixture(now)
	in.ManagerIdleSince = now.Add(-20 * time.Minute)
	in.NewestStatus = "done"
	in.NewestReason = ""

	for _, action := range Evaluate(in) {
		if action.FinishedID != "" {
			t.Errorf("action = %+v, want no finished-task nudge for a done task", action)
		}
		if strings.Contains(action.Text, "finished;") {
			t.Errorf("Text = %q, want no finished-task text", action.Text)
		}
	}
}
