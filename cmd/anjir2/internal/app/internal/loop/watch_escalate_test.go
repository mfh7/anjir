package loop

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// escalateAt builds the action the real table gives for a run that stalled
// after a resume: an escalate with reason "no output after resume and model
// switch". The run id is the one the loop observed.
func escalateAt(t *testing.T, now time.Time, task, pane string, runID int64) watchdog.Action {
	t.Helper()
	in := watchdog.Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []watchdog.Run{{
			RunID:      runID,
			Task:       task,
			Pane:       pane,
			Role:       "code-writer",
			Status:     "working",
			LastOutput: now.Add(-11 * time.Minute),
			Counts:     watchdog.Counts{Resumes: 1},
		}},
	}
	actions := watchdog.Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions = %+v, want one escalate", actions)
	}
	if actions[0].RunID != runID {
		t.Fatalf("action RunID = %d, want %d", actions[0].RunID, runID)
	}
	return actions[0]
}

// newEscalateExecutor builds a real executor over a real ledger.
func newEscalateExecutor(l *ledger.Ledger) (*Executor, *fakeNotifier) {
	notifier := &fakeNotifier{}
	return &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: l,
		Manager:  "manager-pane",
	}, notifier
}

// escalateRows counts the escalate rows of a task in a real ledger.
func escalateRows(t *testing.T, l *ledger.Ledger, task string) []ledger.Event {
	t.Helper()
	events, err := l.Events(task)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var out []ledger.Event
	for _, ev := range events {
		if ev.Kind == "escalate" {
			out = append(out, ev)
		}
	}
	return out
}

// TestEscalateNewEpisodeAfterProgress proves a stall that comes back after a
// non-escalate row (a checkpoint that progressed) escalates a second time.
func TestEscalateNewEpisodeAfterProgress(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	now := time.Now()
	action := escalateAt(t, now, task, "w8:p5", 1)

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if got := len(notifier.notifies); got != 1 {
		t.Fatalf("notifies after first escalate = %d, want 1", got)
	}

	// A new episode: the run made progress (the checkpoint row is not an
	// escalate row).
	if err := l.AddEvent(task, "watchdog", "checkpoint w8:p5: progressed [run:1]"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if got := len(notifier.notifies); got != 2 {
		t.Fatalf("notifies after progress and the same stall = %d, want 2", got)
	}
	if got := len(escalateRows(t, l, task)); got != 2 {
		t.Fatalf("escalate rows = %d, want 2", got)
	}
}

// TestEscalateRepeatedWithoutProgressOneNotify proves the same stall with
// nothing in between stays one escalation.
func TestEscalateRepeatedWithoutProgressOneNotify(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	action := escalateAt(t, time.Now(), task, "w8:p5", 1)

	for i := 0; i < 3; i++ {
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute %d: %v", i+1, err)
		}
	}
	if got := len(notifier.notifies); got != 1 {
		t.Fatalf("notifies = %d, want 1 for one unchanged stall", got)
	}
	if got := len(escalateRows(t, l, task)); got != 1 {
		t.Fatalf("escalate rows = %d, want 1", got)
	}
}

// TestEscalateDifferentRunOwnNotify proves a run that reuses the pane and the
// reason of an earlier run escalates on its own.
func TestEscalateDifferentRunOwnNotify(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	now := time.Now()

	if err := exec.Execute(context.Background(), escalateAt(t, now, task, "w8:p5", 1)); err != nil {
		t.Fatalf("run 1 Execute: %v", err)
	}
	if err := exec.Execute(context.Background(), escalateAt(t, now, task, "w8:p5", 2)); err != nil {
		t.Fatalf("run 2 Execute: %v", err)
	}
	if got := len(notifier.notifies); got != 2 {
		t.Fatalf("notifies for two runs on one pane = %d, want 2", got)
	}
	if got := len(escalateRows(t, l, task)); got != 2 {
		t.Fatalf("escalate rows = %d, want 2", got)
	}
	// The rows carry their run, so the next ticket can strip it.
	for _, ev := range escalateRows(t, l, task) {
		if !strings.Contains(ev.Line, watchdog.RunMarkerPrefix) {
			t.Fatalf("escalate row %q has no run marker", ev.Line)
		}
		if got := watchdog.StripMarkers(ev.Line); strings.Contains(got, "[run:") {
			t.Fatalf("StripMarkers(%q) = %q, want the run marker gone", ev.Line, got)
		}
	}
}

