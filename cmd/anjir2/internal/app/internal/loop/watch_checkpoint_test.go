package loop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// checkpointLoop builds a loop whose only job is the checkpoint rule, with a
// recorder that keeps the rows in memory.
func checkpointLoop(rec *loopRecorder) *Loop {
	l := &Loop{Recorder: rec, Checkpoint: 30 * time.Minute}
	l.init()
	return l
}

// runCheckpoint runs the checkpoint rule and commits its verdicts, the way a
// successful tick does.
func runCheckpoint(t *testing.T, l *Loop, now time.Time, runs []watchdog.Run) []watchdog.Action {
	t.Helper()
	actions, updates, err := l.checkpoint(now, runs)
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if err := l.commitCheckpoint(updates); err != nil {
		t.Fatalf("commitCheckpoint: %v", err)
	}
	return actions
}

// TestCheckpointProgressed checks that a run whose LastOutput moved since the
// last checkpoint gets one "progressed" row and no escalate.
func TestCheckpointProgressed(t *testing.T) {
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	runs := []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", LastOutput: now.Add(-time.Hour)}}

	if actions := runCheckpoint(t, l, now, runs); len(actions) != 0 {
		t.Fatalf("first checkpoint = %+v, want no action", actions)
	}
	// No verdict at first sight.
	if rows := rec.lines(); len(rows) != 0 {
		t.Fatalf("rows after first sight = %v, want none", rows)
	}

	later := now.Add(31 * time.Minute)
	runs[0].LastOutput = now.Add(-time.Minute)
	if actions := runCheckpoint(t, l, later, runs); len(actions) != 0 {
		t.Fatalf("actions = %+v, want none", actions)
	}
	rows := rec.lines()
	if len(rows) != 1 || rows[0] != "checkpoint p1: progressed [run:1]" {
		t.Fatalf("rows = %v, want one progressed row carrying the run marker", rows)
	}
}

// TestCheckpointNoProgress checks that a run with no new output gets a
// "no progress" row and exactly one escalate action for the 30 minute rule.
func TestCheckpointNoProgress(t *testing.T) {
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	output := now.Add(-time.Hour)
	runs := []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", LastOutput: output}}

	runCheckpoint(t, l, now, runs)
	later := now.Add(31 * time.Minute)
	actions := runCheckpoint(t, l, later, runs)
	if len(actions) != 1 {
		t.Fatalf("actions = %+v, want one", actions)
	}
	a := actions[0]
	if a.Kind != "escalate" || a.Task != "T-1" || a.Pane != "p1" || a.Reason != "no progress for 30 minutes (checkpoint)" {
		t.Errorf("action = %+v, want the checkpoint escalate", a)
	}
	rows := rec.lines()
	if len(rows) != 1 || !strings.HasPrefix(rows[0], "checkpoint p1: no progress for ") || !strings.HasSuffix(rows[0], "[run:1]") {
		t.Fatalf("rows = %v, want one no-progress row carrying the run marker", rows)
	}
	// The next checkpoint after a verdict starts a fresh interval.
	if actions := runCheckpoint(t, l, later.Add(time.Minute), runs); len(actions) != 0 {
		t.Fatalf("checkpoint inside the new interval = %+v, want none", actions)
	}
}

// TestCheckpointSkipsUnknownAndReviewWaits checks that a run with an unknown
// history or source, one waiting for its review, and one with unknown output
// gets no verdict. The history and source cases carry a known output and an
// overdue timer, so only their own guard can skip them.
func TestCheckpointSkipsUnknownAndReviewWaits(t *testing.T) {
	cases := []struct {
		name string
		run  watchdog.Run
	}{
		{"history unavailable", watchdog.Run{RunID: 1, Task: "T-1", Pane: "p1", HistoryUnavailable: true}},
		{"source error", watchdog.Run{RunID: 1, Task: "T-1", Pane: "p1", SourceError: true}},
		{"waiting for review", watchdog.Run{RunID: 1, Task: "T-1", Pane: "p1", ReportFiled: true, ReviewerActive: true}},
		{"unknown output", watchdog.Run{RunID: 1, Task: "T-1", Pane: "p1"}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			rec := &loopRecorder{}
			l := checkpointLoop(rec)
			now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
			run := tt.run
			// Every case except the unknown-output one has a known output, so
			// the zero-output guard cannot be what skips it.
			if run.HistoryUnavailable || run.SourceError || run.ReportFiled {
				run.LastOutput = now.Add(-time.Hour)
			}
			// Seed the state so the run looks overdue, then check no verdict.
			l.checkpoints[run.RunID] = &checkpointState{at: now.Add(-time.Hour), output: now.Add(-2 * time.Hour)}
			actions, updates, err := l.checkpoint(now.Add(time.Hour), []watchdog.Run{run})
			if err != nil {
				t.Fatalf("checkpoint: %v", err)
			}
			if len(actions) != 0 {
				t.Errorf("actions = %+v, want none", actions)
			}
			if len(updates) != 0 {
				t.Errorf("updates = %+v, want none", updates)
			}
			if rows := rec.lines(); len(rows) != 0 {
				t.Errorf("rows = %v, want none", rows)
			}
		})
	}
}

