package loop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/dialog"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// testAbsPath returns parts joined under an absolute root of the running
// system, so a test path stays absolute on Unix and Windows alike.
func testAbsPath(parts ...string) string {
	root := string(filepath.Separator)
	if v := filepath.VolumeName(os.TempDir()); v != "" {
		root = v + string(filepath.Separator)
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// fakePrompter implements PanePrompter.
type fakePrompter struct {
	prompts []promptCall
	fail    bool
	onCall  func()
}

type promptCall struct {
	pane string
	text string
}

func (f *fakePrompter) Prompt(ctx context.Context, pane, text string) error {
	if f.onCall != nil {
		f.onCall()
	}
	if f.fail {
		return errors.New("prompt failed")
	}
	f.prompts = append(f.prompts, promptCall{pane, text})
	return nil
}

// fakeSender implements PaneKeys.
type fakeSender struct {
	keys   []keysCall
	fail   bool
	onCall func()
}

type keysCall struct {
	pane string
	keys []string
}

func (f *fakeSender) SendKeys(ctx context.Context, pane string, keys ...string) error {
	if f.onCall != nil {
		f.onCall()
	}
	if f.fail {
		return errors.New("send-keys failed")
	}
	f.keys = append(f.keys, keysCall{pane, keys})
	return nil
}

// fakeNotifier implements Notifier.
type fakeNotifier struct {
	notifies []notifyCall
	fail     bool
	onCall   func()
}

type notifyCall struct {
	pane string
	text string
}

func (f *fakeNotifier) Notify(ctx context.Context, pane, text string) error {
	if f.onCall != nil {
		f.onCall()
	}
	if f.fail {
		return errors.New("notify failed")
	}
	f.notifies = append(f.notifies, notifyCall{pane, text})
	return nil
}

// fakeRecorder implements EventRecorder.
type fakeRecorder struct {
	events    []eventCall
	lastEvent map[string]string // task:kind -> line
	fail      bool
}

type eventCall struct {
	task string
	kind string
	line string
}

func (f *fakeRecorder) AddEvent(task, kind, line string) error {
	if f.fail {
		return errors.New("add event failed")
	}
	f.events = append(f.events, eventCall{task, kind, line})
	if f.lastEvent == nil {
		f.lastEvent = make(map[string]string)
	}
	f.lastEvent[task+":"+kind] = line
	return nil
}

func (f *fakeRecorder) LastEvent(task, kind string) (string, bool, error) {
	if f.fail {
		return "", false, errors.New("last event failed")
	}
	line, ok := f.lastEvent[task+":"+kind]
	return line, ok, nil
}

// EventLines lists the rows of one kind that start with prefix, oldest first,
// so the executor's dialog fingerprint check works against the fake too.
func (f *fakeRecorder) EventLines(kind, prefix string) ([]string, error) {
	if f.fail {
		return nil, errors.New("event lines failed")
	}
	var out []string
	for _, e := range f.events {
		if e.kind == kind && strings.HasPrefix(e.line, prefix) {
			out = append(out, e.line)
		}
	}
	return out, nil
}

// Events lists the rows of one task in write order, so the executor's escalate
// dedupe works against the fake too.
func (f *fakeRecorder) Events(task string) ([]ledger.Event, error) {
	if f.fail {
		return nil, errors.New("events failed")
	}
	var out []ledger.Event
	for i, e := range f.events {
		if e.task == task {
			out = append(out, ledger.Event{ID: int64(i + 1), Task: e.task, Kind: e.kind, Line: e.line})
		}
	}
	return out, nil
}

// fakeDecider implements decide.Decider for testing.
type fakeDecider struct {
	result   decide.Answer
	answered bool
	err      error
}

func (f *fakeDecider) Name() string {
	return "fake"
}

func (f *fakeDecider) Decide(ctx context.Context, q decide.Question) (decide.Answer, bool, error) {
	return f.result, f.answered, f.err
}

// recordingRecorder wraps a fakeRecorder and calls a callback before each AddEvent.
// This is used to test "record first, act second" ordering.
type recordingRecorder struct {
	*fakeRecorder
	beforePrompt func()
}

func (r *recordingRecorder) AddEvent(task, kind, line string) error {
	if r.beforePrompt != nil {
		r.beforePrompt()
	}
	return r.fakeRecorder.AddEvent(task, kind, line)
}

func TestExecutorNudge(t *testing.T) {
	tests := []struct {
		name           string
		action         watchdog.Action
		wantPrompts    []promptCall
		wantNotifies   []notifyCall
		wantEvents     []eventCall
		dryRun         bool
		wantErr        bool
		checkEventLine func(t *testing.T, line string)
	}{
		{
			name: "regular nudge",
			action: watchdog.Action{
				Kind: "nudge",
				Task: "T-1",
				Pane: "w8:p5",
			},
			wantPrompts: []promptCall{
				{"w8:p5", "you went idle without filing a report; if your work is done, file the report with the report command from your first instructions, otherwise continue"},
			},
			wantEvents: []eventCall{
				{"T-1", "watchdog", "nudge w8:p5 you went idle without filing a report; if your work is done, file the report with the report command from your first instructions, otherwise continue"},
			},
		},
		{
			name: "manager nudge",
			action: watchdog.Action{
				Kind: "nudge",
				Task: "T-1",
				Pane: "",
				Text: "what next?",
			},
			wantPrompts: []promptCall{
				{"manager-pane", "what next?"},
			},
			wantEvents: []eventCall{
				{"T-1", "watchdog", "manager-nudge manager-pane what next?"},
			},
		},
		{
			name: "nudge dry run",
			action: watchdog.Action{
				Kind: "nudge",
				Task: "T-1",
				Pane: "w8:p5",
			},
			dryRun: true,
			wantEvents: []eventCall{
				{"T-1", "watchdog", "nudge w8:p5 you went idle without filing a report; if your work is done, file the report with the report command from your first instructions, otherwise continue [dry-run]"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prompter := &fakePrompter{}
			notifier := &fakeNotifier{}
			recorder := &fakeRecorder{}

			exec := &Executor{
				Prompter: prompter,
				Sender:   &fakeSender{},
				Notify:   notifier,
				Recorder: recorder,
				Manager:  "manager-pane",
				DryRun:   tt.dryRun,
			}

			err := exec.Execute(context.Background(), tt.action)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Execute() err = %v, wantErr %v", err, tt.wantErr)
			}

			if len(prompter.prompts) != len(tt.wantPrompts) {
				t.Errorf("prompts = %d, want %d", len(prompter.prompts), len(tt.wantPrompts))
			}
			if len(notifier.notifies) != len(tt.wantNotifies) {
				t.Errorf("notifies = %d, want %d", len(notifier.notifies), len(tt.wantNotifies))
			}
			if len(recorder.events) != len(tt.wantEvents) {
				t.Errorf("events = %d, want %d", len(recorder.events), len(tt.wantEvents))
			}

			for i, want := range tt.wantEvents {
				if i >= len(recorder.events) {
					break
				}
				got := recorder.events[i]
				if got.task != want.task || got.kind != want.kind {
					t.Errorf("event[%d] = %+v, want %+v", i, got, want)
				}
				if tt.checkEventLine != nil {
					tt.checkEventLine(t, got.line)
				} else if got.line != want.line {
					t.Errorf("event[%d].line = %q, want %q", i, got.line, want.line)
				}
			}
		})
	}
}

func TestExecutorResume(t *testing.T) {
	prompter := &fakePrompter{}
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: prompter,
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "resume",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(prompter.prompts) != 1 {
		t.Fatalf("prompts = %d, want 1", len(prompter.prompts))
	}
	if prompter.prompts[0].pane != "w8:p5" {
		t.Errorf("prompt pane = %q, want w8:p5", prompter.prompts[0].pane)
	}
	wantText := "continue where you left off; when done, file your report"
	if prompter.prompts[0].text != wantText {
		t.Errorf("prompt text = %q, want %q", prompter.prompts[0].text, wantText)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	wantLine := "resume w8:p5 continue where you left off; when done, file your report"
	if recorder.events[0].line != wantLine {
		t.Errorf("event line = %q, want %q", recorder.events[0].line, wantLine)
	}
}

func TestExecutorRelaunch(t *testing.T) {
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "relaunch",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	if !strings.Contains(recorder.events[0].line, "needs the flow: handed to the user") {
		t.Errorf("event line = %q, want 'needs the flow: handed to the user'", recorder.events[0].line)
	}

	if len(notifier.notifies) != 1 {
		t.Fatalf("notifies = %d, want 1", len(notifier.notifies))
	}
	if !strings.Contains(notifier.notifies[0].text, "needs the flow: handed to the user") {
		t.Errorf("notify text = %q, want 'needs the flow: handed to the user'", notifier.notifies[0].text)
	}
}

func TestExecutorSwitchModel(t *testing.T) {
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "switch-model",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	if !strings.Contains(recorder.events[0].line, "needs the flow: handed to the user") {
		t.Errorf("event line = %q, want 'needs the flow: handed to the user'", recorder.events[0].line)
	}
}

func TestExecutorDecide(t *testing.T) {
	tests := []struct {
		name         string
		question     decide.Question
		answer       decide.Answer
		decided      bool
		chainErr     error
		wantKeys     []keysCall
		wantEvents   int
		wantEscalate bool
		dryRun       bool
	}{
		{
			name: "numbered options sends digit",
			question: decide.Question{
				Kind:       "action",
				Text:       "Confirm?",
				Options:    []string{"Yes", "No"},
				Reversible: true,
			},
			answer: decide.Answer{
				Choice: "Yes",
				Source: "fake",
			},
			decided:    true,
			wantKeys:   []keysCall{{pane: "w8:p5", keys: []string{"1"}}},
			wantEvents: 1,
		},
		{
			name: "folder-trust sends enter",
			question: decide.Question{
				Kind:       "folder-trust",
				Text:       "Trust this folder?",
				Reversible: true,
			},
			answer: decide.Answer{
				Choice: "yes",
				Source: "rules",
			},
			decided:    true,
			wantKeys:   []keysCall{{pane: "w8:p5", keys: []string{"Enter"}}},
			wantEvents: 1,
		},
		{
			name: "plain choice sends no keys",
			question: decide.Question{
				Kind:       "choice",
				Text:       "Choose A or B",
				Reversible: true,
			},
			answer: decide.Answer{
				Choice: "A",
				Source: "fake",
			},
			decided:    true,
			wantKeys:   nil,
			wantEvents: 1, // validate first: only the escalate row, no decide row
		},
		{
			name: "undecided escalates",
			question: decide.Question{
				Kind:       "action",
				Text:       "Confirm?",
				Reversible: true,
			},
			answer:       decide.Answer{},
			decided:      false,
			wantEscalate: true,
			wantEvents:   1,
		},
		{
			name: "chain error escalates",
			question: decide.Question{
				Kind:       "action",
				Text:       "Confirm?",
				Reversible: true,
			},
			answer:       decide.Answer{},
			chainErr:     errors.New("chain broken"),
			wantEscalate: true,
			wantEvents:   1,
		},
		{
			name: "model decider with p=empty",
			question: decide.Question{
				Kind:       "action",
				Text:       "Confirm?",
				Options:    []string{"Yes", "No"},
				Reversible: true,
			},
			answer: decide.Answer{
				Choice:      "Yes",
				Source:      "fake",
				Provider:    "kenari",
				Model:       "qwen3-5-397b-a17b:free",
				Probability: nil,
			},
			decided:    true,
			wantKeys:   []keysCall{{pane: "w8:p5", keys: []string{"1"}}},
			wantEvents: 1,
		},
		{
			name: "dry run no keys",
			question: decide.Question{
				Kind:       "action",
				Text:       "Confirm?",
				Options:    []string{"Yes", "No"},
				Reversible: true,
			},
			answer: decide.Answer{
				Choice: "Yes",
				Source: "fake",
			},
			decided:    true,
			dryRun:     true,
			wantKeys:   nil,
			wantEvents: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sender := &fakeSender{}
			recorder := &fakeRecorder{}
			notifier := &fakeNotifier{}
			chain := decide.Chain{
				Deciders: []decide.Decider{&fakeDecider{result: tt.answer, answered: tt.decided, err: tt.chainErr}},
			}

			exec := &Executor{
				Prompter: &fakePrompter{},
				Sender:   sender,
				Notify:   notifier,
				Recorder: recorder,
				Chain:    chain,
				Manager:  "manager-pane",
				DryRun:   tt.dryRun,
			}

			action := watchdog.Action{
				Kind:     "decide",
				Task:     "T-1",
				Pane:     "w8:p5",
				Question: &tt.question,
			}

			err := exec.Execute(context.Background(), action)
			if err != nil && !tt.wantEscalate {
				t.Fatalf("Execute() = %v", err)
			}

			if len(sender.keys) != len(tt.wantKeys) {
				t.Errorf("keys = %d, want %d: got %+v", len(sender.keys), len(tt.wantKeys), sender.keys)
			}

			if len(recorder.events) != tt.wantEvents {
				t.Errorf("events = %d, want %d", len(recorder.events), tt.wantEvents)
			}

			if tt.wantEscalate {
				if len(recorder.events) == 0 {
					t.Fatal("expected escalate event")
				}
				if recorder.events[0].kind != "escalate" {
					t.Errorf("event kind = %q, want escalate", recorder.events[0].kind)
				}
			}
		})
	}
}

func TestExecutorAnswer(t *testing.T) {
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind:   "answer",
		Task:   "T-1",
		Text:   "The answer is yes",
		Rule:   "folder-trust-rule",
		Reason: "rule folder-trust-rule answered question T-1",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	wantLine := "answer T-1: rule folder-trust-rule answered question T-1"
	if recorder.events[0].line != wantLine {
		t.Errorf("event line = %q, want %q", recorder.events[0].line, wantLine)
	}

	if len(notifier.notifies) != 1 {
		t.Fatalf("notifies = %d, want 1", len(notifier.notifies))
	}
	if notifier.notifies[0].text != "The answer is yes" {
		t.Errorf("notify text = %q, want 'The answer is yes'", notifier.notifies[0].text)
	}
}

func TestExecutorEscalate(t *testing.T) {
	tests := []struct {
		name          string
		action        watchdog.Action
		existingEsc   string
		existingEscOK bool
		wantEvents    int
		wantNotifies  int
		dryRun        bool
	}{
		{
			name: "first escalate",
			action: watchdog.Action{
				Kind:   "escalate",
				Task:   "T-1",
				Pane:   "w8:p5",
				Reason: "agent idle after nudge",
			},
			wantEvents:   1,
			wantNotifies: 1,
		},
		{
			name: "duplicate escalate skipped",
			action: watchdog.Action{
				Kind:   "escalate",
				Task:   "T-1",
				Pane:   "w8:p5",
				Reason: "agent idle after nudge",
			},
			existingEsc:   "T-1 w8:p5: agent idle after nudge",
			existingEscOK: true,
			wantEvents:    0,
			wantNotifies:  0,
		},
		{
			name: "manager pane empty",
			action: watchdog.Action{
				Kind:   "escalate",
				Task:   "T-1",
				Pane:   "",
				Reason: "manager idle",
			},
			wantEvents:   1,
			wantNotifies: 1,
		},
		{
			name: "dry run",
			action: watchdog.Action{
				Kind:   "escalate",
				Task:   "T-1",
				Pane:   "w8:p5",
				Reason: "agent idle",
			},
			dryRun:       true,
			wantEvents:   1,
			wantNotifies: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{}
			notifier := &fakeNotifier{}
			seeded := 0
			if tt.existingEscOK {
				// The dedupe reads the task's escalate rows, so seed the row
				// itself, not only the last-event cache.
				recorder.events = append(recorder.events, eventCall{"T-1", "escalate", tt.existingEsc})
				seeded = 1
				recorder.lastEvent = map[string]string{"T-1:escalate": tt.existingEsc}
			}

			exec := &Executor{
				Prompter: &fakePrompter{},
				Sender:   &fakeSender{},
				Notify:   notifier,
				Recorder: recorder,
				Manager:  "manager-pane",
				DryRun:   tt.dryRun,
			}

			if err := exec.Execute(context.Background(), tt.action); err != nil {
				t.Fatalf("Execute() = %v", err)
			}

			if got := len(recorder.events) - seeded; got != tt.wantEvents {
				t.Errorf("events = %d, want %d", got, tt.wantEvents)
			}
			if len(notifier.notifies) != tt.wantNotifies {
				t.Errorf("notifies = %d, want %d", len(notifier.notifies), tt.wantNotifies)
			}
		})
	}
}

func TestExecutorUnknown(t *testing.T) {
	recorder := &fakeRecorder{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "unknown-kind",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	if recorder.events[0].kind != "escalate" {
		t.Errorf("event kind = %q, want escalate", recorder.events[0].kind)
	}
	if !strings.Contains(recorder.events[0].line, "unknown action kind") {
		t.Errorf("event line = %q, want 'unknown action kind'", recorder.events[0].line)
	}
}

func TestExecutorNone(t *testing.T) {
	recorder := &fakeRecorder{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "none",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	if len(recorder.events) != 0 {
		t.Errorf("events = %d, want 0", len(recorder.events))
	}
}

func TestExecutorRecordFirstActSecond(t *testing.T) {
	promptCalled := false
	recorder := &recordingRecorder{
		fakeRecorder: &fakeRecorder{},
		beforePrompt: func() {
			promptCalled = true
		},
	}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "nudge",
		Task: "T-1",
		Pane: "w8:p5",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	// The event should be recorded before the prompt is called
	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	// Prompt should have been called after recording
	if !promptCalled {
		t.Error("prompt was not called after recording")
	}
}

func TestExecutorEffectFailure(t *testing.T) {
	prompter := &fakePrompter{fail: true}
	recorder := &fakeRecorder{}

	exec := &Executor{
		Prompter: prompter,
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "nudge",
		Task: "T-1",
		Pane: "w8:p5",
	}

	err := exec.Execute(context.Background(), action)
	if err == nil {
		t.Fatal("Execute() should return error when effect fails")
	}

	// Should have two events: the original and the -failed row
	if len(recorder.events) != 2 {
		t.Errorf("events = %d, want 2", len(recorder.events))
	}

	// Second event should be the -failed row
	if len(recorder.events) >= 2 {
		failedEvent := recorder.events[1]
		if !strings.Contains(failedEvent.line, "-failed") {
			t.Errorf("failed event line = %q, want '-failed'", failedEvent.line)
		}
		if !strings.Contains(failedEvent.line, "prompt failed") {
			t.Errorf("failed event line = %q, want 'prompt failed'", failedEvent.line)
		}
	}
}

func TestExecutorLedgerFailure(t *testing.T) {
	recorder := &fakeRecorder{fail: true}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	action := watchdog.Action{
		Kind: "nudge",
		Task: "T-1",
		Pane: "w8:p5",
	}

	err := exec.Execute(context.Background(), action)
	if err == nil {
		t.Fatal("Execute() should return error when ledger fails")
	}
	if !strings.Contains(err.Error(), "record event") {
		t.Errorf("err = %v, want 'record event'", err)
	}

	// Effect should NOT be performed when ledger fails
	if len(recorder.events) != 0 {
		t.Errorf("events = %d, want 0 (effect should not be performed)", len(recorder.events))
	}
}

func TestExecutorCountsRoundTrip(t *testing.T) {
	// Test that executor's rows can be counted back by the observer's counting function
	recorder := &fakeRecorder{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   &fakeNotifier{},
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	// Execute various actions
	actions := []watchdog.Action{
		{Kind: "relaunch", Task: "T-1", Pane: "w8:p5"},
		{Kind: "nudge", Task: "T-1", Pane: "w8:p5"},
		{Kind: "nudge", Task: "T-1", Pane: "w8:p5"},
		{Kind: "resume", Task: "T-1", Pane: "w8:p5"},
		{Kind: "switch-model", Task: "T-1", Pane: "w8:p5"},
	}

	for _, action := range actions {
		if err := exec.Execute(context.Background(), action); err != nil {
			t.Fatalf("Execute() = %v", err)
		}
	}

	// Convert events to lines for counting
	lines := make([]string, len(recorder.events))
	for i, e := range recorder.events {
		lines[i] = e.line
	}

	// Count using the observer's function
	counts := countEvents(lines)

	// Check counts
	if counts["w8:p5"].Relaunches != 1 {
		t.Errorf("Relaunches = %d, want 1", counts["w8:p5"].Relaunches)
	}
	if counts["w8:p5"].Nudges != 2 {
		t.Errorf("Nudges = %d, want 2", counts["w8:p5"].Nudges)
	}
	if counts["w8:p5"].Resumes != 1 {
		t.Errorf("Resumes = %d, want 1", counts["w8:p5"].Resumes)
	}
	if counts["w8:p5"].ModelSwitches != 1 {
		t.Errorf("ModelSwitches = %d, want 1", counts["w8:p5"].ModelSwitches)
	}
}

func TestExecutorManagerNudgeOnlyToManager(t *testing.T) {
	prompter := &fakePrompter{}
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: prompter,
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
	}

	// Manager nudge (empty pane)
	action := watchdog.Action{
		Kind: "nudge",
		Task: "T-1",
		Pane: "",
		Text: "what next?",
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	// Should only prompt the manager pane
	if len(prompter.prompts) != 1 {
		t.Fatalf("prompts = %d, want 1", len(prompter.prompts))
	}
	if prompter.prompts[0].pane != "manager-pane" {
		t.Errorf("prompt pane = %q, want manager-pane", prompter.prompts[0].pane)
	}

	// Event should use EventManagerNudge prefix
	if len(recorder.events) != 1 {
		t.Fatalf("events = %d, want 1", len(recorder.events))
	}
	if !strings.HasPrefix(recorder.events[0].line, "manager-nudge") {
		t.Errorf("event line = %q, want 'manager-nudge' prefix", recorder.events[0].line)
	}
}

func TestExecutorForbiddenWordEscalates(t *testing.T) {
	recorder := &fakeRecorder{}
	notifier := &fakeNotifier{}

	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   &fakeSender{},
		Notify:   notifier,
		Recorder: recorder,
		Manager:  "manager-pane",
		Chain:    decide.Chain{},
	}

	// Question with forbidden word "push"
	question := decide.Question{
		Kind: "action",
		Text: "Should I push the changes?",
	}

	action := watchdog.Action{
		Kind:     "decide",
		Task:     "T-1",
		Pane:     "w8:p5",
		Question: &question,
	}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}

	// Should escalate due to forbidden word
	if len(recorder.events) == 0 {
		t.Fatal("expected escalate event for forbidden word")
	}
	if recorder.events[0].kind != "escalate" {
		t.Errorf("event kind = %q, want escalate", recorder.events[0].kind)
	}
}

func TestExecutorDecideEventLine(t *testing.T) {
	tests := []struct {
		name       string
		question   decide.Question
		answer     decide.Answer
		wantInLine string
	}{
		{
			name:       "rules answer no probability",
			question:   decide.Question{Kind: "folder-trust", Text: "Trust?", Reversible: true},
			answer:     decide.Answer{Choice: "yes", Source: "rules"},
			wantInLine: "folder-trust: yes by rules",
		},
		{
			name:       "model with p=empty",
			question:   decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes"}, Reversible: true},
			answer:     decide.Answer{Choice: "Yes", Source: "openai_compat", Provider: "kenari", Model: "qwen", Probability: nil},
			wantInLine: "p=empty",
		},
		{
			name:       "model with probability",
			question:   decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes"}, Reversible: true},
			answer:     decide.Answer{Choice: "Yes", Source: "openai_compat", Provider: "kenari", Model: "qwen", Probability: ptr(0.95)},
			wantInLine: "p=0.95",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := &fakeRecorder{}
			chain := decide.Chain{
				Deciders: []decide.Decider{&fakeDecider{result: tt.answer, answered: true}},
			}

			exec := &Executor{
				Prompter: &fakePrompter{},
				Sender:   &fakeSender{},
				Notify:   &fakeNotifier{},
				Recorder: recorder,
				Manager:  "manager-pane",
				Chain:    chain,
			}

			action := watchdog.Action{
				Kind:     "decide",
				Task:     "T-1",
				Pane:     "w8:p5",
				Question: &tt.question,
			}

			if err := exec.Execute(context.Background(), action); err != nil {
				t.Fatalf("Execute() = %v", err)
			}

			if len(recorder.events) != 1 {
				t.Fatalf("events = %d, want 1", len(recorder.events))
			}

			line := recorder.events[0].line
			if !strings.Contains(line, tt.wantInLine) {
				t.Errorf("event line = %q, want to contain %q", line, tt.wantInLine)
			}
		})
	}
}

func ptr(f float64) *float64 {
	return &f
}

// panicDecider panics inside Decide, to prove the executor recovers it.
type panicDecider struct{}

func (panicDecider) Name() string { return "panic" }

func (panicDecider) Decide(ctx context.Context, q decide.Question) (decide.Answer, bool, error) {
	panic("boom")
}

// hasRowPrefix reports whether the recorder holds a line starting with prefix.
func hasRowPrefix(rec *fakeRecorder, prefix string) bool {
	for _, e := range rec.events {
		if strings.HasPrefix(e.line, prefix) {
			return true
		}
	}
	return false
}

// countRowPrefix counts the recorder lines starting with prefix.
func countRowPrefix(rec *fakeRecorder, prefix string) int {
	n := 0
	for _, e := range rec.events {
		if strings.HasPrefix(e.line, prefix) {
			n++
		}
	}
	return n
}

func newExec(rec *fakeRecorder, prompter *fakePrompter, sender *fakeSender, notifier *fakeNotifier, chain decide.Chain) *Executor {
	return &Executor{
		Prompter: prompter,
		Sender:   sender,
		Notify:   notifier,
		Recorder: rec,
		Chain:    chain,
		Manager:  "manager-pane",
	}
}

// TestExecutorRecordBeforeEffect proves the ledger row exists at the moment
// the effect runs, for Prompt, SendKeys and Notify.
func TestExecutorRecordBeforeEffect(t *testing.T) {
	options := []string{"Yes", "No"}
	tests := []struct {
		name    string
		action  watchdog.Action
		chain   decide.Chain
		effect  func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func())
		wantRow string
	}{
		{
			name:    "nudge prompt",
			action:  watchdog.Action{Kind: "nudge", Task: "T-1", Pane: "w8:p5"},
			wantRow: "nudge w8:p5",
			effect: func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func()) {
				p.onCall = check
			},
		},
		{
			name:    "resume prompt",
			action:  watchdog.Action{Kind: "resume", Task: "T-1", Pane: "w8:p5"},
			wantRow: "resume w8:p5",
			effect: func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func()) {
				p.onCall = check
			},
		},
		{
			name: "decide keys",
			action: watchdog.Action{
				Kind: "decide", Task: "T-1", Pane: "w8:p5",
				Question: &decide.Question{Kind: "action", Text: "Confirm?", Options: options, Reversible: true},
			},
			chain:   decide.Chain{Deciders: []decide.Decider{&fakeDecider{result: decide.Answer{Choice: "Yes", Source: "fake"}, answered: true}}},
			wantRow: "decide w8:p5",
			effect: func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func()) {
				s.onCall = check
			},
		},
		{
			name:    "escalate notify",
			action:  watchdog.Action{Kind: "escalate", Task: "T-1", Pane: "w8:p5", Reason: "agent idle"},
			wantRow: "T-1 w8:p5: agent idle",
			effect: func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func()) {
				n.onCall = check
			},
		},
		{
			name:    "answer notify",
			action:  watchdog.Action{Kind: "answer", Task: "T-1", Rule: "r", Reason: "rule r answered question T-1", Text: "yes"},
			wantRow: "answer T-1: rule r answered question T-1",
			effect: func(p *fakePrompter, s *fakeSender, n *fakeNotifier, check func()) {
				n.onCall = check
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &fakeRecorder{}
			prompter := &fakePrompter{}
			sender := &fakeSender{}
			notifier := &fakeNotifier{}
			rowSeen := false
			check := func() {
				if hasRowPrefix(rec, tt.wantRow) {
					rowSeen = true
				}
			}
			tt.effect(prompter, sender, notifier, check)
			exec := newExec(rec, prompter, sender, notifier, tt.chain)

			if err := exec.Execute(context.Background(), tt.action); err != nil {
				t.Fatalf("Execute() = %v", err)
			}
			if !rowSeen {
				t.Errorf("effect ran before the ledger row %q existed", tt.wantRow)
			}
		})
	}
}

