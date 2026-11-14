package watchdog

import (
	"testing"
	"time"
)

// Row (f) with open tasks measures idleness from the later of ManagerIdleSince
// and LastRunLive (D-18). The gap between two runs of one flow is not idle time.

func TestEvaluate_RowF_GapBetweenRunsNoAction(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        1,
		ManagerNudges:    0,
		ManagerIdleSince: now.Add(-30 * time.Minute), // idle a long time before the run
		LastRunLive:      now.Add(-34 * time.Second), // the writer ended 34 s ago
	}

	if actions := Evaluate(in); len(actions) != 0 {
		t.Fatalf("34 s gap after a long idle wait: got %v, want no action", actions)
	}
}

func TestEvaluate_RowF_StuckFlowNudgesAfterStallAfter(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	base := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        1,
		ManagerIdleSince: now.Add(-30 * time.Minute),
	}

	// Just under StallAfter since the last live tick: no nudge yet.
	in := base
	in.LastRunLive = now.Add(-10*time.Minute + time.Second)
	if actions := Evaluate(in); len(actions) != 0 {
		t.Fatalf("just under StallAfter since last live tick: got %v, want none", actions)
	}

	// StallAfter with no live run since the last live tick: nudge.
	in.LastRunLive = now.Add(-10 * time.Minute)
	actions := Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "nudge" || actions[0].Text != "what next?" {
		t.Fatalf("StallAfter since last live tick: got %v, want one nudge", actions)
	}
}

func TestEvaluate_RowF_EscalateBoundFromLastRunLive(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	base := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        1,
		ManagerNudges:    1, // the episode already spent its nudge
		ManagerIdleSince: now.Add(-60 * time.Minute),
	}

	// 2x StallAfter from the last live tick is not yet reached: no escalate,
	// even though 2x StallAfter has passed since ManagerIdleSince.
	in := base
	in.LastRunLive = now.Add(-15 * time.Minute)
	if actions := Evaluate(in); len(actions) != 0 {
		t.Fatalf("under 2x StallAfter since last live tick: got %v, want none", actions)
	}

	// 2x StallAfter since the last live tick: escalate.
	in.LastRunLive = now.Add(-20 * time.Minute)
	actions := Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("2x StallAfter since last live tick: got %v, want one escalate", actions)
	}
}

func TestEvaluate_RowF_ZeroLastRunLiveIsUnknown(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        1,
		ManagerIdleSince: now.Add(-20 * time.Minute),
		// LastRunLive zero: ManagerIdleSince alone counts, as before.
	}

	actions := Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("zero LastRunLive: got %v, want one nudge from ManagerIdleSince", actions)
	}
}

func TestEvaluate_RowF_LaterOfTwoInstantsCounts(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	in := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        1,
		ManagerIdleSince: now.Add(-5 * time.Minute),  // idle only 5 min
		LastRunLive:      now.Add(-30 * time.Minute), // older than the idle start
	}

	// The later instant is ManagerIdleSince: 5 min idle, no nudge.
	if actions := Evaluate(in); len(actions) != 0 {
		t.Fatalf("LastRunLive older than ManagerIdleSince: got %v, want none", actions)
	}
}
