package loop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/decide"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// scriptedRunner is a herdr.Runner whose pane get reply depends on how many
// times it was asked: the dialog stays on the pane between ticks, as a real one
// does when the answer did not take. It answers pane read with the same tail
// and records every send-keys call.
type scriptedRunner struct {
	mu        sync.Mutex
	paneState string
	tail      string
	sends     [][]string
}

func (r *scriptedRunner) Run(_ context.Context, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case len(args) >= 2 && args[0] == "pane" && args[1] == "get":
		return r.paneState, nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "read":
		return r.tail, nil
	case len(args) >= 2 && args[0] == "agent" && args[1] == "send-keys":
		r.sends = append(r.sends, append([]string(nil), args[3:]...))
	}
	return "", nil
}

func (r *scriptedRunner) sent() [][]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]string(nil), r.sends...)
}

// failingReader hides a recorder's rows from the executor: the events table
// cannot be read, so the executor cannot know whether the dialog was already
// answered. It still records, so the escalation row is written.
type failingReader struct {
	*fakeRecorder
}

func (f failingReader) Events(string) ([]ledger.Event, error) {
	return nil, errors.New("events unreadable")
}

func (f failingReader) EventLines(string, string) ([]string, error) {
	return nil, errors.New("event lines unreadable")
}

func (f failingReader) LastEvent(string, string) (string, bool, error) {
	return "", false, errors.New("last event unreadable")
}

// endToEnd is the real observer, the real executor, the real sources over a
// temporary ledger, and a fake herdr.
type endToEnd struct {
	t      *testing.T
	l      *ledger.Ledger
	runner *scriptedRunner
	loop   *Loop
	exec   *Executor
	repo   string
}

