package loop

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// stallTicksEvaluated returns the escalate action a stalled run produces, one
// action per tick, for the given number of ticks. It uses the real Evaluate on
// the same run, so every tick sees the same stall and asks for the same row.
func stallTicksEvaluated(t *testing.T, runID int64, task string, ticks int) []watchdog.Action {
	t.Helper()
	now := time.Now()
	in := watchdog.Input{Now: now, Runs: []watchdog.Run{{
		RunID: runID,
		Task:  task,
		Pane:  "p1",
		Role:  "code-writer",
		// Idle and done without a report: row c escalates after the nudge, once
		// the run has been silent for StallAfter since that nudge. The silence
		// and the nudge are not what this test is about, so they are fixed here.
		Status:     "idle",
		LastOutput: now.Add(-time.Hour),
		LastNudge:  now.Add(-time.Hour),
		Counts:     watchdog.Counts{Nudges: 1},
	}}}
	var actions []watchdog.Action
	for range ticks {
		got := watchdog.Evaluate(in)
		if len(got) != 1 || got[0].Kind != "escalate" {
			t.Fatalf("tick actions = %+v, want one escalate", got)
		}
		actions = append(actions, got[0])
	}
	return actions
}

// openTick is the fix of the second dry-run bug: dry-run mode dedupes exactly
// like mode on, so the same stall over five ticks writes ONE escalate row and
// reaches the user once (never in dry-run mode, which touches no pane).
// Before the fix every tick wrote another row, because the dedupe skipped rows
// that carry the [dry-run] marker.
func TestEscalateOncePerEpisodeInEachMode(t *testing.T) {
	for _, tt := range []struct {
		name     string
		dryRun   bool
		notifies int
	}{
		{name: "dry-run writes one row and notifies nobody", dryRun: true, notifies: 0},
		{name: "on writes one row and notifies once", dryRun: false, notifies: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer l.Close()
			task, err := l.NewTask("stall", "one-shot", "")
			if err != nil {
				t.Fatalf("NewTask: %v", err)
			}
			runID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
			if err != nil {
				t.Fatalf("StartRun: %v", err)
			}
			notifier := &fakeNotifier{}
			exec := &Executor{
				Prompter: &fakePrompter{},
				Sender:   &fakeSender{},
				Notify:   notifier,
				Recorder: l,
				Manager:  "manager-pane",
				DryRun:   tt.dryRun,
			}
			for _, action := range stallTicksEvaluated(t, runID, task, 5) {
				if err := exec.Execute(context.Background(), action); err != nil {
					t.Fatalf("Execute: %v", err)
				}
			}
			rows := escalateRows(t, l, task)
			if len(rows) != 1 {
				t.Fatalf("escalate rows = %d, want 1: %+v", len(rows), rows)
			}
			gotDry := strings.HasSuffix(rows[0].Line, watchdog.DryRunMarker)
			if gotDry != tt.dryRun {
				t.Errorf("row carries the dry-run marker = %v, want %v: %q", gotDry, tt.dryRun, rows[0].Line)
			}
			if len(notifier.notifies) != tt.notifies {
				t.Errorf("notifies = %d, want %d: %+v", len(notifier.notifies), tt.notifies, notifier.notifies)
			}
		})
	}
}

