package watchdog

import (
	"testing"
	"time"
)

// TestStopNudgeHeldByOpenDecision: an open decision holds the stop nudge with
// open tasks and with none.
func TestStopNudgeHeldByOpenDecision(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)

	withTasks := stopOpenFixture(now)
	withTasks.ManagerIdleSince = now.Add(-70 * time.Second)
	withTasks.DecisionOpen = true
	for _, action := range Evaluate(withTasks) {
		if action.FinishedID != "" {
			t.Errorf("with open tasks: action = %+v, want no finished nudge", action)
		}
	}

	noTasks := stopOpenFixture(now)
	noTasks.ManagerIdleSince = now.Add(-70 * time.Second)
	noTasks.OpenTasks = 0
	noTasks.Runs = nil
	noTasks.DecisionOpen = true
	for _, action := range Evaluate(noTasks) {
		if action.FinishedID != "" {
			t.Errorf("with no open task: action = %+v, want no finished nudge", action)
		}
	}
}

// TestStopNudgeAfterDecisionCloses: once the decision is answered the stop
// nudge fires on the next tick, as today.
func TestStopNudgeAfterDecisionCloses(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	in := stopOpenFixture(now)
	in.ManagerIdleSince = now.Add(-70 * time.Second)
	in.DecisionOpen = false

	got := Evaluate(in)
	if len(got) != 1 || got[0].Kind != "nudge" {
		t.Fatalf("actions = %+v, want one nudge", got)
	}
	if got[0].FinishedID != "T-5" {
		t.Errorf("FinishedID = %q, want T-5", got[0].FinishedID)
	}
}

// TestLandedNudgeHeldByOpenDecision: an open decision also holds the nudge
// after a landed task with no open task.
func TestLandedNudgeHeldByOpenDecision(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	in := stopOpenFixture(now)
	in.ManagerIdleSince = now.Add(-70 * time.Second)
	in.OpenTasks = 0
	in.Runs = nil
	in.NewestStatus = "done"
	in.NewestReason = ""
	in.DecisionOpen = true

	for _, action := range Evaluate(in) {
		if action.FinishedID != "" {
			t.Errorf("action = %+v, want no finished nudge", action)
		}
	}
}

// TestOpenTaskWhatNextHeldByOpenDecision: an open decision holds the "what
// next?" nudge and its escalate; answering it brings both back.
func TestOpenTaskWhatNextHeldByOpenDecision(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	fixture := func(nudges int, open bool) Input {
		return Input{
			Now:              now,
			StallAfter:       10 * time.Minute,
			ManagerIdle:      true,
			OpenTasks:        1,
			ManagerNudges:    nudges,
			ManagerIdleSince: now.Add(-25 * time.Minute),
			DecisionOpen:     open,
		}
	}

	for _, nudges := range []int{0, 1} {
		if got := Evaluate(fixture(nudges, true)); len(got) != 0 {
			t.Errorf("nudges %d, decision open: actions = %+v, want none", nudges, got)
		}
	}

	got := Evaluate(fixture(0, false))
	if len(got) != 1 || got[0].Kind != "nudge" || got[0].Text != "what next?" {
		t.Errorf("nudges 0, decision closed: actions = %+v, want the what next? nudge", got)
	}

	got = Evaluate(fixture(1, false))
	if len(got) != 1 || got[0].Kind != "escalate" || got[0].Text != "what next?" {
		t.Errorf("nudges 1, decision closed: actions = %+v, want the what next? escalate", got)
	}
}
