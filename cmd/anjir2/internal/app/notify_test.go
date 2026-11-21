package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// doneTask is a landed task with a fixed duration, for golden lines.
func doneTask(id, title, tier string) ledger.Task {
	return ledger.Task{
		ID:         id,
		Title:      title,
		Tier:       tier,
		Status:     "done",
		CreatedAt:  "2026-11-10T09:00:00Z",
		FinishedAt: sql.NullString{String: "2026-11-10T09:06:19Z", Valid: true},
	}
}

func TestNotificationDoneLine(t *testing.T) {
	task := doneTask("T-3", "Fix the parse bug", "reviewed")
	want := "anjir2: T-3 done (reviewed, 6m19s): Fix the parse bug. Details: anjir2 show T-3"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationDoneDefaultsToOneShot(t *testing.T) {
	task := doneTask("T-4", "Plain", "")
	want := "anjir2: T-4 done (one-shot, 6m19s): Plain. Details: anjir2 show T-4"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationStoppedLine(t *testing.T) {
	task := ledger.Task{ID: "T-5", Title: "Blocked", Status: "stopped"}
	events := []ledger.Event{
		{Kind: "watchdog", Line: "idle for 10m"},
		{Kind: "escalate", Line: "the test command still fails after one fix"},
	}
	want := "anjir2: T-5 stopped: the test command still fails after one fix. It needs a decision: anjir2 show T-5"
	if got := notification(task, events); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationStoppedCutsTheEscalateLine(t *testing.T) {
	long := strings.Repeat("x", 200)
	task := ledger.Task{ID: "T-6", Status: "stopped"}
	got := notification(task, []ledger.Event{{Kind: "escalate", Line: long}})
	want := "anjir2: T-6 stopped: " + strings.Repeat("x", 160) + ". It needs a decision: anjir2 show T-6"
	if got != want {
		t.Fatalf("notification = %q, want the escalate line cut to 160 runes", got)
	}
}

func TestNotificationStoppedWithoutEscalateLine(t *testing.T) {
	task := ledger.Task{ID: "T-7", Status: "stopped"}
	want := "anjir2: T-7 stopped: no reason recorded. It needs a decision: anjir2 show T-7"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationTitleIsOneLineAndCut(t *testing.T) {
	long := "line one\nline two " + strings.Repeat("z", 100)
	got := notification(doneTask("T-8", long, "one-shot"), nil)
	title := strings.TrimPrefix(got, "anjir2: T-8 done (one-shot, 6m19s): ")
	title, _, _ = strings.Cut(title, ". Details:")
	if strings.ContainsAny(title, "\r\n") {
		t.Fatalf("title %q has a line break", title)
	}
	if runes := []rune(title); len(runes) != 80 {
		t.Fatalf("title has %d runes, want 80: %q", len(runes), title)
	}
	if !strings.HasPrefix(title, "line one line two ") {
		t.Fatalf("title = %q, want the line break replaced by a space", title)
	}
}

func TestNotificationOtherStatusHasNoLine(t *testing.T) {
	for _, status := range []string{"open", "working", "review", "closed", ""} {
		if got := notification(ledger.Task{ID: "T-9", Status: status}, nil); got != "" {
			t.Errorf("status %q produced %q, want no line", status, got)
		}
	}
}

// notifyRepo returns a fresh git repository for the owner check. It sets no
// environment, so a test's own HERDR_PANE_ID is the one it sees.
func notifyRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

// notifyFixture is an App wired to a recording herdr fake, plus a ledger with
// one task in the given status.
func notifyFixture(t *testing.T, status string, opts Opts) (*App, *boardFake, *ledger.Ledger, string) {
	t.Helper()
	f := &boardFake{repo: notifyRepo(t), paneExists: true}
	var stderr bytes.Buffer
	opts.Herdr = f
	if opts.Stderr == nil {
		opts.Stderr = &stderr
	}
	a := New(opts)
	l := boardTestLedger(t)
	id, err := l.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return a, f, l, id
}

func TestNotifyResultSendsTheDoneLineToTheManager(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "done", Opts{})
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.prompts) != 1 {
		t.Fatalf("prompts = %v, want exactly one", f.prompts)
	}
	if f.prompts[0][0] != "w8:pA" {
		t.Errorf("prompt pane = %q, want w8:pA", f.prompts[0][0])
	}
	if !strings.HasPrefix(f.prompts[0][1], "anjir2: "+id+" done (reviewed, ") {
		t.Errorf("prompt text = %q, want the done line", f.prompts[0][1])
	}
	if !strings.HasSuffix(f.prompts[0][1], ". Details: anjir2 show "+id) {
		t.Errorf("prompt text = %q, want the show hint", f.prompts[0][1])
	}
}

func TestNotifyResultSendsTheStoppedLineToTheManager(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "stopped", Opts{})
	if err := l.AddEvent(id, "escalate", "reviewer blocked the change"); err != nil {
		t.Fatal(err)
	}
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	want := "anjir2: " + id + " stopped: reviewer blocked the change. It needs a decision: anjir2 show " + id
	if len(f.prompts) != 1 || f.prompts[0][1] != want {
		t.Fatalf("prompts = %v, want %q", f.prompts, want)
	}
}

func TestNotifyResultNoNotifyFlag(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "done", Opts{NoNotify: true})
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none with --no-notify", f.calls)
	}
}