// TestExecutorDecideValidateFirst proves an invalid answer writes only ONE
// escalate row, NO decide row, ZERO keys and one Notify to the manager.
func TestExecutorDecideValidateFirst(t *testing.T) {
	tests := []struct {
		name     string
		question decide.Question
		answer   decide.Answer
	}{
		{
			name:     "choice not in options",
			question: decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true},
			answer:   decide.Answer{Choice: "Maybe", Source: "fake"},
		},
		{
			name:     "plain choice without options",
			question: decide.Question{Kind: "choice", Text: "Choose A or B", Reversible: true},
			answer:   decide.Answer{Choice: "A", Source: "fake"},
		},
		{
			name:     "option position above 9",
			question: decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"}, Reversible: true},
			answer:   decide.Answer{Choice: "10", Source: "fake"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &fakeRecorder{}
			prompter := &fakePrompter{}
			sender := &fakeSender{}
			notifier := &fakeNotifier{}
			chain := decide.Chain{Deciders: []decide.Decider{&fakeDecider{result: tt.answer, answered: true}}}
			exec := newExec(rec, prompter, sender, notifier, chain)

			action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &tt.question}
			_ = exec.Execute(context.Background(), action)

			if len(rec.events) != 1 {
				t.Fatalf("events = %d, want exactly 1: %+v", len(rec.events), rec.events)
			}
			if rec.events[0].kind != "escalate" {
				t.Errorf("event kind = %q, want escalate", rec.events[0].kind)
			}
			if strings.HasPrefix(rec.events[0].line, "decide") {
				t.Errorf("event line = %q, want no decide row", rec.events[0].line)
			}
			if len(sender.keys) != 0 {
				t.Errorf("keys = %d, want 0", len(sender.keys))
			}
			if len(notifier.notifies) != 1 {
				t.Fatalf("notifies = %d, want 1", len(notifier.notifies))
			}
			if notifier.notifies[0].pane != "manager-pane" {
				t.Errorf("notify pane = %q, want manager-pane", notifier.notifies[0].pane)
			}
		})
	}
}