// TestModeSwitchEscalatesAgain runs the same stall through both mode
// transitions: dry-run then live, and live then dry-run. Each mode gets its own
// row for the episode, so a switch NEVER suppresses the escalation of the mode
// that takes over (the bug this pins); within one mode the five ticks still
// dedupe to one row.
func TestModeSwitchEscalatesAgain(t *testing.T) {
	for _, tt := range []struct {
		name string
		// first and second are the two modes, in the order the switch happens.
		first, second   bool
		firstNotifies   int
		secondNotifies  int
		secondRowIsDry  bool
		wantOrderIsLive []bool
	}{
		{
			name: "dry-run then on", first: true, second: false,
			firstNotifies: 0, secondNotifies: 1, secondRowIsDry: false,
			wantOrderIsLive: []bool{false, true},
		},
		{
			name: "on then dry-run", first: false, second: true,
			firstNotifies: 1, secondNotifies: 0, secondRowIsDry: true,
			wantOrderIsLive: []bool{true, false},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			defer l.Close()
			task, err := l.NewTask("stall", "one-shot", "")
			if err != nil {
				t.Fatalf("NewTask: %v", err)
			}
			runID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
			if err != nil {
				t.Fatalf("StartRun: %v", err)
			}
			action := stallTicksEvaluated(t, runID, task, 1)[0]

			execute := func(dryRun bool) *fakeNotifier {
				t.Helper()
				notifier := &fakeNotifier{}
				exec := &Executor{
					Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: notifier,
					Recorder: l, Manager: "m", DryRun: dryRun,
				}
				for range 5 {
					if err := exec.Execute(context.Background(), action); err != nil {
						t.Fatalf("Execute: %v", err)
					}
				}
				return notifier
			}

			if n := len(execute(tt.first).notifies); n != tt.firstNotifies {
				t.Fatalf("%s: first mode notifies = %d, want %d", tt.name, n, tt.firstNotifies)
			}
			if n := len(execute(tt.second).notifies); n != tt.secondNotifies {
				t.Fatalf("%s: second mode notifies = %d, want %d (the switch must escalate again)", tt.name, n, tt.secondNotifies)
			}
			rows := escalateRows(t, l, task)
			if len(rows) != 2 {
				t.Fatalf("%s: escalate rows = %d, want one per mode: %+v", tt.name, len(rows), rows)
			}
			for i, wantLive := range tt.wantOrderIsLive {
				isDry := strings.HasSuffix(rows[i].Line, watchdog.DryRunMarker)
				if isDry == wantLive {
					t.Fatalf("%s: row %d = %q, want dry-run = %v", tt.name, i, rows[i].Line, !wantLive)
				}
			}
		})
	}
}