// TestCheckpointForgetsFinishedRuns checks that a run no longer running loses
// its timer, so the map cannot grow forever and a reused id starts fresh.
func TestCheckpointForgetsFinishedRuns(t *testing.T) {
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	l.checkpoints[1] = &checkpointState{at: now, output: now}
	if _, _, err := l.checkpoint(now, nil); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if _, ok := l.checkpoints[1]; ok {
		t.Error("finished run kept its checkpoint state")
	}
}

// TestCheckpointNotCommittedOnExecutorFailure proves a failed tick does not
// advance the checkpoint timer: the escalation is retried on the next tick
// instead of being lost for another interval.
func TestCheckpointNotCommittedOnExecutorFailure(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	clock := &loopClock{now: now}
	rec := &loopRecorder{}
	exec := &loopExecutor{}
	hb := &loopHeartbeat{}
	in := watchdog.Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs:       []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working", LastOutput: now.Add(-time.Hour)}},
	}
	l := &Loop{
		Observer:   newLoopObserver(in),
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Executor:   exec,
		Clock:      clock,
		Checkpoint: 30 * time.Minute,
		Heartbeat:  hb,
		Recorder:   rec,
	}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("first Tick: %v", err)
	}

	// Minute 30: the checkpoint is due, but the executor fails.
	clock.set(now.Add(31 * time.Minute))
	exec.err = errors.New("prompt failed")
	if err := l.Tick(context.Background()); err == nil {
		t.Fatal("Tick = nil, want the executor error")
	}
	if got := hb.count(); got != 1 {
		t.Errorf("heartbeat sets = %d, want 1 (the failed tick must not set it)", got)
	}
	if rec.hasLine("checkpoint p1: no progress") {
		t.Errorf("rows = %v, want no checkpoint row before the executor succeeded", rec.lines())
	}

	// Minute 31: the retry must still carry the checkpoint escalation.
	exec.err = nil
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("retry Tick: %v", err)
	}
	got := exec.all()
	if len(got) != 2 {
		t.Fatalf("actions = %+v, want the failed attempt and the retry", got)
	}
	if got[1].Kind != "escalate" || got[1].Reason != "no progress for 30 minutes (checkpoint)" {
		t.Errorf("retry action = %+v, want the checkpoint escalate", got[1])
	}
	rows := 0
	for _, line := range rec.lines() {
		if strings.HasPrefix(line, "checkpoint p1: no progress for ") {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("checkpoint rows = %d, want exactly 1: %v", rows, rec.lines())
	}
}

// TestCheckpointSkipsProviderError: a run whose pane waits on a non-transient
// provider error gets no checkpoint verdict (GitHub #60): no row and no
// escalate, so the 30 minute interval cannot repeat the no-progress
// escalation of a pane the watchdog must leave alone. The case carries a
// known output and an overdue timer, so only the provider-error guard skips
// it.
func TestCheckpointSkipsProviderError(t *testing.T) {
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	run := watchdog.Run{RunID: 1, Task: "T-1", Pane: "p1",
		LastOutput: now.Add(-2 * time.Hour), ProviderError: "usage_limit_reached"}
	l.checkpoints[run.RunID] = &checkpointState{at: now.Add(-time.Hour), output: now.Add(-2 * time.Hour)}
	actions, updates, err := l.checkpoint(now, []watchdog.Run{run})
	if err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	if len(actions) != 0 {
		t.Errorf("actions = %+v, want none", actions)
	}
	if len(updates) != 0 {
		t.Errorf("updates = %+v, want none", updates)
	}
	if rows := rec.lines(); len(rows) != 0 {
		t.Errorf("rows = %v, want none", rows)
	}
}