// TestExecutorOlderTrustMenuOnYes: the older trust screen, whose cursor starts on
// the yes, still gets Enter.
func TestExecutorOlderTrustMenuOnYes(t *testing.T) {
	repo := testAbsPath("repo")
	worktree := testAbsPath("w", "T-1")
	q := dialog.FromRunTail(" Do you trust the files in this folder?\n\n "+worktree+"\n\n ❯ 1. Yes, proceed\n   2. No, exit\n", repo, worktree)
	if q.Kind != "folder-trust" {
		t.Fatalf("kind = %q, want folder-trust", q.Kind)
	}
	sender := &fakeSender{}
	exec := newExec(&fakeRecorder{}, &fakePrompter{}, sender, &fakeNotifier{}, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: q}); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if got := fmt.Sprint(sender.keys); got != "[{w8:p5 [Enter]}]" {
		t.Errorf("keys = %s, want one Enter", got)
	}
}

// TestExecutorTrustMenuOnNoEscalates: a menu that starts on a no and is not
// Claude's trust menu gets no key and goes to the manager.
func TestExecutorTrustMenuOnNoEscalates(t *testing.T) {
	worktree := testAbsPath("w", "T-1")
	q := dialog.FromTail(" Trust this folder?\n\n "+worktree+"\n\n ❯ No, exit\n   Yes, always trust it\n", worktree)
	if q.Kind != "folder-trust" {
		t.Fatalf("kind = %q, want folder-trust", q.Kind)
	}
	rec, sender, notifier := &fakeRecorder{}, &fakeSender{}, &fakeNotifier{}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: q}); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if len(sender.keys) != 0 {
		t.Errorf("keys = %v, want none", sender.keys)
	}
	if len(rec.events) != 1 || rec.events[0].kind != "escalate" {
		t.Errorf("events = %+v, want one escalate row", rec.events)
	}
	if len(notifier.notifies) != 1 || notifier.notifies[0].pane != "manager-pane" {
		t.Errorf("notices = %+v, want one to the manager", notifier.notifies)
	}
}

