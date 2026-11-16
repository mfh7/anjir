package loop

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// countKind counts the recorder rows of one kind.
func countKind(rec *fakeRecorder, kind string) int {
	n := 0
	for _, e := range rec.events {
		if e.kind == kind {
			n++
		}
	}
	return n
}

// dialogChain answers every dialog with the first option.
func dialogChain(choice string) decide.Chain {
	return decide.Chain{Deciders: []decide.Decider{&fakeDecider{
		result:   decide.Answer{Choice: choice, Source: "fake"},
		answered: true,
	}}}
}

// TestExecutorDecideSameDialogEscalates proves the same dialog on the next
// tick gets no second key: one key in total, one decide row, one escalate.
func TestExecutorDecideSameDialogEscalates(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, dialogChain("Yes"))

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if len(sender.keys) != 1 {
		t.Fatalf("keys after first decide = %d, want 1", len(sender.keys))
	}
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if len(sender.keys) != 1 {
		t.Errorf("keys after the same dialog = %d, want still 1", len(sender.keys))
	}
	if got := countRowPrefix(rec, "decide w8:p5:"); got != 1 {
		t.Errorf("decide rows = %d, want 1", got)
	}
	if got := countKind(rec, "escalate"); got != 1 {
		t.Errorf("escalate rows = %d, want 1", got)
	}
	for _, e := range rec.events {
		if e.kind == "escalate" && !strings.Contains(e.line, "dialog still present after the answer") {
			t.Errorf("escalate line = %q, want the still-present reason", e.line)
		}
	}
	if len(notifier.notifies) != 1 {
		t.Errorf("notifies = %d, want 1", len(notifier.notifies))
	}
}

// TestExecutorDecideDifferentDialogAnswered proves a different dialog is
// decided normally, with a second key and a second decide row.
func TestExecutorDecideDifferentDialogAnswered(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	exec := newExec(rec, &fakePrompter{}, sender, &fakeNotifier{}, dialogChain("Yes"))

	first := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	second := decide.Question{Kind: "action", Text: "Continue?", Options: []string{"Yes", "No"}, Reversible: true}

	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &first}); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &second}); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if len(sender.keys) != 2 {
		t.Errorf("keys = %d, want 2 for two different dialogs", len(sender.keys))
	}
	if got := countRowPrefix(rec, "decide w8:p5:"); got != 2 {
		t.Errorf("decide rows = %d, want 2", got)
	}
}

// TestExecutorDecideFingerprintSurvivesRestart proves the fingerprint is read
// from the ledger row, so a new executor over the same ledger still refuses a
// second key for the same dialog.
func TestExecutorDecideFingerprintSurvivesRestart(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	firstSender := &fakeSender{}
	first := &Executor{Prompter: &fakePrompter{}, Sender: firstSender, Notify: &fakeNotifier{}, Recorder: l, Chain: dialogChain("Yes"), Manager: "mgr"}
	if err := first.Execute(context.Background(), action); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if len(firstSender.keys) != 1 {
		t.Fatalf("first keys = %d, want 1", len(firstSender.keys))
	}

	// A new executor over the same ledger is a restart: it has no memory of
	// the first decide except the row.
	secondSender := &fakeSender{}
	second := &Executor{Prompter: &fakePrompter{}, Sender: secondSender, Notify: &fakeNotifier{}, Recorder: l, Chain: dialogChain("Yes"), Manager: "mgr"}
	if err := second.Execute(context.Background(), action); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if len(secondSender.keys) != 0 {
		t.Errorf("second keys = %d, want 0 after a restart", len(secondSender.keys))
	}

	events, err := l.Events("T-1")
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	decides, escalates := 0, 0
	for _, e := range events {
		switch {
		case strings.HasPrefix(e.Line, "decide w8:p5:"):
			decides++
			if !strings.Contains(e.Line, "[fp:") {
				t.Errorf("decide row = %q, want a fingerprint", e.Line)
			}
		case e.Kind == "escalate":
			escalates++
		}
	}
	if decides != 1 {
		t.Errorf("decide rows = %d, want 1", decides)
	}
	if escalates != 1 {
		t.Errorf("escalate rows = %d, want 1", escalates)
	}
}

// linesErrRecorder is a recorder whose row listing fails, to prove the
// executor fails closed instead of sending a second key.
type linesErrRecorder struct {
	*fakeRecorder
	err error
}

func (r *linesErrRecorder) EventLines(string, string) ([]string, error) {
	return nil, r.err
}

// TestExecutorDecideUnreadableHistoryEscalates proves an unreadable decide
// history sends no key, escalates once and notifies once, even across ticks.
func TestExecutorDecideUnreadableHistoryEscalates(t *testing.T) {
	base := &fakeRecorder{}
	rec := &linesErrRecorder{fakeRecorder: base, err: errors.New("ledger read failed")}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	exec := &Executor{Prompter: &fakePrompter{}, Sender: sender, Notify: notifier, Recorder: rec, Chain: dialogChain("Yes"), Manager: "mgr"}

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	for i := 0; i < 2; i++ {
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute %d: %v", i+1, err)
		}
	}
	if len(sender.keys) != 0 {
		t.Errorf("keys = %d, want 0 when the history is unreadable", len(sender.keys))
	}
	if got := countKind(base, "escalate"); got != 1 {
		t.Errorf("escalate rows = %d, want 1", got)
	}
	if len(notifier.notifies) != 1 {
		t.Errorf("notifies = %d, want 1", len(notifier.notifies))
	}
}

// TestExecutorEscalateDedupesPerReason proves two different reasons for the
// same run each escalate once, instead of alternating and repeating.
func TestExecutorEscalateDedupesPerReason(t *testing.T) {
	rec := &fakeRecorder{}
	notifier := &fakeNotifier{}
	exec := newExec(rec, &fakePrompter{}, &fakeSender{}, notifier, decide.Chain{})

	table := watchdog.Action{Kind: "escalate", Task: "T-1", Pane: "p1", Reason: "no output after resume and model switch"}
	checkpoint := watchdog.Action{Kind: "escalate", Task: "T-1", Pane: "p1", Reason: "no progress for 30 minutes (checkpoint)"}
	for i := 0; i < 3; i++ {
		if err := exec.Execute(context.Background(), table); err != nil {
			t.Fatalf("table escalate: %v", err)
		}
		if err := exec.Execute(context.Background(), checkpoint); err != nil {
			t.Fatalf("checkpoint escalate: %v", err)
		}
	}
	if got := countKind(rec, "escalate"); got != 2 {
		t.Errorf("escalate rows = %d, want 2 (one per reason): %+v", got, rec.events)
	}
	if len(notifier.notifies) != 2 {
		t.Errorf("notifies = %d, want 2 (one per reason)", len(notifier.notifies))
	}
}
