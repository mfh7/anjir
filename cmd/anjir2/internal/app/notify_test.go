package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

// managerPaneLedger opens the ledger of repo and names pane as its manager
// pane, so the client's seat queue applies to pane and a queued row for it
// shows in that ledger.
func managerPaneLedger(t *testing.T, repo, pane string) *ledger.Ledger {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	if err := l.SetSetting(managerPaneKey, pane); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestNotifyResultPrintsForAShellPane checks that with ResultOut set, herdr
// reporting no agent in the run's own pane and that pane being manager.pane,
// the whole result line is printed with one newline, no prompt is sent and no
// queued row is left for the pane.
func TestNotifyResultPrintsForAShellPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var out bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out})
	repoLedger := managerPaneLedger(t, f.repo, "w8:pA")
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if len(f.prompts) != 0 {
		t.Fatalf("prompts = %v, want none for a shell pane", f.prompts)
	}
	if got, want := out.String(), notification(task, nil)+"\n"; got != want {
		t.Fatalf("printed %q, want the done line and one newline: %q", got, want)
	}
	if n, err := repoLedger.PendingPaneCount("w8:pA"); err != nil || n != 0 {
		t.Fatalf("queued rows for w8:pA = %d, %v; want none for a shell pane", n, err)
	}
}

// TestNotifyResultWithoutResultOutPromptsAShellPane checks that a nil ResultOut
// keeps today's path exactly: herdr reporting no agent in the pane changes
// nothing, so the line still goes out as an agent prompt, as it always has.
func TestNotifyResultWithoutResultOutPromptsAShellPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a, f, l, id := notifyFixture(t, "done", Opts{})
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if want := notification(task, nil); len(f.prompts) != 1 || f.prompts[0] != [2]string{"w8:pA", want} {
		t.Fatalf("prompts = %v, want one prompt to w8:pA with %q: without ResultOut a shell pane keeps the agent prompt", f.prompts, want)
	}
}

// TestNotifyResultPromptsAnAgentPane checks that an agent pane (Claude here)
// gets the prompt, the exact result line, even with ResultOut set, and that
// nothing is printed.
func TestNotifyResultPromptsAnAgentPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var out bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out})
	f.agent = "claude"
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if want := notification(task, nil); len(f.prompts) != 1 || f.prompts[0] != [2]string{"w8:pA", want} {
		t.Fatalf("prompts = %v, want one prompt to w8:pA with %q", f.prompts, want)
	}
	if out.Len() != 0 {
		t.Fatalf("printed %q, want nothing for an agent pane", out.String())
	}
}

// TestNotifyResultKeepsTheExistingPathWhenThePaneCannotBeRead checks that a
// failing pane read proves nothing, so nothing is printed and the send goes
// the existing way: the owner check refuses a pane it cannot read, so there is
// no prompt and one pane owner line on stderr, the same as without ResultOut.
func TestNotifyResultKeepsTheExistingPathWhenThePaneCannotBeRead(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var out, stderr bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out, Stderr: &stderr})
	f.paneGetErr = errors.New("herdr: server not running")
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if out.Len() != 0 {
		t.Fatalf("printed %q, want nothing when the pane read fails", out.String())
	}
	if len(f.prompts) != 0 {
		t.Fatalf("prompts = %v, want none: the owner check refuses an unreadable pane", f.prompts)
	}
	if !strings.Contains(stderr.String(), "pane owner") {
		t.Fatalf("stderr = %q, want the pane owner refusal of the existing path", stderr.String())
	}
}

// noGitInTheOwnerCheck makes the owner check treat every directory as its own
// main worktree for the rest of the test. The notification spends its budget on
// two git processes otherwise, and a loaded machine can eat all of it between
// the probe and the prompt, which is no failure of the probe.
func noGitInTheOwnerCheck(t *testing.T) {
	t.Helper()
	saved := mainWorktree
	mainWorktree = func(dir string) (string, error) { return dir, nil }
	t.Cleanup(func() { mainWorktree = saved })
}

// TestNotifyResultProbeHasItsOwnBudget checks that a pane get that hangs makes
// the probe give up within its short budget: nothing is printed, and the
// prompt still runs under a live context. The fake refuses an agent prompt
// whose context has ended, so a recorded prompt proves a live one.
//
// A loaded machine freezes a test process now and then, longer than the 10 s
// notification budget (one attempt in forty here took 15 s). A freeze between
// the probe and the prompt leaves the probe's own verdict right and the prompt
// refused; that is the machine, not the code under test, so the scenario runs a
// second time then. Every other verdict is final.
func TestNotifyResultProbeHasItsOwnBudget(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	noGitInTheOwnerCheck(t)
	for attempt := 1; attempt <= 2; attempt++ {
		var out bytes.Buffer
		a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out})
		f.paneGetStall = 1
		a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

		if f.paneGetWait > 0 && f.paneGetWait <= notifyProbeTimeout && out.Len() == 0 &&
			len(f.prompts) == 1 && f.prompts[0][0] == "w8:pA" {
			return
		}
		if attempt == 2 {
			t.Fatalf("the stalled pane get saw a budget of %v, want more than 0 and at most the probe budget %v; printed %q, prompts %v: want nothing printed and one prompt to w8:pA under a live context", f.paneGetWait, notifyProbeTimeout, out.String(), f.prompts)
		}
	}
}