func TestNotifyResultNotInsideHerdr(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	a, f, l, id := notifyFixture(t, "done", Opts{})
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none outside herdr", f.calls)
	}
}

func TestNotifyResultNeverNotifiesTheBoardPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pB")
	a, f, l, id := notifyFixture(t, "done", Opts{})
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none when the manager pane is the board", f.calls)
	}
}

func TestNotifyResultIgnoresAnError(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var stderr bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{Stderr: &stderr})
	f.promptErr = errors.New("agent_not_found: no agent in the pane")
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.prompts) != 1 {
		t.Fatalf("prompts = %v, want the attempt to still happen", f.prompts)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want a notify error ignored silently", stderr.String())
	}
}

func TestNotifyResultSkipsAnUnfinishedTask(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "working", Opts{})
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none for a working task", f.calls)
	}
}

// TestNotifyResultSurvivesACancelledRunContext: SIGINT or SIGTERM cancels the
// run context, but the manager still has to be told the task stopped. The
// notification must use a context independent of the run's cancellation.
func TestNotifyResultSurvivesACancelledRunContext(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "stopped", Opts{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	a.notifyResult(ctx, a.herdrClient(f.repo), l, id)

	if len(f.prompts) != 1 {
		t.Fatalf("prompts = %v, want the stop line to reach the manager after a cancel", f.prompts)
	}
	if !strings.HasPrefix(f.prompts[0][1], "anjir2: "+id+" stopped: ") {
		t.Errorf("prompt text = %q, want the stopped line", f.prompts[0][1])
	}
}

// TestNotificationStoppedFlattensAMultilineEscalate: a git or herdr error can
// carry line breaks; the notification is one line, so they become spaces
// before the text is cut.
func TestNotificationStoppedFlattensAMultilineEscalate(t *testing.T) {
	line := "git merge failed:\n  CONFLICT (content): Merge conflict in a.go\r\n  fix it"
	got := notification(ledger.Task{ID: "T-10", Status: "stopped"}, []ledger.Event{{Kind: "escalate", Line: line}})
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("notification %q has a line break", got)
	}
	want := "anjir2: T-10 stopped: git merge failed:   CONFLICT (content): Merge conflict in a.go   fix it. It needs a decision: anjir2 show T-10"
	if got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

// TestNotificationStoppedFlattensBeforeCutting: a multi-line reason longer
// than the cut is still one line and still cut to notifyEscalateRunes.
func TestNotificationStoppedFlattensBeforeCutting(t *testing.T) {
	line := strings.Repeat("a\n", 120)
	got := notification(ledger.Task{ID: "T-11", Status: "stopped"}, []ledger.Event{{Kind: "escalate", Line: line}})
	if strings.ContainsAny(got, "\r\n") {
		t.Fatalf("notification %q has a line break", got)
	}
	reason := strings.TrimPrefix(got, "anjir2: T-11 stopped: ")
	reason, _, _ = strings.Cut(reason, ". It needs a decision:")
	if runes := []rune(reason); len(runes) != 160 {
		t.Fatalf("reason has %d runes, want 160", len(runes))
	}
}

// TestNotificationStoppedStripsTheRowMarkers proves the manager pane reads the
// escalate line a person wrote, without the internal [run:...] and [dry-run]
// markers the row carries.
func TestNotificationStoppedStripsTheRowMarkers(t *testing.T) {
	task := ledger.Task{ID: "T-8", Status: "stopped"}
	events := []ledger.Event{{Kind: "escalate", Line: "T-8 p1: no output for 20m [run:7] [dry-run]"}}
	want := "anjir2: T-8 stopped: T-8 p1: no output for 20m. It needs a decision: anjir2 show T-8"
	if got := notification(task, events); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationSpecLineNamesTheTicketCount(t *testing.T) {
	task := doneTask("T-12", "Build the thing", "spec")
	events := []ledger.Event{
		{Kind: "tier", Line: "multi-session build"},
		{Kind: "dispatch", Line: "plan: 3 tickets: a, b, c"},
		{Kind: "dispatch", Line: "child a -> T-13 (one-shot)"},
	}
	want := "anjir2: T-12 done (spec, 3 tickets): Build the thing. Details: anjir2 show T-12"
	if got := notification(task, events); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationSpecWithoutAPlanFallsBackToTheDuration(t *testing.T) {
	task := doneTask("T-14", "Build the thing", "spec")
	want := "anjir2: T-14 done (spec, 6m19s): Build the thing. Details: anjir2 show T-14"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationReadyLine(t *testing.T) {
	task := ledger.Task{ID: "T-10", Title: "Fix the parse bug", Tier: "reviewed", Status: "ready", Branch: "anjir2/T-10"}
	want := "anjir2: T-10 ready (reviewed): Fix the parse bug. The apply stage comes with LANDMODE L4a2; the work is kept on branch anjir2/T-10: anjir2 show T-10"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationReadyDefaultsToOneShot(t *testing.T) {
	task := ledger.Task{ID: "T-11", Title: "Plain", Status: "ready", Branch: "b"}
	want := "anjir2: T-11 ready (one-shot): Plain. The apply stage comes with LANDMODE L4a2; the work is kept on branch b: anjir2 show T-11"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationReadyCutsTheTitle(t *testing.T) {
	task := ledger.Task{ID: "T-12", Title: strings.Repeat("z", 100), Status: "ready", Branch: "b"}
	got := notification(task, nil)
	if !strings.HasPrefix(got, "anjir2: T-12 ready (one-shot): ") {
		t.Fatalf("notification = %q, want the ready prefix", got)
	}
	title := strings.TrimPrefix(got, "anjir2: T-12 ready (one-shot): ")
	title, _, _ = strings.Cut(title, ". The apply stage")
	if runes := []rune(title); len(runes) != 80 {
		t.Fatalf("title has %d runes, want 80", len(runes))
	}
}

func TestNotificationSpecDoneNamesReadyChildren(t *testing.T) {
	task := ledger.Task{ID: "T-13", Title: "Build it", Tier: flow.TierSpec, Status: "done"}
	events := []ledger.Event{
		{Kind: "dispatch", Line: "plan: 2 tickets: a, b"},
		{Kind: "report", Line: "child a T-2 ready"},
	}
	want := "anjir2: T-13 done (spec, 2 tickets): Build it. Details: anjir2 show T-13; child T-2 is ready to apply"
	if got := notification(task, events); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}