// TestExecutorDecideFolderTrustRules proves the Rules decider answers a
// folder-trust dialog through the executor with exactly Enter, a decide row
// carrying "by rules" and no typed probability.
func TestExecutorDecideFolderTrustRules(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	chain := decide.Chain{Deciders: []decide.Decider{decide.Rules{}}}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

	q := decide.Question{Kind: "folder-trust", Text: "Trust this folder?", Path: "/repo/worktree", Worktree: "/repo/worktree"}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if len(sender.keys) != 1 {
		t.Fatalf("keys = %d, want 1", len(sender.keys))
	}
	if len(sender.keys[0].keys) != 1 || sender.keys[0].keys[0] != "Enter" {
		t.Errorf("keys = %v, want exactly [Enter]", sender.keys[0].keys)
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
	line := rec.events[0].line
	if !strings.HasPrefix(line, "decide w8:p5:") {
		t.Errorf("event line = %q, want decide prefix", line)
	}
	if !strings.Contains(line, "by rules") {
		t.Errorf("event line = %q, want 'by rules'", line)
	}
	if strings.Contains(line, "p=") {
		t.Errorf("event line = %q, want no p for rules", line)
	}
}

// TestExecutorDecideNumberedSingleKey proves a numbered option sends exactly
// one key, the digit, never Enter.
func TestExecutorDecideNumberedSingleKey(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	chain := decide.Chain{Deciders: []decide.Decider{&fakeDecider{result: decide.Answer{Choice: "No", Source: "fake"}, answered: true}}}
	exec := newExec(rec, &fakePrompter{}, sender, &fakeNotifier{}, chain)

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if len(sender.keys) != 1 {
		t.Fatalf("key calls = %d, want 1", len(sender.keys))
	}
	if len(sender.keys[0].keys) != 1 {
		t.Fatalf("keys = %v, want exactly one", sender.keys[0].keys)
	}
	if sender.keys[0].keys[0] != "2" {
		t.Errorf("key = %q, want 2", sender.keys[0].keys[0])
	}
	if sender.keys[0].keys[0] == "Enter" {
		t.Error("numbered option sent Enter, want the digit only")
	}
}

// TestExecutorDecideThresholdDefault proves the default threshold is 0.8:
// 0.5 and 0.79 are refused, 0.8 and 0.95 are accepted.
func TestExecutorDecideThresholdDefault(t *testing.T) {
	tests := []struct {
		name     string
		prob     float64
		wantKeys int
	}{
		{"0.5 refused", 0.5, 0},
		{"0.79 refused", 0.79, 0},
		{"0.8 accepted", 0.8, 1},
		{"0.95 accepted", 0.95, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &fakeRecorder{}
			sender := &fakeSender{}
			notifier := &fakeNotifier{}
			p := tt.prob
			chain := decide.Chain{Deciders: []decide.Decider{&fakeDecider{
				result:   decide.Answer{Choice: "Yes", Source: "openai_compat", Provider: "kenari", Model: "qwen", Probability: &p},
				answered: true,
			}}}
			exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

			q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
			action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}
			_ = exec.Execute(context.Background(), action)

			if len(sender.keys) != tt.wantKeys {
				t.Errorf("key calls = %d, want %d", len(sender.keys), tt.wantKeys)
			}
			if tt.wantKeys == 0 {
				if len(rec.events) != 1 || rec.events[0].kind != "escalate" {
					t.Errorf("events = %+v, want exactly one escalate row", rec.events)
				}
			} else if !strings.HasPrefix(rec.events[0].line, "decide") {
				t.Errorf("event line = %q, want decide", rec.events[0].line)
			}
		})
	}
}