// TestNotifyResultPrintsAnOutsideStop checks that the line printed for a
// shell pane after an outside stop is exactly what outsideStopText gives for
// the task: the stop line with its next step. No prompt is sent.
func TestNotifyResultPrintsAnOutsideStop(t *testing.T) {
	repo, id, _, l, f, _ := continueNotifySetup(t, "true", "tested", false)
	t.Setenv("HERDR_PANE_ID", "w8:pM")
	var out bytes.Buffer
	a := New(Opts{Herdr: f, ResultOut: &out})
	a.notifyResultIn(context.Background(), a.herdrClient(repo), l, repo, id)

	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	want := a.outsideStopText(context.Background(), l, repo, id, notification(task, events)) + "\n"
	if got := out.String(); got != want {
		t.Fatalf("printed %q, want the outside stop line %q", got, want)
	}
	if len(f.prompts) != 0 {
		t.Fatalf("prompts = %v, want none for a shell pane", f.prompts)
	}
}

// TestNotifyResultBoardPaneStaysSilentWithResultOut checks that the board
// pane gets nothing, printed or prompted, with ResultOut set.
func TestNotifyResultBoardPaneStaysSilentWithResultOut(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pB")
	var out bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out})
	if err := l.SetSetting(boardPaneKey, "w8:pB"); err != nil {
		t.Fatal(err)
	}
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 || out.Len() != 0 {
		t.Fatalf("calls = %v, printed %q, want nothing for the board pane", f.calls, out.String())
	}
}

// TestNotifyResultNoNotifyPrintsNothing checks that --no-notify silences the
// printed line too.
func TestNotifyResultNoNotifyPrintsNothing(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var out bytes.Buffer
	a, f, l, id := notifyFixture(t, "done", Opts{ResultOut: &out, NoNotify: true})
	a.notifyResult(context.Background(), a.herdrClient(f.repo), l, id)

	if len(f.calls) != 0 || out.Len() != 0 {
		t.Fatalf("calls = %v, printed %q, want nothing with --no-notify", f.calls, out.String())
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
	want := "anjir2: T-10 ready (reviewed): Fix the parse bug. It applies on a clean main checkout: anjir2 continue T-10"
	if got := notification(task, nil); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}
}

func TestNotificationReadyDefaultsToOneShot(t *testing.T) {
	task := ledger.Task{ID: "T-11", Title: "Plain", Status: "ready", Branch: "b"}
	want := "anjir2: T-11 ready (one-shot): Plain. It applies on a clean main checkout: anjir2 continue T-11"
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
	title, _, _ = strings.Cut(title, ". It applies")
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

func TestNotificationSpecDoneNamesHeldChild(t *testing.T) {
	task := ledger.Task{ID: "T-13", Title: "Build it", Tier: flow.TierSpec, Status: "done"}
	events := []ledger.Event{
		{Kind: "dispatch", Line: "plan: 2 tickets: a, b"},
		{Kind: "report", Line: "child a T-2 held"},
	}
	want := "anjir2: T-13 done (spec, 2 tickets): Build it. Details: anjir2 show T-13; child T-2 is held; anjir2 continue T-2 lands it"
	if got := notification(task, events); got != want {
		t.Fatalf("notification = %q, want %q", got, want)
	}

	mixed := []ledger.Event{
		{Kind: "dispatch", Line: "plan: 3 tickets: a, b, c"},
		{Kind: "report", Line: "child a T-2 ready"},
		{Kind: "report", Line: "child b T-3 held"},
		{Kind: "report", Line: "child c T-4 ready"},
	}
	wantMixed := "anjir2: T-13 done (spec, 3 tickets): Build it. Details: anjir2 show T-13; child T-2 is ready to apply,child T-3 is held; anjir2 continue T-3 lands it,child T-4 is ready to apply"
	if got := notification(task, mixed); got != wantMixed {
		t.Fatalf("notification = %q, want %q", got, wantMixed)
	}
}

// TestNotificationHeldReadyLine: a held ready task gets the held manager notice.
func TestNotificationHeldReadyLine(t *testing.T) {
	cases := []struct {
		task ledger.Task
		want string
	}{
		{ledger.Task{ID: "T-10", Title: "Fix the parse bug", Tier: "reviewed", Status: "ready"}, "anjir2: T-10 ready (reviewed): Fix the parse bug. It is held: anjir2 continue T-10 lands it as a squash commit"},
		{ledger.Task{ID: "T-11", Title: "Plain", Status: "ready"}, "anjir2: T-11 ready (one-shot): Plain. It is held: anjir2 continue T-11 lands it as a squash commit"},
	}
	events := []ledger.Event{{Kind: "merge", Line: "ready: held sha-1, continue lands it as a squash commit"}}
	for _, tc := range cases {
		if got := notification(tc.task, events); got != tc.want {
			t.Fatalf("notification = %q, want %q", got, tc.want)
		}
	}
}
