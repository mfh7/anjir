package loop_test

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// These tests cover the last-live instant the observer keeps for row (f) with
// open tasks (D-18). The fixture helpers are in watch_observe_test.go.

// TestObserverLastRunLiveSetOnlyOnLiveTick checks that the instant starts at
// the observer's start, moves to now on a tick with a live run, and stays put on
// a tick without one.
func TestObserverLastRunLiveSetOnlyOnLiveTick(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)

	// No run yet: the instant is the start time.
	res := f.tick(t)
	if !res.LastRunLive.Equal(t0) {
		t.Fatalf("tick without a run: LastRunLive = %v, want start %v", res.LastRunLive, t0)
	}

	// A tick with a live run moves the instant to now.
	t1 := t0.Add(time.Minute)
	f.clock.now = t1
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: t0}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"
	res = f.tick(t)
	if !res.LastRunLive.Equal(t1) {
		t.Fatalf("tick with a live run: LastRunLive = %v, want now %v", res.LastRunLive, t1)
	}

	// A tick without a run keeps the instant of the last live tick.
	t2 := t0.Add(2 * time.Minute)
	f.clock.now = t2
	f.runs.infos = nil
	res = f.tick(t)
	if !res.LastRunLive.Equal(t1) {
		t.Fatalf("tick without a run: LastRunLive = %v, want last live %v", res.LastRunLive, t1)
	}
}

// TestObserverRowFGapBetweenRunsNoNudge runs the observer and row (f) through a
// gap: the manager idles for a long time, a writer runs, then the flow has no
// live run for 34 s. The gap gives no action; a full StallAfter after the last
// live tick nudges once.
func TestObserverRowFGapBetweenRunsNoNudge(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1

	// The manager is idle from t0 (no run yet).
	f.tick(t)

	// At t0+20m a writer is live: the last live tick is t0+20m.
	f.clock.now = t0.Add(20 * time.Minute)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: t0.Add(20 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"
	f.tick(t)

	// The writer ends; 34 s later the reviewer has not started yet.
	f.clock.now = t0.Add(20*time.Minute + 34*time.Second)
	f.runs.infos = nil
	res := f.tick(t)
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("34 s gap between runs = %+v, want no action", actions)
	}

	// A full StallAfter after the last live tick with no live run: nudge once.
	f.clock.now = t0.Add(30 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("StallAfter with no live run = %+v, want one nudge", actions)
	}
}

// TestObserverRestartStartsLastRunLiveAtStart checks that an observer built
// fresh starts the instant at its start time and gives no nudge before a full
// StallAfter from there, even when the manager was idle before the restart.
func TestObserverRestartStartsLastRunLiveAtStart(t *testing.T) {
	t0 := time.Date(2026, 11, 13, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1

	// The manager is idle from t0 under the first observer.
	f.tick(t)

	// The watchdog restarts long after the manager went idle.
	restart := t0.Add(time.Hour)
	f.clock.now = restart
	f.obs = loop.NewObserver(f.runs, f.panes, f.reports, f.tasks, f.events, f.manager, f.clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	res := f.tick(t)
	if !res.LastRunLive.Equal(restart) {
		t.Fatalf("restarted LastRunLive = %v, want start %v", res.LastRunLive, restart)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("restart with idle manager = %+v, want no nudge before StallAfter", actions)
	}

	// A full StallAfter after the start: nudge.
	f.clock.now = restart.Add(10 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("restart plus StallAfter = %+v, want one nudge", actions)
	}
}
