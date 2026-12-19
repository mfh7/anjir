package loop

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// TestReproIdleNudgeThenCheckpoints is the GitHub #60 base trace, written on
// the APIs ca295a5 already has: a still-running run of the reporter's shape
// (idle pane, no report, long silence) draws the row-c nudge, and then a
// no-progress checkpoint escalate that the checkpoint row itself repeats
// every interval, because that row ends the escalate episode. After the
// patch it stands as the guard that an UNMARKED run (no provider error read)
// keeps the old rows exactly.
func TestReproIdleNudgeThenCheckpoints(t *testing.T) {
	now := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	run := watchdog.Run{RunID: 7, Task: "T-60", Pane: "p9", Status: "idle",
		Launched: true, HasAgent: true, LastOutput: now.Add(-11 * time.Minute)}
	actions := watchdog.Evaluate(watchdog.Input{Now: now, StallAfter: 10 * time.Minute, Runs: []watchdog.Run{run}})
	if len(actions) != 1 || actions[0].Kind != "nudge" || actions[0].Reason != "agent idle without report" {
		t.Fatalf("actions = %+v, want the row-c nudge of the idle pane", actions)
	}
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	if got := runCheckpoint(t, l, now, []watchdog.Run{run}); len(got) != 0 {
		t.Fatalf("first sight = %+v, want none", got)
	}
	for _, at := range []time.Time{now.Add(31 * time.Minute), now.Add(62 * time.Minute)} {
		got := runCheckpoint(t, l, at, []watchdog.Run{run})
		if len(got) != 1 || got[0].Kind != "escalate" || got[0].Reason != "no progress for 30 minutes (checkpoint)" {
			t.Fatalf("checkpoint after %v = %+v, want one no-progress escalate", at.Sub(now), got)
		}
	}
	if rows := rec.lines(); len(rows) != 2 {
		t.Fatalf("checkpoint rows = %v, want the two repeating no-progress rows", rows)
	}
}