// TestEscalateSurvivesRestart proves the dedupe reads the ledger, not memory:
// a fresh executor over the reopened database dedupes the same episode and
// still escalates after a new one.
func TestEscalateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	action := escalateAt(t, time.Now(), task, "w8:p5", 1)
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	reopened, err := ledger.Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer reopened.Close()
	restarted, restartedNotifier := newEscalateExecutor(reopened)

	if err := restarted.Execute(context.Background(), action); err != nil {
		t.Fatalf("restarted Execute: %v", err)
	}
	if got := len(restartedNotifier.notifies); got != 0 {
		t.Fatalf("notifies after restart for the same episode = %d, want 0", got)
	}
	if len(notifier.notifies) != 1 {
		t.Fatalf("first notifier = %d, want 1", len(notifier.notifies))
	}

	if err := reopened.AddEvent(task, "watchdog", "checkpoint w8:p5: progressed [run:1]"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := restarted.Execute(context.Background(), action); err != nil {
		t.Fatalf("restarted Execute after progress: %v", err)
	}
	if got := len(restartedNotifier.notifies); got != 1 {
		t.Fatalf("notifies after a new episode = %d, want 1", got)
	}
}

// TestEscalateWithoutRunMarker proves the manager row and the user-question
// rows (RunID 0) dedupe after the last non-escalate row of the task and carry
// no run marker.
func TestEscalateWithoutRunMarker(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	managerAction := watchdog.Action{Kind: "escalate", Reason: "manager idle with open tasks after 3 nudges"}

	// A run row of a real run must not quiet the markerless escalation.
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	if err := exec.Execute(context.Background(), escalateAt(t, time.Now(), task, "w8:p5", 1)); err != nil {
		t.Fatalf("run Execute: %v", err)
	}
	before := len(notifier.notifies)

	managerAction.Task = task
	for i := 0; i < 2; i++ {
		if err := exec.Execute(context.Background(), managerAction); err != nil {
			t.Fatalf("manager Execute %d: %v", i+1, err)
		}
	}
	if got := len(notifier.notifies) - before; got != 1 {
		t.Fatalf("manager notifies = %d, want 1 for one unchanged episode", got)
	}

	rows := escalateRows(t, l, task)
	last := rows[len(rows)-1]
	if strings.Contains(last.Line, watchdog.RunMarkerPrefix) {
		t.Fatalf("markerless escalate row = %q, want no run marker", last.Line)
	}

	// The manager replied: a manager nudge is not an escalate row, so the next
	// manager escalation is a new episode.
	if err := l.AddEvent(task, "watchdog", watchdog.EventManagerNudge+" manager-pane what next?"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := exec.Execute(context.Background(), managerAction); err != nil {
		t.Fatalf("manager Execute after nudge: %v", err)
	}
	if got := len(notifier.notifies) - before; got != 2 {
		t.Fatalf("manager notifies after a new episode = %d, want 2", got)
	}
}

// TestDuplicateEscalateScopedToRunLine proves the dedupe compares the stored
// line, run marker included, and that only rows of the same run (or rows with
// no marker, which cannot be attributed and fail closed) end an episode:
// the progress of another run leaves this run's episode alone.
func TestDuplicateEscalateScopedToRunLine(t *testing.T) {
	run1 := "T-1 w8:p5: no output [run:1]"
	run2 := "T-1 w8:p5: no output [run:2]"
	escalates := []ledger.Event{
		{ID: 1, Kind: "escalate", Line: run1},
		{ID: 2, Kind: "escalate", Line: run2},
	}
	if !duplicateEscalate(escalates, 2, run2) {
		t.Errorf("an unchanged episode of run 2 must dedupe")
	}
	if !duplicateEscalate(escalates, 1, run1) {
		t.Errorf("an unchanged episode of run 1 must dedupe")
	}

	// Run 1 made progress: run 2 is untouched, run 1 is a new episode.
	progress1 := append(escalates, ledger.Event{ID: 3, Kind: "watchdog", Line: "checkpoint w8:p5: progressed [run:1]"})
	if !duplicateEscalate(progress1, 2, run2) {
		t.Errorf("run 2: the progress of run 1 must not end run 2's episode")
	}
	if duplicateEscalate(progress1, 1, run1) {
		t.Errorf("run 1 after its own progress must escalate again")
	}

	// A row without a run marker cannot be attributed to a run: it ends every
	// episode, so the dedupe fails closed and notifies again.
	markerless := append(escalates, ledger.Event{ID: 3, Kind: "watchdog", Line: "report T-1 filed"})
	if duplicateEscalate(markerless, 2, run2) {
		t.Errorf("a row without a run marker must end the episode")
	}

	// A markerless escalation is its own episode and never matches a run row.
	if duplicateEscalate(escalates, 0, "T-1 w8:p5: no output") {
		t.Errorf("a markerless line must not match a stored row of a run")
	}
	plain := []ledger.Event{{ID: 1, Kind: "escalate", Line: "T-1 manager: needs the user"}}
	if !duplicateEscalate(plain, 0, "T-1 manager: needs the user") {
		t.Errorf("a markerless episode must dedupe")
	}
	if duplicateEscalate(plain, 3, "T-1 manager: needs the user [run:3]") {
		t.Errorf("a row of run 3 must not match a markerless row")
	}
}

// TestEscalateOtherRunProgressKeepsEpisode proves the episode boundary is per
// run: the progress of a run that reuses the pane does not make an unchanged
// run escalate again, while its own progress does.
func TestEscalateOtherRunProgressKeepsEpisode(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec, notifier := newEscalateExecutor(l)
	now := time.Now()
	run1 := escalateAt(t, now, task, "w8:p5", 1)
	run2 := escalateAt(t, now, task, "w8:p5", 2)

	if err := exec.Execute(context.Background(), run1); err != nil {
		t.Fatalf("run 1 Execute: %v", err)
	}
	if err := exec.Execute(context.Background(), run2); err != nil {
		t.Fatalf("run 2 Execute: %v", err)
	}
	if got := len(notifier.notifies); got != 2 {
		t.Fatalf("notifies = %d, want 2 for two runs", got)
	}

	// Run 2 progressed; run 1 did not.
	if err := l.AddEvent(task, "watchdog", "checkpoint w8:p5: progressed [run:2]"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := exec.Execute(context.Background(), run1); err != nil {
		t.Fatalf("run 1 Execute: %v", err)
	}
	if got := len(notifier.notifies); got != 2 {
		t.Fatalf("notifies after the progress of run 2 = %d, want 2: an unchanged run 1 stays silent", got)
	}

	// Now run 1 progresses too: the same stall is a new episode.
	if err := l.AddEvent(task, "watchdog", "checkpoint w8:p5: progressed [run:1]"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := exec.Execute(context.Background(), run1); err != nil {
		t.Fatalf("run 1 Execute after progress: %v", err)
	}
	if got := len(notifier.notifies); got != 3 {
		t.Fatalf("notifies after the progress of run 1 = %d, want 3", got)
	}
}

// TestDecideEscalateKeepsRunID proves the escalate an action falls back to
// keeps the run id: two blocked runs that reuse a pane and a question, with an
// empty decider chain, notify twice.
func TestDecideEscalateKeepsRunID(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	now := time.Now()
	in := watchdog.Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs: []watchdog.Run{
			{RunID: 1, Task: task, Pane: "w8:p5", Role: "code-writer", Status: "blocked", Dialog: &q, LastOutput: now.Add(-time.Minute)},
			{RunID: 2, Task: task, Pane: "w8:p5", Role: "code-writer", Status: "blocked", Dialog: &q, LastOutput: now.Add(-time.Minute)},
		},
	}
	actions := watchdog.Evaluate(in)
	if len(actions) != 2 || actions[0].Kind != "decide" || actions[1].Kind != "decide" {
		t.Fatalf("actions = %+v, want two decide actions", actions)
	}

	notifier := &fakeNotifier{}
	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: l,
		Manager:  "manager-pane",
	}
	for i, action := range actions {
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute %d: %v", i+1, err)
		}
	}
	if got := len(notifier.notifies); got != 2 {
		t.Fatalf("notifies = %d, want 2: each run escalates on its own", got)
	}
	rows := escalateRows(t, l, task)
	if len(rows) != 2 {
		t.Fatalf("escalate rows = %d, want 2", len(rows))
	}
	for i, runID := range []int64{1, 2} {
		if !strings.Contains(rows[i].Line, watchdog.RunMarker(runID)) {
			t.Errorf("row %q has no marker for run %d", rows[i].Line, runID)
		}
	}
}

