package loop

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestManagerNudgeCapRoundTrip proves a manager nudge written by the executor
// through a real ledger is read back by the observer's ManagerEventsSince, so
// the count survives a restart. It uses real watchdog.Evaluate, a real
// *ledger.Ledger and the real ledgerEvents adapter.
func TestManagerNudgeCapRoundTrip(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	now := time.Now()
	in := watchdog.Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		ManagerIdleSince: now.Add(-11 * time.Minute),
		OpenTasks:        1,
		ManagerNudges:    0,
	}
	actions := watchdog.Evaluate(in)
	if len(actions) != 1 || actions[0].Kind != "nudge" || actions[0].Pane != "" {
		t.Fatalf("actions = %+v, want one manager nudge", actions)
	}

	prompter := &fakePrompter{}
	notifier := &fakeNotifier{}
	exec := &Executor{
		Prompter: prompter,
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: l, // *ledger.Ledger satisfies EventRecorder
		Manager:  "manager-pane",
	}
	if err := exec.Execute(context.Background(), actions[0]); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(prompter.prompts) != 1 || prompter.prompts[0].pane != "manager-pane" {
		t.Fatalf("prompts = %+v, want one to the manager pane", prompter.prompts)
	}

	lines, err := ledgerEvents{l: l}.ManagerEventsSince(time.Time{})
	if err != nil {
		t.Fatalf("ManagerEventsSince: %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("manager lines = %v, want 1", lines)
	}
	if !strings.HasPrefix(lines[0], watchdog.EventManagerNudge) {
		t.Fatalf("manager line = %q, want the manager-nudge prefix", lines[0])
	}
	if got := countManagerNudges(lines); got != 1 {
		t.Fatalf("countManagerNudges = %d, want 1", got)
	}
}

// TestEscalateDryRunAndLiveAreSeparateEpisodes proves a long dry-run row keeps
// its markers inside the ledger's 200-rune limit, and that a mode switch
// escalates the same stall again: a dry-run row never quiets a live one, and
// neither does a live row quiet a dry one. Each mode keeps one row per episode.
func TestEscalateDryRunAndLiveAreSeparateEpisodes(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	task, err := l.NewTask("Test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}

	reason := strings.Repeat("x", 280)
	action := watchdog.Action{Kind: "escalate", Task: task, Pane: "w8:p5", Reason: reason}

	dryNotifier := &fakeNotifier{}
	dry := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   dryNotifier,
		Recorder: l,
		Manager:  "manager-pane",
		DryRun:   true,
	}
	// Five dry-run ticks of the same stall write one row and touch no pane.
	for range 5 {
		if err := dry.Execute(context.Background(), action); err != nil {
			t.Fatalf("dry Execute: %v", err)
		}
	}
	if len(dryNotifier.notifies) != 0 {
		t.Fatalf("dry notifies = %d, want 0", len(dryNotifier.notifies))
	}

	events, err := l.Events(task)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) != 1 || events[0].Kind != "escalate" {
		t.Fatalf("events = %+v, want one escalate row", events)
	}
	if !strings.HasSuffix(events[0].Line, watchdog.DryRunMarker) {
		t.Fatalf("stored dry-run line = %q, want the marker inside the 200-rune limit", events[0].Line)
	}

	// The mode goes on and the same stall comes again: a new row, delivered.
	liveNotifier := &fakeNotifier{}
	live := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   liveNotifier,
		Recorder: l,
		Manager:  "manager-pane",
	}
	for range 5 {
		if err := live.Execute(context.Background(), action); err != nil {
			t.Fatalf("live Execute: %v", err)
		}
	}
	if len(liveNotifier.notifies) != 1 {
		t.Fatalf("live notifies = %d, want 1 (the mode switch escalates again, and the five ticks dedupe)", len(liveNotifier.notifies))
	}
	rows := escalateRows(t, l, task)
	if len(rows) != 2 {
		t.Fatalf("escalate rows = %d, want the dry-run row and the live row", len(rows))
	}
	if strings.HasSuffix(rows[1].Line, watchdog.DryRunMarker) {
		t.Fatalf("second row = %q, want a live row", rows[1].Line)
	}

	// Any other row of the task starts a new episode (this escalate carries no
	// run marker), so the same reason is a new escalation and reaches the user.
	if err := l.AddEvent(task, "watchdog", "resume w8:p5 continue"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	second := &fakeNotifier{}
	again := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   second,
		Recorder: l,
		Manager:  "manager-pane",
	}
	if err := again.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute after progress: %v", err)
	}
	if len(second.notifies) != 1 {
		t.Fatalf("notifies after progress = %d, want 1 (a new episode escalates again)", len(second.notifies))
	}
}
