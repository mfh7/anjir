package loop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// oddMarkRows returns the odd-output rows of a loop recorder, oldest first.
func oddMarkRows(rec *loopRecorder) []loopRow {
	var out []loopRow
	for _, row := range rec.rows {
		if row.kind == "watchdog" && strings.HasPrefix(row.line, watchdog.EventOdd) {
			out = append(out, row)
		}
	}
	return out
}

// oddMarkLoop builds the smallest loop that writes a mark: a scripted observer,
// the given executor and recorder, and a heartbeat to prove the tick finished.
func oddMarkLoop(odd []OddSighting, exec LoopExecutor, rec *loopRecorder, hb *loopHeartbeat, now time.Time) *Loop {
	return &Loop{
		Observer: observerFunc(func(context.Context) (TickResult, error) {
			return TickResult{Odd: odd}, nil
		}),
		Executor:  exec,
		Clock:     &loopClock{now: now},
		Heartbeat: hb,
		Recorder:  rec,
	}
}

// TestApplyOddWritesOneMarkPerSighting proves one row per sighting, in the order
// the observer reported them, and no other effect at all.
func TestApplyOddWritesOneMarkPerSighting(t *testing.T) {
	prompter, sender, notifier, rec := &fakePrompter{}, &fakeSender{}, &fakeNotifier{}, &fakeRecorder{}
	exec := &Executor{Prompter: prompter, Sender: sender, Notify: notifier, Recorder: rec}

	err := exec.ApplyOdd(context.Background(), []OddSighting{
		{RunID: 7, Task: "T-1", Pane: "p1", Kind: "O1"},
		{RunID: 8, Task: "T-2", Pane: "p2", Kind: "O2"},
		{RunID: 9, Task: "T-3", Pane: "p3", Kind: "O3"},
	})
	if err != nil {
		t.Fatalf("ApplyOdd: %v", err)
	}
	want := []eventCall{
		{"T-1", "watchdog", "odd-output p1 O1: degenerate output [run:7]"},
		{"T-2", "watchdog", "odd-output p2 O2: cycling screen [run:8]"},
		{"T-3", "watchdog", "odd-output p3 O3: frozen behind a timer [run:9]"},
	}
	if len(rec.events) != len(want) {
		t.Fatalf("events = %+v, want %+v", rec.events, want)
	}
	for i := range want {
		if rec.events[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, rec.events[i], want[i])
		}
	}
	if len(prompter.prompts)+len(sender.keys)+len(notifier.notifies) != 0 {
		t.Errorf("mark had an effect: prompts %+v keys %+v notifies %+v", prompter.prompts, sender.keys, notifier.notifies)
	}
}

// TestApplyOddDryRunMarks proves the dry-run marker is added and the mark still
// has no effect.
func TestApplyOddDryRunMarks(t *testing.T) {
	prompter, sender, notifier, rec := &fakePrompter{}, &fakeSender{}, &fakeNotifier{}, &fakeRecorder{}
	exec := &Executor{Prompter: prompter, Sender: sender, Notify: notifier, Recorder: rec, DryRun: true}

	if err := exec.ApplyOdd(context.Background(), []OddSighting{{RunID: 7, Task: "T-1", Pane: "p1", Kind: "O1"}}); err != nil {
		t.Fatalf("ApplyOdd: %v", err)
	}
	want := eventCall{"T-1", "watchdog", "odd-output p1 O1: degenerate output [run:7] [dry-run]"}
	if len(rec.events) != 1 || rec.events[0] != want {
		t.Fatalf("events = %+v, want %+v", rec.events, want)
	}
	if len(prompter.prompts)+len(sender.keys)+len(notifier.notifies) != 0 {
		t.Errorf("dry-run mark had an effect: prompts %+v keys %+v notifies %+v", prompter.prompts, sender.keys, notifier.notifies)
	}
}

// TestApplyOddSkipsAndJoinsErrors proves a sighting without a task, a pane or a
// known kind writes nothing, nil writes nothing, and a failed write joins into
// one error without stopping the later sightings.
func TestApplyOddSkipsAndJoinsErrors(t *testing.T) {
	rec := &fakeRecorder{}
	exec := &Executor{Recorder: rec}
	odd := []OddSighting{
		{Task: "", Pane: "p1", Kind: "O1"},
		{RunID: 2, Task: "T-2", Pane: "", Kind: "O1"},
		{RunID: 3, Task: "T-3", Pane: "p3", Kind: "O9"},
	}
	if err := exec.ApplyOdd(context.Background(), odd); err != nil {
		t.Fatalf("ApplyOdd with no writable sighting: %v", err)
	}
	if err := exec.ApplyOdd(context.Background(), nil); err != nil {
		t.Fatalf("ApplyOdd(nil): %v", err)
	}
	if len(rec.events) != 0 {
		t.Fatalf("events = %+v, want none", rec.events)
	}

	failing := &Executor{Recorder: &fakeRecorder{fail: true}}
	err := failing.ApplyOdd(context.Background(), []OddSighting{
		{RunID: 1, Task: "T-1", Pane: "p1", Kind: "O1"},
		{RunID: 2, Task: "T-2", Pane: "p2", Kind: "O2"},
	})
	if err == nil || !strings.Contains(err.Error(), "add event failed") {
		t.Fatalf("ApplyOdd with a failing recorder = %v, want it to name the failed write", err)
	}
}

