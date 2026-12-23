package board

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefBlockedEvents is a task's events that stopped in its brief round: a
// brief reviewer dispatch and a blocking verdict.
func briefBlockedEvents(task, reason string) []ledger.Event {
	return []ledger.Event{
		{ID: 1, Task: task, Kind: "dispatch", Line: "brief-reviewer pi m1"},
		{ID: 2, Task: task, Kind: "verdict", Line: "brief: blocking: " + reason},
		{ID: 3, Task: task, Kind: "escalate", Line: "brief: blocking: " + reason},
	}
}

// TestSnapshotBriefRounds: a task stopped on a blocked brief carries the goal's
// round text; every other task on the same goal carries "".
func TestSnapshotBriefRounds(t *testing.T) {
	tasks := []ledger.Task{
		{ID: "T-1", Title: "Goal", Tier: "one-shot", Status: "stopped"},
		{ID: "T-2", Title: "Goal", Tier: "one-shot", Status: "stopped"},
		{ID: "T-3", Title: "Goal", Tier: "one-shot", Status: "stopped"},
		{ID: "T-4", Title: "Goal", Tier: "one-shot", Status: "stopped"},
		{ID: "T-5", Title: "Goal", Tier: "one-shot", Status: "stopped"},
		{ID: "T-6", Title: "Goal", Tier: "one-shot", Status: "working"},
	}
	events := map[string][]ledger.Event{
		"T-1": briefBlockedEvents("T-1", "no timeout named"),
		"T-2": briefBlockedEvents("T-2", "no timeout named"),
		// Stopped at the test stage after a passed brief round.
		"T-3": {
			{ID: 1, Task: "T-3", Kind: "dispatch", Line: "brief-reviewer pi m1"},
			{ID: 2, Task: "T-3", Kind: "verdict", Line: "brief: OK"},
			{ID: 3, Task: "T-3", Kind: "dispatch", Line: "worker pi m1"},
			{ID: 4, Task: "T-3", Kind: "report", Line: "done: x"},
			{ID: 5, Task: "T-3", Kind: "test", Line: "fail: go test ./..."},
			{ID: 6, Task: "T-3", Kind: "escalate", Line: "tests fail"},
		},
		// Reused the answered gaps of an earlier brief.
		"T-4": {
			{ID: 1, Task: "T-4", Kind: "verdict", Line: "brief: gaps of T-1 answered"},
			{ID: 2, Task: "T-4", Kind: "escalate", Line: "tests fail"},
		},
		// Stopped during its brief round and routed: in WORKING, not NEEDS YOU,
		// even though its brief round failed.
		"T-5": {
			{ID: 1, Task: "T-5", Kind: "dispatch", Line: "brief-reviewer pi m1"},
			{ID: 2, Task: "T-5", Kind: "route", Line: "D-7: continue after T-9"},
		},
		// Working with a blocked brief round: counted in the goal's text, but
		// its own item carries "".
		"T-6": {
			{ID: 1, Task: "T-6", Kind: "dispatch", Line: "brief-reviewer pi m1"},
			{ID: 2, Task: "T-6", Kind: "verdict", Line: "brief: blocking: no timeout named"},
			{ID: 3, Task: "T-6", Kind: "dispatch", Line: "worker pi m1"},
		},
	}
	s := Build("/r", tasks, nil, events)
	want := "3 blocked brief rounds on this goal: T-1, T-2, T-6; the next one needs a yes"

	found := map[string]Item{}
	for _, g := range s.Groups {
		for _, it := range g.Items {
			found[it.ID] = it
		}
	}
	for _, id := range []string{"T-1", "T-2"} {
		it, ok := found[id]
		if !ok {
			t.Fatalf("%s is not on the board", id)
		}
		if it.BriefRounds != want {
			t.Errorf("%s BriefRounds = %q, want %q", id, it.BriefRounds, want)
		}
	}
	for _, id := range []string{"T-3", "T-4", "T-5", "T-6"} {
		it, ok := found[id]
		if !ok {
			t.Fatalf("%s is not on the board", id)
		}
		if it.BriefRounds != "" {
			t.Errorf("%s BriefRounds = %q, want empty", id, it.BriefRounds)
		}
	}
}