// TestCheckpointEscalateCarriesRunID proves the checkpoint escalation of a run
// carries that run's id and that its row is marked with it, so the dedupe can
// tell it from the same verdict of a run that reuses the pane.
func TestCheckpointEscalateCarriesRunID(t *testing.T) {
	rec := &loopRecorder{}
	l := checkpointLoop(rec)
	now := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)
	output := now.Add(-time.Hour)
	runs := []watchdog.Run{{RunID: 42, Task: "T-1", Pane: "p1", LastOutput: output}}
	runCheckpoint(t, l, now, runs)

	actions := runCheckpoint(t, l, now.Add(31*time.Minute), runs)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions = %+v, want one escalate", actions)
	}
	if actions[0].RunID != 42 {
		t.Errorf("action RunID = %d, want 42", actions[0].RunID)
	}
	rows := rec.lines()
	if len(rows) != 1 {
		t.Fatalf("rows = %v, want one", rows)
	}
	if !strings.HasSuffix(rows[0], watchdog.RunMarker(42)) {
		t.Errorf("checkpoint row = %q, want the run 42 marker", rows[0])
	}
	if got := watchdog.StripMarkers(rows[0]); strings.Contains(got, "[run:") {
		t.Errorf("StripMarkers(%q) = %q, want the marker stripped", rows[0], got)
	}
}

