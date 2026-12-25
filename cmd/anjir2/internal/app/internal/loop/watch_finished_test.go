package loop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// finClock is a clock the test moves by hand.
type finClock struct{ now time.Time }

func (c *finClock) Now() time.Time { return c.now }

// finManager is a manager pane that is always idle, so row (f) can act.
type finManager struct{}

func (finManager) State(context.Context) (PaneState, bool, error) {
	return PaneState{Exists: true, HasAgent: true, Status: "idle"}, true, nil
}

// Pane has no manager pane id, so the screen is never read and row (f) waits
// the 60 s of managerFinishedWait.
func (finManager) Pane() (string, bool, error) { return "", false, nil }

// finNewTask creates a task and sets its status, so a test can build the
// ledger it needs. It returns the task id.
func finNewTask(t *testing.T, l *ledger.Ledger, status string) string {
	t.Helper()
	id, err := l.NewTask("t", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if status != "open" {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatalf("SetStatus %s %s: %v", id, status, err)
		}
	}
	return id
}

// newestID is the id of the newest finished task.
func newestID(s ledgerTasks) (string, error) {
	f, err := s.Finished()
	return f.Newest.ID, err
}

// TestLedgerTasksNewestFinished checks which statuses count as finished and
// that the newest is by finish time, with the number on a tie: T-100 is newer
// than T-99.
func TestLedgerTasksNewestFinished(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	tasks := ledgerTasks{l: l}

	if got, err := tasks.Finished(); err != nil || got.Newest.ID != "" {
		t.Fatalf("empty ledger: Finished = %+v, %v; want none", got, err)
	}

	// T-1 done, T-2 working, T-3 review, T-4 open, T-5 stopped, T-6 closed.
	finNewTask(t, l, "done")
	finNewTask(t, l, "working")
	finNewTask(t, l, "review")
	finNewTask(t, l, "open")
	finNewTask(t, l, "stopped")
	finNewTask(t, l, "closed")
	if got, _ := newestID(tasks); got != "T-6" {
		t.Fatalf("newest = %q, want T-6 (closed counts)", got)
	}
	if err := l.SetStatus("T-6", "working"); err != nil {
		t.Fatal(err)
	}
	if got, _ := newestID(tasks); got != "T-5" {
		t.Fatalf("newest = %q, want T-5 (stopped counts, working does not)", got)
	}
	if err := l.SetStatus("T-5", "review"); err != nil {
		t.Fatal(err)
	}
	if got, _ := newestID(tasks); got != "T-1" {
		t.Fatalf("newest = %q, want T-1 (done counts)", got)
	}

	// Fill the ledger to T-100. T-99 done and T-100 done: T-100 is newest. A
	// string comparison would pick T-99, so this proves the numeric compare.
	for i := 7; i <= 100; i++ {
		finNewTask(t, l, "open")
	}
	if err := l.SetStatus("T-99", "done"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus("T-100", "done"); err != nil {
		t.Fatal(err)
	}
	if got, _ := newestID(tasks); got != "T-100" {
		t.Fatalf("newest = %q, want T-100 (numeric, not string)", got)
	}
	if err := l.SetStatus("T-100", "open"); err != nil {
		t.Fatal(err)
	}
	if got, _ := newestID(tasks); got != "T-99" {
		t.Fatalf("newest = %q, want T-99", got)
	}
}

// TestLedgerTasksNudgedAfter reads the manager.nudged-after setting: empty when
// unset, the stored id once written.
func TestLedgerTasksNudgedAfter(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	tasks := ledgerTasks{l: l}

	if got, err := tasks.NudgedAfter(); err != nil || got != "" {
		t.Fatalf("unset: NudgedAfter = %q, %v; want \"\"", got, err)
	}
	if err := l.SetSetting(managerNudgedAfterKey, "T-5"); err != nil {
		t.Fatal(err)
	}
	if got, _ := tasks.NudgedAfter(); got != "T-5" {
		t.Fatalf("NudgedAfter = %q, want T-5", got)
	}
}

// fakeSettings records the settings the executor stores.
type fakeSettings struct {
	values map[string]string
	fail   bool
}

func (f *fakeSettings) SetSetting(key, value string) error {
	if f.fail {
		return fmt.Errorf("set setting failed")
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[key] = value
	return nil
}

// finishedNudge is the manager nudge the watchdog emits after finished task id.
func finishedNudge(id string) watchdog.Action {
	return watchdog.Action{
		Kind:       "nudge",
		Text:       "what next? (" + id + " finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)",
		Reason:     "manager idle with no open task after " + id,
		FinishedID: id,
	}
}

// TestFinishedNudgeStoresKeyAfterSend: a carried-out nudge stores the id.
func TestFinishedNudgeStoresKeyAfterSend(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	prompter := &fakePrompter{}
	settings := &fakeSettings{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Settings: settings, Manager: "mgr"}

	if err := exec.Execute(context.Background(), finishedNudge("T-5")); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(prompter.prompts) != 1 || prompter.prompts[0].pane != "mgr" {
		t.Fatalf("prompts = %+v, want one to mgr", prompter.prompts)
	}
	if prompter.prompts[0].text != "what next? (T-5 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)" {
		t.Errorf("prompt text = %q", prompter.prompts[0].text)
	}
	if got := settings.values[managerNudgedAfterKey]; got != "T-5" {
		t.Fatalf("stored %q, want T-5", got)
	}
}

// TestFinishedNudgeFailedSendStoresNothing: a failed send leaves the key unset,
// so the next tick retries the nudge.
func TestFinishedNudgeFailedSendStoresNothing(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	settings := &fakeSettings{}
	exec := &Executor{Prompter: &fakePrompter{fail: true}, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Settings: settings, Manager: "mgr"}

	if err := exec.Execute(context.Background(), finishedNudge("T-5")); err == nil {
		t.Fatal("Execute: want the send error")
	}
	if len(settings.values) != 0 {
		t.Fatalf("stored %v after a failed send, want nothing", settings.values)
	}
}

// TestFinishedNudgeWithoutSettingsIsRefused: an executor that cannot keep the
// once-only mark sends nothing and writes no row.
func TestFinishedNudgeWithoutSettingsIsRefused(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Manager: "mgr"}

	if err := exec.Execute(context.Background(), finishedNudge("T-5")); err == nil {
		t.Fatal("Execute: want an error without a setting store")
	}
	if len(prompter.prompts) != 0 {
		t.Fatalf("prompts = %+v, want none", prompter.prompts)
	}
	lines, _ := l.EventLines("watchdog", watchdog.EventManagerNudge)
	if len(lines) != 0 {
		t.Fatalf("rows = %v, want none", lines)
	}
}

// finLoop runs one observer tick and then the executor on what it decided, the
// same order the watchdog loop uses.
func finLoop(t *testing.T, obs *Observer, exec *Executor) watchdog.Input {
	t.Helper()
	res, err := obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if err := exec.Apply(context.Background(), watchdog.Evaluate(res.Input)); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return res.Input
}

// finFixture is a ledger-backed observer over the real adapters, idle manager
// and a clock the test moves.
type finFixture struct {
	l     *ledger.Ledger
	clock *finClock
	obs   *Observer
	start time.Time
}

func newFinFixture(t *testing.T) *finFixture {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	start := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	clock := &finClock{now: start}
	obs := NewObserver(ledgerRuns{l: l}, herdrPanes{}, inboxReports{dir: t.TempDir()}, ledgerTasks{l: l}, ledgerEvents{l: l}, finManager{}, clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	return &finFixture{l: l, clock: clock, obs: obs, start: start}
}

// TestFinishedNudgeOncePerFinishedTask runs the live path on a real ledger: one
// nudge after the bound, none on later ticks for the same finished task, and
// one more for a newer finished task.
func TestFinishedNudgeOncePerFinishedTask(t *testing.T) {
	f := newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	finLoop(t, f.obs, exec) // first sighting starts the idle clock
	f.clock.now = f.start.Add(11 * time.Minute)
	finLoop(t, f.obs, exec)
	if len(prompter.prompts) != 1 || prompter.prompts[0].pane != "mgr" {
		t.Fatalf("after the bound: prompts = %+v, want one to mgr", prompter.prompts)
	}

	for _, m := range []time.Duration{12, 20, 40} {
		f.clock.now = f.start.Add(m * time.Minute)
		finLoop(t, f.obs, exec)
	}
	if len(prompter.prompts) != 1 {
		t.Fatalf("same finished task: prompts = %d, want still 1", len(prompter.prompts))
	}

	finNewTask(t, f.l, "done") // T-2, newer
	f.clock.now = f.start.Add(41 * time.Minute)
	finLoop(t, f.obs, exec)
	if len(prompter.prompts) != 2 || prompter.prompts[1].text != "what next? (T-2 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)" {
		t.Fatalf("newer finished task: prompts = %+v, want a second nudge after T-2", prompter.prompts)
	}
	if got, _, _ := f.l.Setting(managerNudgedAfterKey); got != "T-2" {
		t.Fatalf("manager.nudged-after = %q, want T-2", got)
	}
}

// TestFinishedNudgeDryRunWritesOneRow: in dry-run, several ticks after the bound
// with the same finished task write exactly one nudge row and touch no pane.
func TestFinishedNudgeDryRunWritesOneRow(t *testing.T) {
	f := newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	prompter := &fakePrompter{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	exec := &Executor{Prompter: prompter, Sender: sender, Notify: notifier, Recorder: f.l, Settings: f.l, Manager: "mgr", DryRun: true}

	finLoop(t, f.obs, exec)
	for _, m := range []time.Duration{11, 12, 13, 20, 40} {
		f.clock.now = f.start.Add(m * time.Minute)
		finLoop(t, f.obs, exec)
	}
	rows, _ := f.l.EventLines("watchdog", watchdog.EventManagerNudge)
	if len(rows) != 1 {
		t.Fatalf("dry-run rows = %d, want exactly 1: %v", len(rows), rows)
	}
	if len(prompter.prompts) != 0 || len(sender.keys) != 0 || len(notifier.notifies) != 0 {
		t.Fatalf("dry-run touched a pane: prompts=%v keys=%v notifies=%v", prompter.prompts, sender.keys, notifier.notifies)
	}

	finNewTask(t, f.l, "done") // T-2
	f.clock.now = f.start.Add(45 * time.Minute)
	finLoop(t, f.obs, exec)
	rows, _ = f.l.EventLines("watchdog", watchdog.EventManagerNudge)
	if len(rows) != 2 {
		t.Fatalf("after a newer finished task: dry-run rows = %d, want 2: %v", len(rows), rows)
	}
	if len(prompter.prompts) != 0 {
		t.Fatalf("dry-run prompted: %v", prompter.prompts)
	}
}

// TestWaitUntilHoldsFinishedNudge: a future manager wait-until mark holds the
// finished-task nudge through WaitMarked; a past mark lets it through.
func TestWaitUntilHoldsFinishedNudge(t *testing.T) {
	f := newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	f.obs.WithAllIdle(f.l, "architect.pane", "manager", "architect")
	mark := f.start.Add(2 * time.Hour)
	if err := f.l.SetSetting("seat.manager.wait-until", strconv.FormatInt(mark.Unix(), 10)+"|waiting for the provider reset"); err != nil {
		t.Fatal(err)
	}
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	finLoop(t, f.obs, exec)
	for _, m := range []time.Duration{11, 20} {
		f.clock.now = f.start.Add(m * time.Minute)
		finLoop(t, f.obs, exec)
	}
	if len(prompter.prompts) != 0 {
		t.Fatalf("prompts = %+v, want none while the mark is in the future", prompter.prompts)
	}

	f = newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	f.obs.WithAllIdle(f.l, "architect.pane", "manager", "architect")
	if err := f.l.SetSetting("seat.manager.wait-until", strconv.FormatInt(f.start.Add(-time.Hour).Unix(), 10)+"|waiting for the provider reset"); err != nil {
		t.Fatal(err)
	}
	prompter = &fakePrompter{}
	exec = &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	finLoop(t, f.obs, exec)
	for _, m := range []time.Duration{11, 20} {
		f.clock.now = f.start.Add(m * time.Minute)
		finLoop(t, f.obs, exec)
	}
	want := "what next? (T-1 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	if len(prompter.prompts) != 1 || prompter.prompts[0].text != want {
		t.Fatalf("prompts = %+v, want the finished nudge %q", prompter.prompts, want)
	}
}

// TestLiveFinishedNudgeWhileDecisionOpen: with a user decision open, the live path
// still types one nudge per finished task, names the task and adds no decision,
// and stores manager.nudged-after; later ticks for the same task type nothing
// (GitHub issue #18).
func TestLiveFinishedNudgeWhileDecisionOpen(t *testing.T) {
	f := newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	f.obs.WithAllIdle(f.l, "architect.pane", "manager", "architect")
	if _, err := f.l.AddOpenDecision("quota question", "the user answers later"); err != nil {
		t.Fatal(err)
	}
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	finLoop(t, f.obs, exec)
	for _, m := range []time.Duration{11, 20, 40} {
		f.clock.now = f.start.Add(m * time.Minute)
		if in := finLoop(t, f.obs, exec); !in.DecisionOpen || in.WaitMarked {
			t.Fatalf("DecisionOpen = %v, WaitMarked = %v; want true, false", in.DecisionOpen, in.WaitMarked)
		}
	}
	want := "what next? (T-1 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	if len(prompter.prompts) != 1 || prompter.prompts[0].text != want {
		t.Fatalf("prompts = %+v, want the one finished nudge %q", prompter.prompts, want)
	}
	if got, _, _ := f.l.Setting(managerNudgedAfterKey); got != "T-1" {
		t.Errorf("%s = %q, want T-1", managerNudgedAfterKey, got)
	}

	finNewTask(t, f.l, "stopped") // T-2
	f.clock.now = f.start.Add(45 * time.Minute)
	finLoop(t, f.obs, exec)
	if len(prompter.prompts) != 2 || !strings.HasPrefix(prompter.prompts[1].text, "what next? (T-2 stopped") {
		t.Fatalf("after a newer stop: prompts = %+v, want a second nudge naming T-2", prompter.prompts)
	}
}

// TestObserverWaitMarked: a future wait-until mark sets WaitMarked and still
// counts in DecisionOpen, which holds the other manager nudges; an open decision
// alone sets DecisionOpen only, and a past mark sets neither.
func TestObserverWaitMarked(t *testing.T) {
	f := newFinFixture(t)
	f.obs.WithAllIdle(f.l, "architect.pane", "manager", "architect")
	mark := func(at time.Time) {
		if err := f.l.SetSetting("seat.manager.wait-until", strconv.FormatInt(at.Unix(), 10)+"|waiting for the provider reset"); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, decision, marked bool) {
		t.Helper()
		res, err := f.obs.Tick(context.Background())
		if err != nil {
			t.Fatalf("%s: Tick: %v", step, err)
		}
		if res.Input.DecisionOpen != decision || res.Input.WaitMarked != marked {
			t.Errorf("%s: DecisionOpen = %v, WaitMarked = %v; want %v, %v", step, res.Input.DecisionOpen, res.Input.WaitMarked, decision, marked)
		}
	}

	mark(f.start.Add(time.Hour))
	check("future mark", true, true)
	mark(f.start.Add(-time.Hour))
	check("past mark", false, false)
	if _, err := f.l.AddOpenDecision("quota question", "the user answers later"); err != nil {
		t.Fatal(err)
	}
	check("open decision, past mark", true, false)
	mark(f.start.Add(time.Hour))
	check("open decision, future mark", true, true)
}

// readyLineLedger counts LastEvent calls and can fail on one task, to pin the
// ready-line lookup before the display caps.
type readyLineLedger struct {
	*noticeLedger
	calls    map[string]int
	failTask string
	failErr  error
}

func (l *readyLineLedger) LastEvent(task, kind string) (string, bool, error) {
	if l.calls == nil {
		l.calls = map[string]int{}
	}
	l.calls[task]++
	if task == l.failTask {
		return "", false, l.failErr
	}
	return l.noticeLedger.LastEvent(task, kind)
}

// TestFinishedSeparatesHeldFromReady: a ready task whose newest merge event is
// a held line lands in Held; a verified line or no merge event keeps it in
// Ready. Both lists are sorted by task number and capped at maxStoppedListed,
// every ready task is looked up once before the caps, and a lookup error fails
// closed.
func TestFinishedSeparatesHeldFromReady(t *testing.T) {
	t.Run("held and ready sorted and capped", func(t *testing.T) {
		l := &readyLineLedger{noticeLedger: &noticeLedger{lines: map[string]string{
			"T-1/merge": "ready: verified a, waits for a clean checkout",
			"T-2/merge": "ready: held b, continue lands it as a squash commit",
			"T-4/merge": "ready: held d, continue lands it as a squash commit",
			"T-5/merge": "ready: verified e, waits for a clean checkout",
			"T-6/merge": "ready: held f, continue lands it as a squash commit",
			"T-7/merge": "ready: held g, continue lands it as a squash commit",
		}}}
		l.tasks = []ledger.Task{
			noticeTask("T-7", "ready", ""),
			noticeTask("T-5", "ready", ""),
			noticeTask("T-2", "ready", ""),
			noticeTask("T-8", "ready", ""),
			noticeTask("T-4", "ready", ""),
			noticeTask("T-1", "ready", ""),
			noticeTask("T-6", "ready", ""),
			noticeTask("T-3", "ready", ""),
		}
		got, err := ledgerTasks{l: l}.Finished()
		if err != nil {
			t.Fatalf("Finished: %v", err)
		}
		if want := []string{"T-1", "T-3", "T-5"}; !slices.Equal(got.Ready, want) {
			t.Errorf("Ready = %v, want %v", got.Ready, want)
		}
		if want := []string{"T-2", "T-4", "T-6"}; !slices.Equal(got.Held, want) {
			t.Errorf("Held = %v, want %v", got.Held, want)
		}
		for _, task := range []string{"T-1", "T-2", "T-3", "T-4", "T-5", "T-6", "T-7", "T-8"} {
			if l.calls[task] != 1 {
				t.Errorf("LastEvent(%s) calls = %d, want 1", task, l.calls[task])
			}
		}
	})

	t.Run("last event error fails closed", func(t *testing.T) {
		boom := errors.New("events down")
		l := &readyLineLedger{noticeLedger: &noticeLedger{}, failTask: "T-2", failErr: boom}
		l.tasks = []ledger.Task{noticeTask("T-1", "ready", ""), noticeTask("T-2", "ready", "")}
		got, err := ledgerTasks{l: l}.Finished()
		if !errors.Is(err, boom) {
			t.Fatalf("Finished error = %v, want %v", err, boom)
		}
		if len(got.Ready) != 0 || len(got.Held) != 0 {
			t.Errorf("Finished = %+v after a lookup error, want no ready or held lists", got)
		}
	})

	t.Run("lookup runs for a task past the display cap", func(t *testing.T) {
		boom := errors.New("hidden lookup failed")
		l := &readyLineLedger{noticeLedger: &noticeLedger{}, failTask: "T-4", failErr: boom}
		l.tasks = []ledger.Task{
			noticeTask("T-1", "ready", ""), noticeTask("T-2", "ready", ""),
			noticeTask("T-3", "ready", ""), noticeTask("T-4", "ready", ""),
		}
		if _, err := (ledgerTasks{l: l}).Finished(); !errors.Is(err, boom) {
			t.Fatalf("Finished error = %v, want %v from the fourth ready task", err, boom)
		}
		if l.calls["T-4"] != 1 {
			t.Errorf("LastEvent(T-4) calls = %d, want 1", l.calls["T-4"])
		}
	})
}

// TestLedgerTasksReady: the ready tasks are listed lowest number first, at most
// three, and a ledger whose only unfinished work waits ready still reports
// them; OpenTasks does not count them.
func TestLedgerTasksReady(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	tasks := ledgerTasks{l: l}

	finNewTask(t, l, "ready")   // T-1
	finNewTask(t, l, "working") // T-2
	finNewTask(t, l, "ready")   // T-3
	finNewTask(t, l, "ready")   // T-4
	finNewTask(t, l, "ready")   // T-5

	got, err := tasks.Finished()
	if err != nil {
		t.Fatalf("Finished: %v", err)
	}
	if want := []string{"T-1", "T-3", "T-4"}; !slices.Equal(got.Ready, want) {
		t.Errorf("Ready = %v, want %v", got.Ready, want)
	}
	if got.Newest.ID != "" {
		t.Errorf("Newest = %+v, want zero (no finished task)", got.Newest)
	}
	if len(got.Stopped) != 0 {
		t.Errorf("Stopped = %+v, want none", got.Stopped)
	}
	if n, err := tasks.OpenTasks(); err != nil || n != 1 {
		t.Errorf("OpenTasks = %d, %v; want 1", n, err)
	}
}

// TestLiveIdleNudgeNamesBlockedGoal runs the live path on a real ledger: an
// active goal whose only task is stopped makes the all-idle nudge name it, the
// clause comes after the stopped list, and the input carries the goal.
func TestLiveIdleNudgeNamesBlockedGoal(t *testing.T) {
	f := newFinFixture(t)
	stopped := finNewTask(t, f.l, "stopped") // T-1
	if err := f.l.SetSetting(managerNudgedAfterKey, stopped); err != nil {
		t.Fatalf("set %s: %v", managerNudgedAfterKey, err)
	}
	decision, err := f.l.AddDecision("which goal?", "ship v2.1", "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if _, err := f.l.SetGoal("ship v2.1", decision, "", ""); err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	f.obs.WithAllIdle(f.l, "architect.pane", "manager", "architect")
	prompter := &fakePrompter{}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	var last watchdog.Input
	for i := 0; i < 4; i++ {
		f.clock.now = f.start.Add(time.Duration(i) * time.Minute)
		last = finLoop(t, f.obs, exec)
	}
	const clause = "; goal G-1: ship v2.1 is blocked: ask the user one question about it with anjir2 decision add --open"
	if len(prompter.prompts) != 1 || prompter.prompts[0].pane != "mgr" {
		t.Fatalf("prompts = %+v, want exactly one to mgr", prompter.prompts)
	}
	if got := prompter.prompts[0].text; !strings.HasSuffix(got, clause) {
		t.Errorf("prompt text = %q, want it to end with %q", got, clause)
	}
	if got := prompter.prompts[0].text; !strings.Contains(got, "; still stopped: "+stopped+clause) {
		t.Errorf("prompt text = %q, want the clause after the still stopped list of %s", got, stopped)
	}
	if last.BlockedGoal != "G-1: ship v2.1" {
		t.Errorf("BlockedGoal = %q, want %q", last.BlockedGoal, "G-1: ship v2.1")
	}
}