// TestExecutorDecideTypedProbabilityBelowThreshold proves a typed probability
// below the threshold escalates with no key and one row.
func TestExecutorDecideTypedProbabilityBelowThreshold(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	p := 0.1
	chain := decide.Chain{Deciders: []decide.Decider{&fakeDecider{
		result:   decide.Answer{Choice: "Yes", Source: "openai_compat", Provider: "kenari", Model: "qwen", Probability: &p},
		answered: true,
	}}}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}
	_ = exec.Execute(context.Background(), action)

	if len(sender.keys) != 0 {
		t.Errorf("keys = %d, want 0", len(sender.keys))
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
	if rec.events[0].kind != "escalate" {
		t.Errorf("event kind = %q, want escalate", rec.events[0].kind)
	}
}

// TestExecutorDecideMultiDigitEscalates proves an option above position 9 is
// escalated instead of sent as a multi-digit key.
func TestExecutorDecideMultiDigitEscalates(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	options := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}
	chain := decide.Chain{Deciders: []decide.Decider{&fakeDecider{result: decide.Answer{Choice: "11", Source: "fake"}, answered: true}}}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: options, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}
	_ = exec.Execute(context.Background(), action)

	if len(sender.keys) != 0 {
		t.Errorf("keys = %d, want 0 for an option above 9", len(sender.keys))
	}
	if len(rec.events) != 1 || rec.events[0].kind != "escalate" {
		t.Errorf("events = %+v, want exactly one escalate row", rec.events)
	}
	if strings.HasPrefix(rec.events[0].line, "decide") {
		t.Errorf("event line = %q, want no decide row", rec.events[0].line)
	}
	if len(notifier.notifies) != 1 {
		t.Errorf("notifies = %d, want 1", len(notifier.notifies))
	}
}