// TestLoopWritesOddMark proves the tick writes the mark of its sightings, turns
// a failed write into a warning that does not fail the tick, and skips an
// executor without the step.
func TestLoopWritesOddMark(t *testing.T) {
	now := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	odd := []OddSighting{{RunID: 1, Task: "T-1", Pane: "p1", Kind: "O1"}}
	want := loopRow{"T-1", "watchdog", "odd-output p1 O1: degenerate output [run:1]"}

	rec, hb := &loopRecorder{}, &loopHeartbeat{}
	l := oddMarkLoop(odd, &Executor{Recorder: rec}, rec, hb, now)
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	rows := oddMarkRows(rec)
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("odd rows = %+v, want %+v", rows, want)
	}
	if !hb.set {
		t.Error("heartbeat was not set")
	}

	// A failed write is a warning: the tick passes and the heartbeat is set.
	hbFail := &loopHeartbeat{}
	lFail := oddMarkLoop(odd, &Executor{Recorder: &fakeRecorder{fail: true}}, &loopRecorder{}, hbFail, now)
	if err := lFail.Tick(context.Background()); err != nil {
		t.Fatalf("Tick with a failing mark: %v", err)
	}
	if warnings := lFail.Warnings(); len(warnings) != 1 || !strings.HasPrefix(warnings[0], "odd mark: ") {
		t.Fatalf("warnings = %v, want one odd mark warning", warnings)
	}
	if !hbFail.set {
		t.Error("heartbeat was not set after a failed mark")
	}

	// An executor without the step skips it.
	recPlain := &loopRecorder{}
	if err := oddMarkLoop(odd, &loopExecutor{}, recPlain, &loopHeartbeat{}, now).Tick(context.Background()); err != nil {
		t.Fatalf("Tick with a plain executor: %v", err)
	}
	if rows := oddMarkRows(recPlain); len(rows) != 0 {
		t.Fatalf("odd rows = %+v, want none", rows)
	}
}

// TestLoopOddMarkFromObserver proves the whole path: the real observer counts an
// O1 sighting on its third tick and the real executor writes exactly one mark,
// with no effect on the agent.
func TestLoopOddMarkFromObserver(t *testing.T) {
	first := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	clock, rec := &loopClock{now: first}, &loopRecorder{}
	runs := &loopRuns{infos: []RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: first.Add(-time.Hour)},
	}}
	panes := &loopPanes{
		states: map[string]PaneState{"p1": {Exists: true, HasAgent: true, Status: "working"}},
		tails:  map[string]string{"p1": strings.Repeat("!!!!!!!!!!\n", 20)},
	}
	obs := NewObserver(runs, panes, &loopReports{}, &loopTaskCount{}, rec, &loopManagerSource{}, clock, 10*time.Minute)

	prompter, sender, notifier := &fakePrompter{}, &fakeSender{}, &fakeNotifier{}
	l := &Loop{
		Observer:   obs,
		Executor:   &Executor{Prompter: prompter, Sender: sender, Notify: notifier, Recorder: rec},
		Clock:      clock,
		Checkpoint: time.Hour,
		Heartbeat:  &loopHeartbeat{},
		Recorder:   rec,
	}

	for i := 1; i <= 2; i++ {
		clock.set(first.Add(time.Duration(i) * 30 * time.Second))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		if rows := oddMarkRows(rec); len(rows) != 0 {
			t.Fatalf("tick %d odd rows = %+v, want none", i, rows)
		}
	}

	clock.set(first.Add(90 * time.Second))
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("tick 3: %v", err)
	}
	rows := oddMarkRows(rec)
	want := loopRow{"T-1", "watchdog", "odd-output p1 O1: degenerate output [run:1]"}
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("odd rows = %+v, want %+v", rows, want)
	}
	if len(prompter.prompts)+len(sender.keys)+len(notifier.notifies) != 0 {
		t.Errorf("mark had an effect: prompts %+v keys %+v notifies %+v", prompter.prompts, sender.keys, notifier.notifies)
	}
}

