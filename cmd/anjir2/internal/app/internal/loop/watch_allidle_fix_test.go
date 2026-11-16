package loop_test

import (
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// TestAllIdleLiveIdleWorkerStillNudges: an idle worker pane of a live run does
// not block the nudge.
func TestAllIdleLiveIdleWorkerStillNudges(t *testing.T) {
	e := newIdleEnv(t)
	e.f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "w1", Started: e.f.clock.now}}
	e.f.panes.states["w1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	e.f.reports.filed[reportKey("T-1", "")] = true
	e.ticks(t, 2)
	e.wantNudges(t, 1)
}

// TestAllIdleMissingArchitectPaneBlocks: a configured architect pane that does
// not exist is not idle.
func TestAllIdleMissingArchitectPaneBlocks(t *testing.T) {
	e := newIdleEnv(t)
	e.f.panes.states["a1"] = loop.PaneState{}
	e.ticks(t, 4)
	e.wantNudges(t, 0)
}

// TestAllIdleFinishedNudgeOnFirstTickMarksPeriod: the finished-task nudge that
// fires on the first all-idle tick marks the period, so the second tick types
// nothing more.
func TestAllIdleFinishedNudgeOnFirstTickMarksPeriod(t *testing.T) {
	e := newIdleEnv(t)
	e.f.tasks.newest, e.f.tasks.nudged = "T-264", "T-263"
	// The manager has been idle for a while; the architect becomes idle later.
	e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	e.ticks(t, 2)
	e.wantNudges(t, 0)
	e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	e.tick(t)
	e.wantNudges(t, 1)
	e.ticks(t, 3)
	e.wantNudges(t, 1)
}