// newEndToEnd builds one watchdog over a repository with one running run in
// pane p1 whose pane shows tail.
func newEndToEnd(t *testing.T, tail, worktree string, chain decide.Chain) *endToEnd {
	t.Helper()
	worktrees := ""
	if worktree != "" {
		worktrees = filepath.Dir(worktree)
	}
	repo := e2eRepo(t)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	task, err := l.NewTask("blocked dialog", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	runID, err := l.StartRun(task, "code-writer", "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}

	runner := &scriptedRunner{
		paneState: `{"result":{"pane":{"pane_id":"p1","agent_status":"blocked","agent":"claude"}}}`,
		tail:      tail,
	}
	client := herdr.New(runner)
	exec := &Executor{
		Prompter: client,
		Sender:   client,
		Notify:   client,
		Recorder: l,
		Chain:    chain,
		Manager:  "manager-pane",
	}
	// The real run source over the ledger, with the project's worktrees
	// directory: RunInfo.Worktree must come from there, not from the test.
	runs := ledgerRuns{l: l, worktrees: worktrees}
	infos, err := runs.RunningRuns()
	if err != nil {
		t.Fatalf("RunningRuns: %v", err)
	}
	if len(infos) != 1 || infos[0].RunID != runID {
		t.Fatalf("infos = %+v, want the running run", infos)
	}
	if worktree != "" && infos[0].Worktree != worktree {
		t.Fatalf("run worktree = %q, want %q", infos[0].Worktree, worktree)
	}
	if worktree == "" && infos[0].Worktree == "" {
		t.Fatalf("run worktree is empty, want the default worktrees_dir/<task>")
	}
	observer := NewObserver(runs, herdrPanes{c: client}, inboxReports{dir: filepath.Join(repo, ".anjir2", "inbox")}, ledgerTasks{l: l}, ledgerEvents{l: l}, managerPane{l: l, panes: herdrPanes{c: client}, key: testManagerKey}, SystemClock{}, 0).WithRoles("code-writer", "code-reviewer")
	return &endToEnd{
		t:      t,
		l:      l,
		runner: runner,
		exec:   exec,
		repo:   repo,
		loop:   &Loop{Observer: observer, Evaluate: watchdog.Evaluate, Executor: exec, Clock: SystemClock{}, Interval: time.Millisecond, StallAfter: 0},
	}
}

// e2eRepo returns a repository directory under the test temp dir with its
// .anjir2 directory, where the end-to-end ledger and inbox live.
func e2eRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

// tick runs one full loop tick: observe, evaluate, execute.
func (e *endToEnd) tick() {
	e.t.Helper()
	if err := e.loop.Tick(context.Background()); err != nil {
		e.t.Fatalf("tick: %v", err)
	}
}

// rows returns the task's events.
func (e *endToEnd) rows() []ledger.Event {
	e.t.Helper()
	events, err := e.l.Events("T-1")
	if err != nil {
		e.t.Fatalf("events: %v", err)
	}
	return events
}

// TestTwoTicksAnswerADialogOnce proves the pm point 7 end to end: a dialog
// answered once is never answered twice. The first tick sends exactly one key
// (Enter for the folder-trust dialog); the second tick sees the same dialog and
// escalates without another key.
func TestTwoTicksAnswerADialogOnce(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "T-1")
	e := newEndToEnd(t, "Do you trust the files in this folder?\n"+worktree+"\n", worktree, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
	e.tick()
	if got := e.runner.sent(); len(got) != 1 || len(got[0]) != 1 || got[0][0] != "Enter" {
		t.Fatalf("keys after the first tick = %v, want exactly Enter", got)
	}
	e.tick()
	if got := e.runner.sent(); len(got) != 1 {
		t.Fatalf("keys after the second tick = %v, want still Enter only", got)
	}
	events := e.rows()
	decides, escalates := 0, 0
	for _, ev := range events {
		switch {
		case strings.HasPrefix(ev.Line, "decide "):
			decides++
		case ev.Kind == "escalate" && strings.Contains(ev.Line, "dialog still present after the answer"):
			escalates++
		}
	}
	if decides != 1 {
		t.Fatalf("decide rows = %d, want 1", decides)
	}
	if escalates != 1 {
		t.Fatalf("escalates about the dialog = %d, want 1", escalates)
	}
}

// TestADifferentDialogIsAnswered proves the fingerprint separates dialogs: a
// different dialog on the next tick gets its own key.
func TestADifferentDialogIsAnswered(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "T-1")
	e := newEndToEnd(t, "Do you trust the files in this folder?\n"+worktree+"\n", worktree, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
	e.tick()
	if got := e.runner.sent(); len(got) != 1 {
		t.Fatalf("keys after the first tick = %v, want one", got)
	}
	e.runner.mu.Lock()
	e.runner.tail = "Do you trust the authors of the files in this folder?\n" + worktree + "\n"
	e.runner.mu.Unlock()
	e.tick()
	if got := e.runner.sent(); len(got) != 2 {
		t.Fatalf("keys after the second tick = %v, want a second key for the new dialog", got)
	}
}

// TestExecutorEscalatesWhenItCannotReadTheHistory proves the fail-closed rule:
// when the executor cannot read the task's rows it cannot know whether the
// dialog was already answered, so it escalates and sends no key.
func TestExecutorEscalatesWhenItCannotReadTheHistory(t *testing.T) {
	rec := failingReader{fakeRecorder: &fakeRecorder{}}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	exec := &Executor{
		Prompter: &fakePrompter{},
		Sender:   sender,
		Notify:   notifier,
		Recorder: rec,
		Chain:    typedDialogChain("Yes"),
		Manager:  "manager-pane",
	}
	q := decide.Question{Kind: "choice", Text: "Continue?", Options: []string{"Yes", "No"}, Reversible: true}
	err := exec.Execute(context.Background(), watchdog.Action{Kind: "decide", Task: "T-1", Pane: "p1", RunID: 1, Question: &q})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(sender.keys) != 0 {
		t.Fatalf("keys = %v, want none when the history cannot be read", sender.keys)
	}
	if len(notifier.notifies) != 1 {
		t.Fatalf("notifies = %v, want one escalation to the manager", notifier.notifies)
	}
	if !strings.Contains(notifier.notifies[0].text, "cannot read decide history") {
		t.Fatalf("notify = %q, want the unreadable history named", notifier.notifies[0].text)
	}
}

// typedDialogChain answers every dialog with choice and a typed probability,
// so the chain accepts it on a question the observer did not mark reversible.
func typedDialogChain(choice string) decide.Chain {
	p := 1.0
	return decide.Chain{Deciders: []decide.Decider{&fakeDecider{
		result:   decide.Answer{Choice: choice, Source: "fake", Probability: &p},
		answered: true,
	}}}
}

// failingReaderIsStillARecorder is the compile-time proof that EventRecorder
// includes the reader: a recorder without Events cannot fill the field.
var _ EventRecorder = failingReader{}

// TestDryRunRowIsListedWithoutItsMarker proves a dry-run decide row is written
// with the internal marker (so the live dedupe can tell it apart) and that the
// decision listing the end summary prints carries no marker at all.
func TestDryRunRowIsListedWithoutItsMarker(t *testing.T) {
	worktree := filepath.Join(t.TempDir(), "T-1")
	e := newEndToEnd(t, "Do you trust the files in this folder?\n"+worktree+"\n", worktree, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
	e.exec.DryRun = true
	e.tick()
	if got := e.runner.sent(); len(got) != 0 {
		t.Fatalf("keys in dry-run = %v, want none", got)
	}
	var decideRow string
	for _, ev := range e.rows() {
		if strings.HasPrefix(ev.Line, "decide ") {
			decideRow = ev.Line
		}
	}
	if !strings.HasSuffix(decideRow, watchdog.DryRunMarker) {
		t.Fatalf("decide row = %q, want the dry-run marker", decideRow)
	}
	listed := watchdog.DecisionLines(e.rows())
	if len(listed) != 1 {
		t.Fatalf("listed decisions = %v, want the dry-run row", listed)
	}
	if strings.Contains(listed[0], watchdog.DryRunMarker) || strings.Contains(listed[0], "[fp:") {
		t.Fatalf("listed line = %q, want no markers", listed[0])
	}
}

// trustScreenOf is Claude Code's trust screen in a linked worktree, with the
// cursor on the no or on the yes.
func trustScreenOf(repo, worktree string, onYes bool) string {
	menu := " ❯ No, exit\n   Yes, I trust this repository\n"
	if onYes {
		menu = "   No, exit\n ❯ Yes, I trust this repository\n"
	}
	return "$ claude\n Trust this repository?\n\n " + repo + "\n Opened from " + worktree +
		"\n\n Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions\n\n" +
		menu + "\n enter to confirm · esc to cancel\n"
}

// folderOf turns a repository trust screen into the folder one, which names only
// the worktree.
func folderOf(screen string) string {
	from := strings.Index(screen, " Trust this repository?")
	opened := strings.Index(screen, " Opened from ")
	return screen[:from] + " Trust this folder?\n\n " + screen[opened+len(" Opened from "):]
}

// TestTrustScreenIsAccepted: two keys take two ticks, and only a screen
// TrustMenu accepts gets a key.
func TestTrustScreenIsAccepted(t *testing.T) {
	for _, tc := range []struct {
		name      string
		moves     bool                // the cursor follows "down"
		other     bool                // the screen names another repository
		edit      func(string) string // changes the screen
		dryRun    bool
		keys      string
		decides   int
		escalates int
	}{
		{name: "accepted", moves: true, keys: "[[down] [Enter]]", decides: 2},
		{name: "the cursor did not move", keys: "[[down]]", decides: 1, escalates: 1},
		{name: "another repository", moves: true, other: true, keys: "[]", escalates: 1},
		{name: "dry run", dryRun: true, keys: "[]", decides: 1, escalates: 1},
		{name: "folder screen with text after it", edit: func(s string) string { return folderOf(s) + "$ ls\n" }, keys: "[]", escalates: 1},
		{name: "folder screen without a cursor", edit: func(s string) string { return strings.Replace(folderOf(s), "❯", " ", 1) }, keys: "[]", escalates: 1},
		{name: "a footer with 400 more characters", moves: true, edit: func(s string) string {
			return strings.Replace(s, "esc to cancel", "esc to cancel "+strings.Repeat("x", 400), 1)
		}, keys: "[[down] [Enter]]", decides: 2},
		{name: "a footer with only the required words", moves: true, edit: func(s string) string {
			return strings.Replace(s, "enter to confirm · esc to cancel", "enter to confirm", 1)
		}, keys: "[[down] [Enter]]", decides: 2},
		{name: "a footer with a short suffix", moves: true, edit: func(s string) string {
			return strings.Replace(s, "enter to confirm · esc to cancel", "enter to confirm · press y", 1)
		}, keys: "[[down] [Enter]]", decides: 2},
		{name: "a yes option padded with unicode spaces", moves: true, edit: func(s string) string {
			return strings.Replace(s, "Yes, I trust this repository", "Yes, I trust this repository"+strings.Repeat("\u00a0", 500), 1)
		}, keys: "[[down] [Enter]]", decides: 2},
		{name: "the worktree path with a trailing space", edit: func(s string) string {
			i := strings.Index(s, " Opened from ")
			j := strings.IndexByte(s[i:], '\n')
			return s[:i+j] + " " + s[i+j:]
		}, keys: "[]", escalates: 1},
		{name: "the no label changed to cancel", edit: func(s string) string { return strings.Replace(folderOf(s), "No, exit", "Cancel", 1) }, keys: "[]", escalates: 1},
		{name: "a changed trust screen", edit: func(s string) string {
			return strings.NewReplacer("Trust this folder?", "Do you trust this folder?", "No, exit", "Cancel", "Yes, I trust this repository", "Trust it", "enter to confirm", "return to choose").Replace(folderOf(s))
		}, keys: "[]", escalates: 1},
		{name: "a yes label with 400 more characters", edit: func(s string) string {
			return strings.Replace(s, "Yes, I trust this repository", "Yes, I trust this repository "+strings.Repeat("x", 400), 1)
		}, keys: "[]", escalates: 1},
		{name: "the explanation replaced by another option", edit: func(s string) string {
			return strings.Replace(s, " Files here can run code without asking. Learn more: https://code.claude.com/docs/en/permissions", " Open another folder", 1)
		}, keys: "[]", escalates: 1},
		{name: "a repository screen with the folder yes label", edit: func(s string) string {
			return strings.Replace(s, "Yes, I trust this repository", "Yes, I trust this folder", 1)
		}, keys: "[]", escalates: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			worktree := filepath.Join(t.TempDir(), "T-1")
			e := newEndToEnd(t, "", worktree, decide.Chain{Deciders: []decide.Decider{decide.Rules{}}})
			e.exec.DryRun = tc.dryRun
			e.loop.Observer.(*Observer).WithRepo(e.repo)
			named := e.repo
			if tc.other {
				named = "/src/other"
			}
			e.runner.tail = trustScreenOf(named, worktree, false)
			if tc.edit != nil {
				e.runner.tail = tc.edit(e.runner.tail)
			}
			e.tick()
			if tc.moves {
				e.runner.tail = trustScreenOf(named, worktree, true)
			}
			e.tick()
			if got := fmt.Sprint(e.runner.sent()); got != tc.keys {
				t.Errorf("keys = %s, want %s", got, tc.keys)
			}
			decides, escalates := 0, 0
			for _, ev := range e.rows() {
				if ev.Kind == "escalate" {
					escalates++
				}
				if strings.HasPrefix(ev.Line, "decide ") {
					decides++
				}
			}
			if decides != tc.decides || escalates != tc.escalates {
				t.Errorf("%d decide and %d escalate rows, want %d and %d: %+v", decides, escalates, tc.decides, tc.escalates, e.rows())
			}
		})
	}
}