// TestNewestOddMark proves the reader takes the newest usable mark of one pane:
// it skips another pane, a non-watchdog row, a dry-run row and an unknown kind,
// and reads older rows instead.
func TestNewestOddMark(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "watchdog", Line: "odd-output p1 O1: degenerate output [run:1]"},
		{ID: 2, Kind: "watchdog", Line: "odd-output p1 O2: cycling screen [run:1]"},
		{ID: 3, Kind: "watchdog", Line: "odd-output p10 O3: frozen behind a timer [run:4]"},
		{ID: 4, Kind: "escalate", Line: "odd-output p1 O3: frozen behind a timer"},
		{ID: 5, Kind: "watchdog", Line: "odd-output p1 O3: frozen behind a timer [run:1] [dry-run]"},
		{ID: 6, Kind: "watchdog", Line: "odd-output p1 O9: x [run:1]"},
		{ID: 7, Kind: "watchdog", Line: "nudge p1 [run:1]"},
	}
	cases := []struct {
		pane string
		id   int64
		kind string
		ok   bool
	}{
		{"p1", 2, "O2", true},
		{"p10", 3, "O3", true},
		{"p2", 0, "", false},
	}
	for _, c := range cases {
		id, kind, ok := NewestOddMark(events, c.pane)
		if id != c.id || kind != c.kind || ok != c.ok {
			t.Errorf("NewestOddMark(%q) = (%d, %q, %v), want (%d, %q, %v)", c.pane, id, kind, ok, c.id, c.kind, c.ok)
		}
	}
	if id, kind, ok := NewestOddMark(nil, "p1"); id != 0 || kind != "" || ok {
		t.Errorf("NewestOddMark(nil) = (%d, %q, %v), want no mark", id, kind, ok)
	}

	// A mark the executor wrote reads back with its own id and kind.
	rec := &fakeRecorder{}
	if err := (&Executor{Recorder: rec}).ApplyOdd(context.Background(), []OddSighting{{RunID: 4, Task: "T-1", Pane: "p1", Kind: "O3"}}); err != nil {
		t.Fatalf("ApplyOdd: %v", err)
	}
	written, err := rec.Events("T-1")
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	id, kind, ok := NewestOddMark(written, "p1")
	if !ok || kind != "O3" || id != written[0].ID {
		t.Fatalf("NewestOddMark(written) = (%d, %q, %v), want the written O3 with id %d", id, kind, ok, written[0].ID)
	}
}

// TestOddMarkNotCountedNorDecision proves a mark moves no count and is not a
// decision, so it never appears in the summary's decision list.
func TestOddMarkNotCountedNorDecision(t *testing.T) {
	lines := []string{
		"odd-output p1 O1: degenerate output [run:1]",
		"odd-output p1 O2: cycling screen [run:1]",
		"odd-output p1 O3: frozen behind a timer [run:1]",
	}
	if counts := countEvents(lines); len(counts) != 0 {
		t.Errorf("counts = %+v, want none", counts)
	}
	for _, line := range lines {
		if watchdog.IsDecisionLine(line) {
			t.Errorf("%q counted as a decision", line)
		}
	}
}

// TestOddMarkKeepsEscalateEpisode proves a mark between two escalate ticks of the
// same stall does not end the episode, so the escalate and its manager notify are
// not repeated, while every other row keeps its meaning.
func TestOddMarkKeepsEscalateEpisode(t *testing.T) {
	const want = "T-1 rev: no output [run:2]"
	escalate := ledger.Event{ID: 1, Kind: "escalate", Line: want}
	cases := []struct {
		name string
		row  ledger.Event
		dup  bool
	}{
		{"live mark", ledger.Event{ID: 2, Kind: "watchdog", Line: "odd-output rev O3: frozen behind a timer [run:2]"}, true},
		{"dry-run mark", ledger.Event{ID: 2, Kind: "watchdog", Line: "odd-output rev O3: frozen behind a timer [run:2] [dry-run]"}, true},
		{"resume row", ledger.Event{ID: 2, Kind: "watchdog", Line: "resume rev [run:2]"}, false},
		{"non-watchdog row", ledger.Event{ID: 2, Kind: "dispatch", Line: "odd-output rev O3: frozen behind a timer [run:2]"}, false},
	}
	for _, c := range cases {
		if got := duplicateEscalate([]ledger.Event{escalate, c.row}, 2, want); got != c.dup {
			t.Errorf("%s: duplicateEscalate = %v, want %v", c.name, got, c.dup)
		}
	}
}