// TestLongReasonKeepsRunIdentity is the second blocking finding: the same long
// reason for two runs that reuse a pane is two escalations, because the run
// marker survives the comparison. The rows come from the real executor and the
// real ledger, so the stored line is the one the dedupe reads back.
func TestLongReasonKeepsRunIdentity(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("stall", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	reason := strings.Repeat("y", 280)
	notifier := &fakeNotifier{}
	exec := &Executor{
		Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: notifier,
		Recorder: l, Manager: "m",
	}
	for _, runID := range []int64{116, 117} {
		action := watchdog.Action{Kind: "escalate", Task: task, Pane: "w8:p5", RunID: runID, Reason: reason}
		for range 3 { // the same stall over several ticks
			if err := exec.Execute(context.Background(), action); err != nil {
				t.Fatalf("Execute: %v", err)
			}
		}
	}
	if len(notifier.notifies) != 2 {
		t.Fatalf("notifies = %d, want 2 (one per run): %+v", len(notifier.notifies), notifier.notifies)
	}
	rows := escalateRows(t, l, task)
	if len(rows) != 2 {
		t.Fatalf("escalate rows = %d, want one per run: %+v", len(rows), rows)
	}
	for i, runID := range []int64{116, 117} {
		if !strings.HasSuffix(rows[i].Line, watchdog.RunMarker(runID)) {
			t.Fatalf("stored row %d = %q, want it to keep its run marker %q", i, rows[i].Line, watchdog.RunMarker(runID))
		}
	}
}

// TestEscalationKeyKeepsRunAndMode pins the parts of the dedupe key: a long
// reason is cut, but the run marker and the mode are read whole, so two runs
// and two modes never share a key.
func TestEscalationKeyKeepsRunAndMode(t *testing.T) {
	long := strings.Repeat("z", 400)
	dry := escalationKeyOf("T-1 p1: " + long + " [run:117]" + watchdog.DryRunMarker)
	live := escalationKeyOf("T-1 p1: " + long + " [run:117]")
	if dry.run != watchdog.RunMarker(117) || !dry.dryRun {
		t.Fatalf("dry key = %+v, want run 117 and the dry-run mode", dry)
	}
	if live.run != watchdog.RunMarker(117) || live.dryRun {
		t.Fatalf("live key = %+v, want run 117 and the live mode", live)
	}
	if dry == live {
		t.Fatal("a dry-run key must differ from a live one")
	}
	if other := escalationKeyOf("T-1 p1: " + long + " [run:116]"); other == live {
		t.Fatal("run 117 and run 116 must not share a key")
	}
	if dry.reason != truncateRunes("T-1 p1: "+long, escalationReasonRunes) {
		t.Fatalf("reason = %q, want it cut to %d runes", dry.reason, escalationReasonRunes)
	}
}

// brokenEventsRecorder answers LastEvent but fails Events, which is the reader
// error the dedupe falls back from.
type brokenEventsRecorder struct {
	last       string
	ok         bool
	adds       []string
	eventsFail bool
}

func (r *brokenEventsRecorder) AddEvent(_, _, line string) error {
	r.adds = append(r.adds, line)
	r.last, r.ok = line, true
	return nil
}

func (r *brokenEventsRecorder) LastEvent(_, _ string) (string, bool, error) {
	return r.last, r.ok, nil
}

func (r *brokenEventsRecorder) Events(string) ([]ledger.Event, error) {
	return nil, errors.New("events unreadable")
}

func (r *brokenEventsRecorder) EventLines(string, string) ([]string, error) {
	return nil, errors.New("event lines unreadable")
}

// TestEscalateFallbackKeepsModeAndRun proves the fail-closed fallback (the read
// of the task's history failed, so the dedupe compares the last escalate row)
// keeps the mode and the run too: the same stall in the other mode, and the same
// reason in another run, both escalate again.
func TestEscalateFallbackKeepsModeAndRun(t *testing.T) {
	rec := &brokenEventsRecorder{}
	exec := func(dryRun bool) *fakeNotifier {
		t.Helper()
		notifier := &fakeNotifier{}
		e := &Executor{
			Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: notifier,
			Recorder: rec, Manager: "m", DryRun: dryRun,
		}
		if err := e.Execute(context.Background(), watchdog.Action{
			Kind: "escalate", Task: "T-1", Pane: "p1", RunID: 7, Reason: "no output",
		}); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		return notifier
	}

	cleanup := func() { rec.last, rec.ok = "", false }
	cleanup()
	exec(true) // dry-run row, nothing delivered
	if n := len(exec(true).notifies); n != 0 {
		t.Fatalf("second dry-run tick notifies = %d, want 0", n)
	}
	if n := len(exec(false).notifies); n != 1 {
		t.Fatalf("the mode switch notifies = %d, want 1", n)
	}
	cleanup()
	exec(false)
	if n := len(exec(true).notifies); n != 0 {
		t.Fatalf("dry-run after a live row delivered = %d, want 0", n)
	}
	// Another run of the same task and reason is another escalation.
	cleanup()
	exec(false)
	otherRun := &fakeNotifier{}
	e := &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: otherRun, Recorder: rec, Manager: "m"}
	if err := e.Execute(context.Background(), watchdog.Action{
		Kind: "escalate", Task: "T-1", Pane: "p1", RunID: 8, Reason: "no output",
	}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(otherRun.notifies) != 1 {
		t.Fatalf("another run notifies = %d, want 1", len(otherRun.notifies))
	}
}

// TestCountersRebuiltFromDryRunRows proves the counts the observer rebuilds
// from the rows COUNT dry-run rows: a dry run consumes the caps, by decision.
func TestCountersRebuiltFromDryRunRows(t *testing.T) {
	got := countEvents([]string{
		"nudge p1 you went idle without filing a report [run:4]" + watchdog.DryRunMarker,
		"resume p1 continue [run:4]",
	})
	if got["p1"] != (watchdog.Counts{Nudges: 1, Resumes: 1}) {
		t.Fatalf("counts = %+v, want the dry-run nudge counted", got["p1"])
	}
	if n := countManagerNudges([]string{"manager-nudge m1 what next?" + watchdog.DryRunMarker}); n != 1 {
		t.Fatalf("manager nudges = %d, want 1", n)
	}
}
