package watchdog

import (
	"strings"
	"testing"
	"time"
)

// TestFinishedNudgeWhileDecisionOpen: an open decision does not hold the
// nudge after a finished task, stopped with open tasks, or stopped, done or
// closed with none (GitHub issue #18). It fires once, with the text it has with
// no decision; the fixture's stop reasons hold no D-id, so a "D-" in the text
// would be a decision the nudge added. A task already nudged after gets
// nothing, and the open-task "what next?" stays held.
func TestFinishedNudgeWhileDecisionOpen(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		status string
		open   int
	}{
		{"stopped with open tasks", "stopped", 2},
		{"stopped with no open task", "stopped", 0},
		{"done with no open task", "done", 0},
		{"closed with no open task", "closed", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := stopOpenFixture(now)
			in.ManagerIdleSince = now.Add(-70 * time.Second)
			in.OpenTasks = c.open
			in.NewestStatus = c.status
			closed := Evaluate(in)
			in.DecisionOpen = true
			got := Evaluate(in)
			if len(got) != 1 || got[0].Kind != "nudge" || got[0].FinishedID != "T-5" {
				t.Fatalf("actions = %+v, want one nudge for T-5", got)
			}
			if len(closed) != 1 || got[0].Text != closed[0].Text {
				t.Errorf("Text = %q, want the text with no decision %+v", got[0].Text, closed)
			}
			if !strings.Contains(got[0].Text, "T-5") || strings.Contains(got[0].Text, "D-") {
				t.Errorf("Text = %q, want T-5 named and no decision", got[0].Text)
			}

			in.NudgedAfter = "T-5"
			in.ManagerIdleSince = now.Add(-25 * time.Minute)
			if got := Evaluate(in); len(got) != 0 {
				t.Errorf("after the nudge: actions = %+v, want none", got)
			}
		})
	}
}

// TestFinishedNudgeHeldByWaitMark: a wait-until mark, which the observer also
// folds into DecisionOpen, still holds the nudge after a finished task with
// open tasks and with none.
func TestFinishedNudgeHeldByWaitMark(t *testing.T) {
	now := time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)
	for _, open := range []int{2, 0} {
		in := stopOpenFixture(now)
		in.ManagerIdleSince = now.Add(-70 * time.Second)
		in.OpenTasks = open
		in.DecisionOpen = true
		in.WaitMarked = true
		for _, action := range Evaluate(in) {
			if action.FinishedID != "" {
				t.Errorf("open tasks %d: action = %+v, want no finished nudge", open, action)
			}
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