// TestDecideRowCarriesRunMarker proves a decide row carries the fingerprint
// and the run marker inside the 200-rune limit, and that a run which reuses the
// pane is not blocked by the fingerprint of another run.
func TestDecideRowCarriesRunMarker(t *testing.T) {
	base := &fakeRecorder{}
	sender := &fakeSender{}
	exec := &Executor{Prompter: &fakePrompter{}, Sender: sender, Notify: &fakeNotifier{}, Recorder: base, Chain: dialogChain("Yes"), Manager: "mgr"}
	q := decide.Question{Kind: "action", Text: strings.Repeat("long dialog ", 40), Options: []string{"Yes", "No"}, Reversible: true}

	for _, runID := range []int64{1, 2} {
		action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", RunID: runID, Question: &q}
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("run %d Execute: %v", runID, err)
		}
	}
	if got := len(sender.keys); got != 2 {
		t.Fatalf("keys = %d, want 2: run 2 is not blocked by run 1's fingerprint", got)
	}
	var decideRows []string
	for _, e := range base.events {
		if strings.HasPrefix(e.line, "decide w8:p5:") {
			decideRows = append(decideRows, e.line)
		}
	}
	if len(decideRows) != 2 {
		t.Fatalf("decide rows = %v, want 2", decideRows)
	}
	for i, runID := range []int64{1, 2} {
		row := decideRows[i]
		if !strings.Contains(row, "[fp:") || !strings.Contains(row, watchdog.RunMarker(runID)) {
			t.Errorf("decide row %q must carry the fingerprint and the marker of run %d", row, runID)
		}
		if got := watchdog.StripMarkers(row); strings.Contains(got, "[fp:") || strings.Contains(got, "[run:") {
			t.Errorf("StripMarkers(%q) = %q, want both markers stripped", row, got)
		}
		if n := len([]rune(row)); n > 200 {
			t.Errorf("decide row is %d runes, want at most 200", n)
		}
	}
}