// TestExecutorDeciderPanics proves a panic inside a decider is recovered and
// becomes one escalate row with the reason "decider panicked" plus one notify.
func TestExecutorDeciderPanics(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	chain := decide.Chain{Deciders: []decide.Decider{panicDecider{}}}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

	q := decide.Question{Kind: "action", Text: "Confirm?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v, want nil after recover", err)
	}
	if len(sender.keys) != 0 {
		t.Errorf("keys = %d, want 0", len(sender.keys))
	}
	if len(rec.events) != 1 {
		t.Fatalf("events = %d, want 1", len(rec.events))
	}
	if rec.events[0].kind != "escalate" {
		t.Errorf("event kind = %q, want escalate", rec.events[0].kind)
	}
	if !strings.Contains(rec.events[0].line, "decider panicked") {
		t.Errorf("event line = %q, want 'decider panicked'", rec.events[0].line)
	}
	if len(notifier.notifies) != 1 {
		t.Errorf("notifies = %d, want 1", len(notifier.notifies))
	}
}

// TestExecutorEscalateNotifyFailure proves a failing Notify during an escalate
// keeps the escalate row and writes an escalate-failed row.
func TestExecutorEscalateNotifyFailure(t *testing.T) {
	rec := &fakeRecorder{}
	notifier := &fakeNotifier{fail: true}
	exec := newExec(rec, &fakePrompter{}, &fakeSender{}, notifier, decide.Chain{})

	action := watchdog.Action{Kind: "escalate", Task: "T-1", Pane: "w8:p5", Reason: "agent idle"}
	_ = exec.Execute(context.Background(), action)

	if len(rec.events) != 2 {
		t.Fatalf("events = %d, want 2 (escalate + escalate-failed)", len(rec.events))
	}
	if rec.events[0].kind != "escalate" {
		t.Errorf("first event kind = %q, want escalate", rec.events[0].kind)
	}
	if !strings.Contains(rec.events[0].line, "agent idle") {
		t.Errorf("first event line = %q, want reason", rec.events[0].line)
	}
	if rec.events[1].kind != "watchdog" {
		t.Errorf("failed event kind = %q, want watchdog", rec.events[1].kind)
	}
	if !strings.HasPrefix(rec.events[1].line, "escalate-failed T-1 w8:p5: ") {
		t.Errorf("failed event line = %q, want escalate-failed task pane", rec.events[1].line)
	}
	if !strings.Contains(rec.events[1].line, "notify failed") {
		t.Errorf("failed event line = %q, want the error text", rec.events[1].line)
	}
}

// TestExecutorForbiddenWordDialogNeverAnswered proves a dialog with the word
// push is only escalated: no key, one row.
func TestExecutorForbiddenWordDialogNeverAnswered(t *testing.T) {
	rec := &fakeRecorder{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	chain := decide.Chain{Deciders: []decide.Decider{decide.Rules{}, &fakeDecider{result: decide.Answer{Choice: "Yes", Source: "fake"}, answered: true}}}
	exec := newExec(rec, &fakePrompter{}, sender, notifier, chain)

	q := decide.Question{Kind: "action", Text: "Should I push the changes?", Options: []string{"Yes", "No"}, Reversible: true}
	action := watchdog.Action{Kind: "decide", Task: "T-1", Pane: "w8:p5", Question: &q}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	if len(sender.keys) != 0 {
		t.Errorf("keys = %d, want 0 for a forbidden-word dialog", len(sender.keys))
	}
	if len(rec.events) != 1 || rec.events[0].kind != "escalate" {
		t.Errorf("events = %+v, want exactly one escalate row", rec.events)
	}
}

// seatMap is a literal SeatSettings.
type seatMap map[string]string

func (m seatMap) Setting(key string) (string, bool, error) {
	v, ok := m[key]
	return v, ok, nil
}

// TestExecutorManagerNudgeReadsPaneAtNudgeTime: manager.pane changes between two
// ticks; the second nudge goes to the new pane, not the one read at start.
func TestExecutorManagerNudgeReadsPaneAtNudgeTime(t *testing.T) {
	prompter := &fakePrompter{}
	seats := seatMap{"manager.pane": "w1:p1", "architect.pane": "w1:p9"}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: &fakeRecorder{}, Seats: seats, Manager: "w1:p1"}
	action := watchdog.Action{Kind: "nudge", Task: "T-1", Text: "what next?"}

	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	seats["manager.pane"] = "w2:p2"
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if len(prompter.prompts) != 2 || prompter.prompts[0].pane != "w1:p1" || prompter.prompts[1].pane != "w2:p2" {
		t.Fatalf("prompts = %+v, want w1:p1 then w2:p2", prompter.prompts)
	}
	seats["manager.pane"] = ""
	if err := exec.Execute(context.Background(), action); err != nil || len(prompter.prompts) != 2 {
		t.Fatalf("empty manager.pane: err %v, prompts %d, want no nudge", err, len(prompter.prompts))
	}
}

// TestExecutorManagerNudgeRefusedForArchitectPane: manager.pane equal to
// architect.pane sends nothing, records nothing and warns once.
func TestExecutorManagerNudgeRefusedForArchitectPane(t *testing.T) {
	prompter := &fakePrompter{}
	recorder := &fakeRecorder{}
	var warnings []string
	exec := &Executor{
		Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: recorder,
		Seats: seatMap{"manager.pane": "w3:p3", "architect.pane": "w3:p3"},
		Warn:  func(s string) { warnings = append(warnings, s) },
	}
	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "nudge", Task: "T-1", Text: "what next?"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(prompter.prompts) != 0 {
		t.Fatalf("prompts = %+v, want none", prompter.prompts)
	}
	if len(recorder.events) != 0 {
		t.Fatalf("events = %+v, want none", recorder.events)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want one", warnings)
	}
}
