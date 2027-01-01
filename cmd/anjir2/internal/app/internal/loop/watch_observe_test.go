package loop_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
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

// fakeRuns is a RunSource over a fixed list.
type fakeRuns struct {
	infos []loop.RunInfo
	err   error
}

func (f *fakeRuns) RunningRuns() ([]loop.RunInfo, error) { return f.infos, f.err }

// fakePanes is a PaneSource over fixed states and tails, with per-pane errors.
type fakePanes struct {
	states   map[string]loop.PaneState
	tails    map[string]string
	stateErr map[string]error
	tailErr  map[string]error
	// tailCalls counts Tail calls, so a test can prove a cleanly absent pane
	// is not asked for a tail.
	tailCalls int
	// tailed lists the pane of every Tail call, in order, so a test can prove
	// which pane was read.
	tailed []string
}

func (f *fakePanes) State(_ context.Context, pane string) (loop.PaneState, error) {
	if err := f.stateErr[pane]; err != nil {
		return loop.PaneState{}, err
	}
	return f.states[pane], nil
}

func (f *fakePanes) Tail(_ context.Context, pane string, _ int) (string, error) {
	f.tailCalls++
	f.tailed = append(f.tailed, pane)
	if err := f.tailErr[pane]; err != nil {
		return "", err
	}
	return f.tails[pane], nil
}

// fakeReports is a ReportSource over a set of task/role keys.
type fakeReports struct {
	filed map[string]bool
}

func reportKey(task, role string) string { return task + "\x00" + role }

func (f *fakeReports) Filed(task, role string, _ time.Time) bool {
	return f.filed[reportKey(task, role)]
}

// fakeTasks is a TaskSource with a fixed count, a fixed newest finished task
// (id, status, reason), the stopped tasks and a fixed nudged-after id.
type fakeTasks struct {
	n       int
	act     int
	actErr  error
	err     error
	newest  string
	status  string
	reason  string
	stopped []loop.FinishedTask
	ready   []string
	nudged  string
	newErr  error
	nudgErr error
}

func (f *fakeTasks) OpenTasks() (int, error) { return f.n, f.err }

// ActiveTasks is scripted separately: STOPWAKE counts ready too.
func (f *fakeTasks) ActiveTasks() (int, error) { return f.act, f.actErr }
func (f *fakeTasks) Finished() (loop.FinishedTasks, error) {
	return loop.FinishedTasks{Newest: loop.FinishedTask{ID: f.newest, Status: f.status, Reason: f.reason}, Stopped: f.stopped, Ready: f.ready}, f.newErr
}
func (f *fakeTasks) NudgedAfter() (string, error) { return f.nudged, f.nudgErr }

// fakeManagerRow is one manager nudge row with the time it was written.
// badTime stores the time malformed: the STOPWAKE recount must then read the
// wake state as unknown.
type fakeManagerRow struct {
	line    string
	at      time.Time
	badTime bool
}

// fakeEvents is an EventSource over fixed lines per task plus the manager's
// nudge history, and the times the tests give its nudges.
type fakeEvents struct {
	lines   map[string][]string
	err     map[string]error
	manager []fakeManagerRow
	mgrErr  error
	// nudges is keyed task + "\x00" + pane and holds the newest nudge time.
	nudges map[string]time.Time
	// nudgeErr is keyed the same way and makes that lookup fail.
	nudgeErr map[string]error
	// wake is the taskless row history for the STOPWAKE recount, with
	// wakeErr making that read fail.
	wake    []fakeManagerRow
	wakeErr error
}

// WakeRowsSince answers the STOPWAKE recount with plain taskless rows; the
// wake filter itself lives in the production file.
func (f *fakeEvents) WakeRowsSince(since time.Time) ([]ledger.Event, error) {
	if f.wakeErr != nil {
		return nil, f.wakeErr
	}
	var out []ledger.Event
	for _, row := range f.wake {
		if row.at.Before(since) {
			continue
		}
		at := row.at.UTC().Format(time.RFC3339)
		if row.badTime {
			at = "not-a-time"
		}
		out = append(out, ledger.Event{Kind: "watchdog", Line: row.line, Time: at})
	}
	return out, nil
}

func nudgeKey(task, pane string) string { return task + "\x00" + pane }

func (f *fakeEvents) LastWatchdogAction(task, prefix, pane string) (time.Time, bool, error) {
	if prefix != watchdog.EventNudge {
		return time.Time{}, false, nil
	}
	if err := f.nudgeErr[nudgeKey(task, pane)]; err != nil {
		return time.Time{}, false, err
	}
	at, ok := f.nudges[nudgeKey(task, pane)]
	return at, ok, nil
}

func (f *fakeEvents) WatchdogEvents(task string) ([]string, error) {
	if err := f.err[task]; err != nil {
		return nil, err
	}
	return f.lines[task], nil
}

func (f *fakeEvents) ManagerEventsSince(since time.Time) ([]string, error) {
	if f.mgrErr != nil {
		return nil, f.mgrErr
	}
	var out []string
	for _, row := range f.manager {
		if row.at.Before(since) {
			continue
		}
		out = append(out, row.line)
	}
	return out, nil
}

// fakeManager is a ManagerSource with a fixed state and a fixed pane id. The
// pane id is empty when no manager pane is configured.
type fakeManager struct {
	state      loop.PaneState
	configured bool
	err        error
	pane       string
	paneErr    error
}

func (f *fakeManager) State(context.Context) (loop.PaneState, bool, error) {
	return f.state, f.configured, f.err
}

func (f *fakeManager) Pane() (string, bool, error) {
	return f.pane, f.pane != "", f.paneErr
}

// fakeClock is a Clock that only moves when the test moves it.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// observerFixture builds an observer over the fakes with a fixed clock.
type observerFixture struct {
	runs    *fakeRuns
	panes   *fakePanes
	reports *fakeReports
	tasks   *fakeTasks
	events  *fakeEvents
	manager *fakeManager
	clock   *fakeClock
	obs     *loop.Observer
}

func newObserverFixture(t *testing.T, now time.Time) *observerFixture {
	t.Helper()
	f := &observerFixture{
		runs:    &fakeRuns{},
		panes:   &fakePanes{states: map[string]loop.PaneState{}, tails: map[string]string{}, stateErr: map[string]error{}, tailErr: map[string]error{}},
		reports: &fakeReports{filed: map[string]bool{}},
		tasks:   &fakeTasks{},
		events:  &fakeEvents{lines: map[string][]string{}, err: map[string]error{}, nudges: map[string]time.Time{}, nudgeErr: map[string]error{}},
		manager: &fakeManager{},
		clock:   &fakeClock{now: now},
	}
	f.obs = loop.NewObserver(f.runs, f.panes, f.reports, f.tasks, f.events, f.manager, f.clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	return f
}

func (f *observerFixture) tick(t *testing.T) loop.TickResult {
	t.Helper()
	res, err := f.obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	return res
}

// TestObserverFirstSightingStartsClockAtNow checks that the first sighting of a
// pane starts LastOutput at the observer's now, an unchanged tail keeps it, and
// a changed tail or status moves it to now.
func TestObserverFirstSightingStartsClockAtNow(t *testing.T) {
	started := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	now := started.Add(time.Hour)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: started}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "line one"

	res := f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(now) {
		t.Fatalf("first sighting LastOutput = %v, want Now %v", got, now)
	}

	// An unchanged tail keeps the mark.
	f.clock.now = now.Add(time.Hour)
	res = f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(now) {
		t.Fatalf("unchanged tail LastOutput = %v, want %v", got, now)
	}

	// A changed tail moves it to now.
	f.panes.tails["p1"] = "line two"
	f.clock.now = now.Add(2 * time.Hour)
	res = f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(f.clock.now) {
		t.Fatalf("changed tail LastOutput = %v, want now %v", got, f.clock.now)
	}

	// A changed status also counts as output.
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.clock.now = now.Add(3 * time.Hour)
	res = f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(f.clock.now) {
		t.Fatalf("changed status LastOutput = %v, want now %v", got, f.clock.now)
	}
}

// TestObserverLateFirstSightingNeedsObservedSilence checks the design flaw fix:
// a run started 15 minutes before the first tick is not stalled at once. It
// needs a full StallAfter of observed silence from the first sighting, then it
// resumes, through Tick and watchdog.Evaluate.
func TestObserverLateFirstSightingNeedsObservedSilence(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	started := t0.Add(-15 * time.Minute)
	f := newObserverFixture(t, t0)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: started}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"

	res := f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(t0) {
		t.Fatalf("first sighting LastOutput = %v, want Now %v", got, t0)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions on the first tick = %+v, want none", actions)
	}

	// Just under a full StallAfter of observed silence: still no action.
	f.clock.now = t0.Add(10*time.Minute - time.Second)
	res = f.tick(t)
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions before a full StallAfter = %+v, want none", actions)
	}

	// A full StallAfter after the first sighting: resume.
	f.clock.now = t0.Add(10 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "resume" || actions[0].Pane != "p1" {
		t.Fatalf("actions after a full StallAfter = %+v, want one resume", actions)
	}
}

// TestObserverChangingTailNeverStalls checks that a run whose tail changes
// between ticks never stalls, however long it has been running.
func TestObserverChangingTailNeverStalls(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: t0.Add(-15 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}

	for i, tail := range []string{"one", "two", "three"} {
		f.panes.tails["p1"] = tail
		f.clock.now = t0.Add(time.Duration(i) * 11 * time.Minute)
		res := f.tick(t)
		if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
			t.Fatalf("tick %d actions = %+v, want none", i, actions)
		}
	}
}

// TestObserverRestartStartsTheClockAgain checks that a new Observer value over
// the same run starts its silence clock again at its first tick.
func TestObserverRestartStartsTheClockAgain(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: t0.Add(-15 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"

	f.tick(t)

	// The observer restarts long after the first sighting.
	restart := t0.Add(15 * time.Minute)
	f.clock.now = restart
	f.obs = loop.NewObserver(f.runs, f.panes, f.reports, f.tasks, f.events, f.manager, f.clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	res := f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(restart) {
		t.Fatalf("restarted first sighting LastOutput = %v, want Now %v", got, restart)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions at the restart = %+v, want none", actions)
	}

	// A full StallAfter after the restart: resume.
	f.clock.now = restart.Add(10 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "resume" {
		t.Fatalf("actions after a restart plus StallAfter = %+v, want one resume", actions)
	}
}

// TestObserverLatePaneGetsItsOwnClock checks that a pane that appears later in
// a running loop gets its own silence clock, not the clock of the run list or
// the run's start.
func TestObserverLatePaneGetsItsOwnClock(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"
	f.tick(t)

	// A pane appears 30 minutes into the loop, its run started 10 minutes ago.
	appear := t0.Add(30 * time.Minute)
	f.clock.now = appear
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: appear.Add(-10 * time.Minute)}}
	res := f.tick(t)
	if got := res.Runs[0].LastOutput; !got.Equal(appear) {
		t.Fatalf("late pane LastOutput = %v, want its own first sighting %v", got, appear)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions when the pane appears = %+v, want none", actions)
	}

	// A full StallAfter after the pane's own first sighting: resume.
	f.clock.now = appear.Add(10 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "resume" || actions[0].Pane != "p1" {
		t.Fatalf("actions after the pane's own StallAfter = %+v, want one resume", actions)
	}
}

// TestObserverZeroClockSkipsRun checks that a zero Now is not accepted as a
// sighting time: the run is skipped with a warning and no action is taken.
func TestObserverZeroClockSkipsRun(t *testing.T) {
	f := newObserverFixture(t, time.Time{})
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "busy"

	res := f.tick(t)
	if len(res.Runs) != 0 {
		t.Fatalf("runs = %+v with a zero clock, want the run skipped", res.Runs)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "clock is zero") {
		t.Fatalf("warnings = %v, want one saying the clock is zero", res.Warnings)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions with a zero clock = %+v, want none", actions)
	}
}

// TestObserverMissingPane checks that a pane that does not exist is reported
// as unknown with no agent, and the watchdog asks for a relaunch once the
// run's start window has passed.
func TestObserverMissingPane(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-2 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: false, Status: "working"}

	res := f.tick(t)
	run := res.Runs[0]
	if run.Status != "unknown" || run.HasAgent || !run.Launched {
		t.Fatalf("run = %+v, want launched, no agent, unknown", run)
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "relaunch" {
		t.Fatalf("actions = %+v, want one relaunch", actions)
	}
}

// TestObserverReportFiledBothRoles checks that a writer's report is read under
// the default role and a reviewer's under "reviewer", with no cross-reading.
func TestObserverReportFiledBothRoles(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-1", Role: "code-reviewer", Pane: "p2", Started: now},
	}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.panes.states["p2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.reports.filed[reportKey("T-1", "")] = true
	f.reports.filed[reportKey("T-1", "reviewer")] = true

	res := f.tick(t)
	if !res.Runs[0].ReportFiled || !res.Runs[1].ReportFiled {
		t.Fatalf("runs = %+v, want both reports filed", res.Runs)
	}

	// Only the reviewer's report: the writer has not reported.
	f.reports.filed = map[string]bool{reportKey("T-1", "reviewer"): true}
	res = f.tick(t)
	if res.Runs[0].ReportFiled {
		t.Fatal("writer ReportFiled = true from the reviewer's report")
	}
	if !res.Runs[1].ReportFiled {
		t.Fatal("reviewer ReportFiled = false with a reviewer report filed")
	}
}

// TestObserverReviewerActive checks that a writer sees another running
// reviewer run of its task, and a lone run sees none.
func TestObserverReviewerActive(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-1", Role: "code-reviewer", Pane: "p2", Started: now},
		{RunID: 3, Task: "T-2", Role: "code-writer", Pane: "p3", Started: now},
	}
	for _, p := range []string{"p1", "p2", "p3"} {
		f.panes.states[p] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	}

	res := f.tick(t)
	if !res.Runs[0].ReviewerActive {
		t.Error("writer ReviewerActive = false with a running reviewer")
	}
	if res.Runs[1].ReviewerActive {
		t.Error("reviewer ReviewerActive = true for itself")
	}
	if res.Runs[2].ReviewerActive {
		t.Error("lone writer ReviewerActive = true")
	}
}

// TestObserverBlockedDialog checks the dialog built from a blocked tail: a
// plain choice, numbered options when the tail shows them, and the
// folder-trust question when the tail asks about trust and the worktree is
// known.
func TestObserverBlockedDialog(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	worktree := testAbsPath("w", "T-1")
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now, Worktree: worktree}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}

	f.panes.tails["p1"] = "Do you want to continue?\n"
	res := f.tick(t)
	q := res.Runs[0].Dialog
	if q == nil || q.Kind != "choice" || q.Reversible {
		t.Fatalf("dialog = %+v, want a plain irreversible choice", q)
	}
	if len(q.Options) != 0 {
		t.Errorf("options = %v, want none", q.Options)
	}
	if !strings.Contains(q.Text, "Do you want to continue?") {
		t.Errorf("text = %q, want the tail", q.Text)
	}

	f.panes.tails["p1"] = "Pick one:\n1. yes\n2. no\n"
	res = f.tick(t)
	q = res.Runs[0].Dialog
	if q == nil || len(q.Options) != 2 || q.Options[0] != "yes" || q.Options[1] != "no" {
		t.Fatalf("dialog = %+v, want options yes and no", q)
	}

	// A single numbered line is not a clear option list.
	f.panes.tails["p1"] = "Pick one:\n1. yes\n"
	res = f.tick(t)
	if q = res.Runs[0].Dialog; q == nil || len(q.Options) != 0 {
		t.Fatalf("dialog = %+v, want no options for a single line", q)
	}

	f.panes.tails["p1"] = "Do you trust the files in " + worktree + "?\n1. yes\n2. no\n"
	res = f.tick(t)
	q = res.Runs[0].Dialog
	if q == nil || q.Kind != "folder-trust" || q.Path != worktree || q.Worktree != worktree {
		t.Fatalf("dialog = %+v, want the folder-trust question", q)
	}
	if q.Reversible {
		t.Error("folder-trust dialog Reversible = true, want false")
	}

	// A subdirectory of the worktree is NOT the worktree itself: it stays a
	// plain choice, so folder-trust never fails open.
	f.panes.tails["p1"] = "Do you trust the files in " + testAbsPath("w", "T-1", "sub") + "?\n"
	res = f.tick(t)
	q = res.Runs[0].Dialog
	if q == nil || q.Kind != "choice" || q.Path != "" || q.Worktree != "" || q.Reversible {
		t.Fatalf("dialog = %+v, want a plain choice for the subdirectory", q)
	}

	// A path outside the worktree, a home path, a same-prefix sibling, no
	// path and two paths all stay a plain choice: folder-trust must not fail
	// open.
	for _, tail := range []string{
		"Do you trust the files in " + testAbsPath("Users", "foo", "main") + "?\n",
		"Do you trust the files in " + testAbsPath("Users", "foo") + "?\n",
		"Do you trust the files in " + testAbsPath("w", "T-1-other") + "?\n",
		"Do you trust this folder?\n",
		"Do you trust " + worktree + " and " + testAbsPath("w", "T-2") + "?\n",
	} {
		f.panes.tails["p1"] = tail
		res = f.tick(t)
		q = res.Runs[0].Dialog
		if q == nil || q.Kind != "choice" || q.Path != "" || q.Worktree != "" || q.Reversible {
			t.Errorf("tail %q dialog = %+v, want a plain choice", tail, q)
		}
	}
}

// TestObserverCountsRebuiltFromEvents checks that the action counts come from
// the task's watchdog event lines, per pane, with no cross-counting between
// two tasks or two panes.
func TestObserverCountsRebuiltFromEvents(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-1", Role: "code-reviewer", Pane: "p2", Started: now},
		{RunID: 3, Task: "T-2", Role: "code-writer", Pane: "p3", Started: now},
	}
	for _, p := range []string{"p1", "p2", "p3"} {
		f.panes.states[p] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	}
	f.events.lines["T-1"] = []string{
		"relaunch p1",
		"nudge p1",
		"resume p2",
		"switch-model p2",
	}
	f.events.lines["T-2"] = []string{
		"nudge p3",
		"nudge p3",
	}
	f.events.manager = []fakeManagerRow{{line: "manager-nudge", at: now}}
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}

	res := f.tick(t)
	want := map[string]watchdog.Counts{
		"p1": {Relaunches: 1, Nudges: 1},
		"p2": {Resumes: 1, ModelSwitches: 1},
		"p3": {Nudges: 2},
	}
	for _, run := range res.Runs {
		if run.Counts != want[run.Pane] {
			t.Errorf("pane %s counts = %+v, want %+v", run.Pane, run.Counts, want[run.Pane])
		}
	}
	if res.ManagerNudges != 1 {
		t.Errorf("ManagerNudges = %d, want 1", res.ManagerNudges)
	}
}

// TestObserverManagerNudgesSinceEpisodeStart checks that only manager nudge
// rows written inside the current idle episode count: old rows do not, a row
// written after the episode started does, and the episode gets one nudge.
func TestObserverManagerNudgesSinceEpisodeStart(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1
	// Three nudges from an earlier episode, before this one starts.
	f.events.manager = []fakeManagerRow{
		{line: "manager-nudge m1 what next?", at: t0.Add(-time.Hour)},
		{line: "manager-nudge m1 what next?", at: t0.Add(-50 * time.Minute)},
		{line: "manager-nudge m1 what next?", at: t0.Add(-40 * time.Minute)},
	}

	f.tick(t) // starts the episode at t0
	f.clock.now = t0.Add(11 * time.Minute)
	res := f.tick(t)
	if res.ManagerNudges != 0 {
		t.Fatalf("ManagerNudges = %d, want 0: old rows are not in this episode", res.ManagerNudges)
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("actions = %+v, want the first nudge of the episode", actions)
	}

	// The executor writes the nudge inside the episode; it now counts.
	f.events.manager = append(f.events.manager, fakeManagerRow{line: "manager-nudge m1 what next?", at: f.clock.now})
	f.clock.now = t0.Add(12 * time.Minute)
	res = f.tick(t)
	if res.ManagerNudges != 1 {
		t.Fatalf("ManagerNudges = %d, want 1 inside the episode", res.ManagerNudges)
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions = %+v, want none before another full stall bound", actions)
	}

	f.clock.now = t0.Add(21 * time.Minute)
	res = f.tick(t)
	if res.ManagerNudges != 1 {
		t.Fatalf("ManagerNudges = %d, want still 1", res.ManagerNudges)
	}
	actions = watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions = %+v, want one escalate after another stall bound", actions)
	}
}

// TestObserverManagerNudgeEpisodeResets checks that the manager getting busy
// and idle again starts a new episode with a count of zero.
func TestObserverManagerNudgeEpisodeResets(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1

	f.tick(t) // episode one starts at t0
	f.events.manager = []fakeManagerRow{{line: "manager-nudge m1 what next?", at: t0.Add(11 * time.Minute)}}
	f.clock.now = t0.Add(12 * time.Minute)
	if res := f.tick(t); res.ManagerNudges != 1 {
		t.Fatalf("ManagerNudges = %d, want 1 in the first episode", res.ManagerNudges)
	}

	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.clock.now = t0.Add(13 * time.Minute)
	if res := f.tick(t); res.ManagerIdle || res.ManagerNudges != 0 {
		t.Fatalf("busy = %v nudges = %d, want not idle and 0", res.ManagerIdle, res.ManagerNudges)
	}

	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.clock.now = t0.Add(14 * time.Minute)
	res := f.tick(t) // episode two starts at 14m
	if res.ManagerNudges != 0 {
		t.Fatalf("ManagerNudges = %d, want 0 in the new episode", res.ManagerNudges)
	}

	f.clock.now = t0.Add(25 * time.Minute)
	res = f.tick(t)
	if res.ManagerNudges != 0 {
		t.Fatalf("ManagerNudges = %d, want 0: the old row is not in this episode", res.ManagerNudges)
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("actions = %+v, want the new episode's first nudge", actions)
	}
}

// TestObserverManagerNudgeDryRunCounts checks that a dry-run marker row is a
// row like any other and counts inside the episode.
func TestObserverManagerNudgeDryRunCounts(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1

	f.tick(t) // episode starts at t0
	f.events.manager = []fakeManagerRow{{line: "manager-nudge m1 what next? " + watchdog.DryRunMarker, at: t0.Add(11 * time.Minute)}}
	f.clock.now = t0.Add(12 * time.Minute)
	res := f.tick(t)
	if res.ManagerNudges != 1 {
		t.Fatalf("ManagerNudges = %d, want 1 for a dry-run row", res.ManagerNudges)
	}
}

// TestObserverEventErrorMarksRunUnknown checks that a task whose watchdog
// history is unavailable is not acted on as if its caps were zero.
func TestObserverEventErrorMarksRunUnknown(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.events.err["T-1"] = errors.New("ledger busy")

	res := f.tick(t)
	if res.Runs[0].Status != "unknown" {
		t.Fatalf("status = %q, want unknown when the history is unavailable", res.Runs[0].Status)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "ledger busy") {
		t.Fatalf("warnings = %v, want one naming the failure", res.Warnings)
	}
	for _, a := range watchdog.Evaluate(res.Input) {
		if a.Kind == "nudge" {
			t.Fatalf("actions = %+v, want no nudge without history", watchdog.Evaluate(res.Input))
		}
	}
}

// TestObserverManagerEventErrorFailsClosed checks that an unavailable manager
// history suppresses the manager row instead of nudging again.
func TestObserverManagerEventErrorFailsClosed(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 1
	f.events.mgrErr = errors.New("ledger busy")

	f.tick(t)
	f.clock.now = t0.Add(11 * time.Minute)
	res := f.tick(t)
	if res.ManagerIdle {
		t.Fatal("ManagerIdle = true with unavailable history, want false")
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions = %+v, want none", actions)
	}
}

// TestObserverManagerIdleSince checks that the idle start is the first tick
// that saw the manager idle and is reset when it is not idle.
func TestObserverManagerIdleSince(t *testing.T) {
	t0 := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.n = 2

	res := f.tick(t)
	if !res.ManagerIdle || !res.ManagerIdleSince.Equal(t0) {
		t.Fatalf("first idle = %v since %v, want idle since %v", res.ManagerIdle, res.ManagerIdleSince, t0)
	}

	f.clock.now = t0.Add(time.Minute)
	res = f.tick(t)
	if !res.ManagerIdleSince.Equal(t0) {
		t.Fatalf("idle since = %v, want the first idle tick %v", res.ManagerIdleSince, t0)
	}

	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.clock.now = t0.Add(2 * time.Minute)
	res = f.tick(t)
	if res.ManagerIdle || !res.ManagerIdleSince.IsZero() {
		t.Fatalf("not idle = %v since %v, want not idle and zero", res.ManagerIdle, res.ManagerIdleSince)
	}

	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.clock.now = t0.Add(3 * time.Minute)
	res = f.tick(t)
	if !res.ManagerIdleSince.Equal(f.clock.now) {
		t.Fatalf("idle since = %v, want the new idle tick %v", res.ManagerIdleSince, f.clock.now)
	}
}

// TestObserverPaneErrorDoesNotFailTick checks that one failing pane source
// marks only that run unknown and adds a warning.
func TestObserverPaneErrorDoesNotFailTick(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-2", Role: "code-writer", Pane: "p2", Started: now},
	}
	f.panes.stateErr["p1"] = errors.New("herdr down")
	f.panes.states["p2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}

	res := f.tick(t)
	if res.Runs[0].Status != "unknown" {
		t.Errorf("failing run status = %q, want unknown", res.Runs[0].Status)
	}
	if res.Runs[1].Status != "working" {
		t.Errorf("healthy run status = %q, want working", res.Runs[1].Status)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "herdr down") {
		t.Errorf("warnings = %v, want one naming the failure", res.Warnings)
	}
}

// TestObserverRunSourceErrorFailsTick checks that a failing RunSource fails
// the tick.
func TestObserverRunSourceErrorFailsTick(t *testing.T) {
	f := newObserverFixture(t, time.Now())
	f.runs.err = errors.New("ledger closed")
	if _, err := f.obs.Tick(context.Background()); err == nil {
		t.Fatal("Tick returned no error for a failing RunSource")
	}
}

// TestObserverEvaluateScenarios feeds three Tick results to watchdog.Evaluate
// and checks the action each one gets.
func TestObserverEvaluateScenarios(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)

	t.Run("stalled run resumes", func(t *testing.T) {
		f := newObserverFixture(t, now)
		f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-20 * time.Minute)}}
		f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
		f.panes.tails["p1"] = "still here"
		// The first sighting starts the clock; a full StallAfter of silence resumes.
		if actions := watchdog.Evaluate(f.tick(t).Input); len(actions) != 0 {
			t.Fatalf("actions on the first sighting = %+v, want none", actions)
		}
		f.clock.now = now.Add(10 * time.Minute)
		res := f.tick(t)
		actions := watchdog.Evaluate(res.Input)
		if len(actions) != 1 || actions[0].Kind != "resume" {
			t.Fatalf("actions = %+v, want one resume", actions)
		}
	})

	t.Run("writer waiting for the reviewer gets none", func(t *testing.T) {
		f := newObserverFixture(t, now)
		f.runs.infos = []loop.RunInfo{
			{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now},
			{RunID: 2, Task: "T-1", Role: "code-reviewer", Pane: "p2", Started: now},
		}
		f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
		f.panes.states["p2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
		f.reports.filed[reportKey("T-1", "")] = true
		res := f.tick(t)
		actions := watchdog.Evaluate(res.Input)
		if len(actions) != 0 {
			t.Fatalf("actions = %+v, want none", actions)
		}
	})

	t.Run("blocked folder-trust dialog decides", func(t *testing.T) {
		f := newObserverFixture(t, now)
		worktree := testAbsPath("w", "T-1")
		f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now, Worktree: worktree}}
		f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
		f.panes.tails["p1"] = "Do you trust the files in " + worktree + "?\n1. yes\n2. no\n"
		res := f.tick(t)
		actions := watchdog.Evaluate(res.Input)
		if len(actions) != 1 || actions[0].Kind != "decide" {
			t.Fatalf("actions = %+v, want one decide", actions)
		}
		if actions[0].Question == nil || actions[0].Question.Kind != "folder-trust" {
			t.Fatalf("question = %+v, want folder-trust", actions[0].Question)
		}
	})
}

// TestObserverRowCWaitsForSilence drives row c through the real observer and
// the table: a reviewer dispatched and idle for two seconds gets no action (the
// live bug of 2026-11-11 nudged it 2 seconds after dispatch); StallAfter of
// silence nudges once; after that nudge, another StallAfter escalates. The
// nudge count comes from the task's watchdog event lines, as in production.
func TestObserverRowCWaitsForSilence(t *testing.T) {
	launch := time.Date(2026, 11, 11, 11, 11, 44, 0, time.UTC)
	f := newObserverFixture(t, launch)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-reviewer", Pane: "p1", Started: launch}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}

	// The first sighting starts the silence clock at the observer's now.
	if actions := watchdog.Evaluate(f.tick(t).Input); len(actions) != 0 {
		t.Fatalf("actions at launch = %+v, want none", actions)
	}
	f.clock.now = launch.Add(2 * time.Second)
	if actions := watchdog.Evaluate(f.tick(t).Input); len(actions) != 0 {
		t.Fatalf("actions after 2s idle = %+v, want none (the live bug nudged here)", actions)
	}

	f.clock.now = launch.Add(2*time.Second + 10*time.Minute)
	actions := watchdog.Evaluate(f.tick(t).Input)
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("actions after StallAfter = %+v, want one nudge", actions)
	}

	// The nudge is now in the history, dated when the executor wrote it.
	nudgedAt := launch.Add(2*time.Second + 10*time.Minute)
	f.events.lines["T-1"] = []string{"nudge p1"}
	f.events.nudges[nudgeKey("T-1", "p1")] = nudgedAt

	// The next tick, 30 seconds later, must not escalate: the silence that
	// earned the nudge is already old, so the escalate waits for another
	// StallAfter counted from the nudge itself.
	f.clock.now = nudgedAt.Add(30 * time.Second)
	if actions := watchdog.Evaluate(f.tick(t).Input); len(actions) != 0 {
		t.Fatalf("actions 30s after the nudge = %+v, want none", actions)
	}

	f.clock.now = nudgedAt.Add(10 * time.Minute)
	actions = watchdog.Evaluate(f.tick(t).Input)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions at the second threshold = %+v, want one escalate", actions)
	}
}

// TestObserverRowCUnknownNudgeTimeStillEscalates checks that a persistent
// nudge-time lookup failure cannot silence row c forever: the run falls back to
// LastOutput, so it escalates once the pane has been silent for StallAfter, and
// the observer keeps its warning about the failed lookup.
func TestObserverRowCUnknownNudgeTimeStillEscalates(t *testing.T) {
	launch := time.Date(2026, 11, 11, 11, 11, 44, 0, time.UTC)
	f := newObserverFixture(t, launch)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-reviewer", Pane: "p1", Started: launch}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	if actions := watchdog.Evaluate(f.tick(t).Input); len(actions) != 0 {
		t.Fatalf("actions at launch = %+v, want none", actions)
	}

	// The history records a nudge for this pane, but reading its time fails on
	// every tick. The run stays silent until StallAfter of silence since its
	// last output has passed, while the warning is kept on each tick.
	f.events.lines["T-1"] = []string{"nudge p1"}
	f.events.nudgeErr[nudgeKey("T-1", "p1")] = errors.New("event log unreadable")

	checkNoActionAndWarning := func(t *testing.T, at time.Time) {
		t.Helper()
		f.clock.now = at
		res := f.tick(t)
		if res.Runs[0].Counts.Nudges != 1 || !res.Runs[0].LastNudge.IsZero() {
			t.Fatalf("run at %v = %+v, want one nudge and a zero nudge time", at, res.Runs[0])
		}
		if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
			t.Fatalf("actions at %v = %+v, want none before StallAfter", at, actions)
		}
		warned := false
		for _, w := range res.Warnings {
			if strings.Contains(w, "nudge time") {
				warned = true
			}
		}
		if !warned {
			t.Fatalf("warnings at %v = %v, want one about the nudge time", at, res.Warnings)
		}
	}

	// Repeated failing lookups before the threshold: still no action.
	checkNoActionAndWarning(t, launch.Add(time.Minute))
	checkNoActionAndWarning(t, launch.Add(5*time.Minute))
	checkNoActionAndWarning(t, launch.Add(10*time.Minute-time.Second))

	f.clock.now = launch.Add(10 * time.Minute)
	res := f.tick(t)
	if res.Runs[0].Counts.Nudges != 1 || !res.Runs[0].LastNudge.IsZero() {
		t.Fatalf("run = %+v, want one nudge and a zero nudge time", res.Runs[0])
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions with an unknown nudge time = %+v, want one escalate", actions)
	}
	warned := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "nudge time") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("warnings = %v, want one about the nudge time", res.Warnings)
	}
}

// TestObserverDialogPathQuoting checks the folder-trust path rule: the path
// must equal the worktree, a quoted path may contain spaces, and anything
// ambiguous stays a plain choice.
func TestObserverDialogPathQuoting(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	w := testAbsPath("w", "T-1")
	wSpace := testAbsPath("w", "T 1")
	tests := []struct {
		name     string
		worktree string
		tail     string
		want     bool
	}{
		{"sibling in quotes", w, `trust "` + testAbsPath("w", "T-1 sibling") + `"`, false},
		{"sibling unquoted", w, "trust " + w + " sibling", false},
		{"quoted path with spaces equals worktree", wSpace, `trust "` + wSpace + `"`, true},
		{"subdirectory", w, "trust " + testAbsPath("w", "T-1", "sub"), false},
		{"path with spaces outside", w, `trust "` + testAbsPath("w", "T 2") + `"`, false},
		{"unbalanced opening quote", w, `trust "` + w, false},
		{"unbalanced trailing quote", w, `trust ` + w + `"`, false},
		{"unbalanced trailing single quote", w, "trust " + w + "'", false},
		{"unbalanced trailing backtick", w, "trust " + w + "`", false},
		{"unbalanced quote before path", w, `trust " ` + w, false},
		{"two paths", w, "trust " + w + " and " + testAbsPath("w", "T-2"), false},
		{"no path", w, "trust this folder", false},
		{"backticks", w, "trust `" + w + "`", true},
		{"single quotes", w, "trust '" + w + "'", true},
		{"trailing question mark", w, "trust " + w + "?", true},
		{"trailing period", w, "trust " + w + ".", true},
		{"quoted with trailing period", w, `trust "` + w + `".`, true},
		{"quoted with trailing question mark", w, `trust "` + w + `"?`, true},
		{"extra words after closing quote", w, `trust "` + w + `" now`, false},
		{"path equals worktree", w, "trust " + w, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newObserverFixture(t, now)
			f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now, Worktree: tt.worktree}}
			f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
			f.panes.tails["p1"] = tt.tail
			res := f.tick(t)
			q := res.Runs[0].Dialog
			if q == nil {
				t.Fatalf("dialog = nil for tail %q", tt.tail)
			}
			if tt.want {
				if q.Kind != "folder-trust" || q.Path != tt.worktree || q.Worktree != tt.worktree {
					t.Fatalf("dialog = %+v, want folder-trust for %q", q, tt.worktree)
				}
				return
			}
			if q.Kind != "choice" || q.Path != "" || q.Worktree != "" || q.Reversible {
				t.Fatalf("dialog = %+v, want a plain choice for tail %q", q, tt.tail)
			}
		})
	}
}

// TestObserverHistoryUnavailableEscalates checks that a run whose task history
// is unavailable gets exactly one escalate and no count-limited action, for an
// idle run and for a stalled working run.
func TestObserverHistoryUnavailableEscalates(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	for _, status := range []string{"idle", "working"} {
		t.Run(status, func(t *testing.T) {
			f := newObserverFixture(t, now)
			f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-time.Hour)}}
			f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: status}
			f.panes.tails["p1"] = "still here"
			f.events.err["T-1"] = errors.New("ledger busy")

			res := f.tick(t)
			if !res.Runs[0].HistoryUnavailable {
				t.Fatal("HistoryUnavailable = false with a failing event source")
			}
			actions := watchdog.Evaluate(res.Input)
			if len(actions) != 1 || actions[0].Kind != "escalate" || actions[0].Reason != "history unavailable" {
				t.Fatalf("actions = %+v, want one escalate for unavailable history", actions)
			}
		})
	}
}

// TestObserverHistoryUnavailableMissingPane checks that a missing pane with
// unavailable history escalates instead of relaunching.
func TestObserverHistoryUnavailableMissingPane(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now}}
	f.panes.states["p1"] = loop.PaneState{Exists: false, Status: "working"}
	f.events.err["T-1"] = errors.New("ledger busy")

	res := f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "escalate" || actions[0].Reason != "history unavailable" {
		t.Fatalf("actions = %+v, want one escalate for unavailable history", actions)
	}
}

// TestObserverMissingPaneWithHistoryRelaunches checks that a pane the source
// reported cleanly as missing is still relaunched when the history is
// available and the start window has passed.
func TestObserverMissingPaneWithHistoryRelaunches(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-2 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: false, Status: "working"}

	res := f.tick(t)
	if res.Runs[0].SourceError {
		t.Fatal("SourceError = true for a cleanly missing pane")
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "relaunch" {
		t.Fatalf("actions = %+v, want one relaunch", actions)
	}
}

// TestObserverSourceErrorNoAction checks that a pane-state source error gives
// no action for that run while a healthy run of another task is still
// evaluated normally.
func TestObserverSourceErrorNoAction(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-time.Hour)},
		{RunID: 2, Task: "T-2", Role: "code-writer", Pane: "p2", Started: now.Add(-time.Hour)},
	}
	f.panes.stateErr["p1"] = errors.New("herdr down")
	f.panes.states["p2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p2"] = "still here"

	res := f.tick(t)
	if !res.Runs[0].SourceError {
		t.Fatal("SourceError = false for a failing pane source")
	}
	if actions := watchdog.Evaluate(res.Input); len(actions) != 0 {
		t.Fatalf("actions on the first sighting = %+v, want none", actions)
	}

	// A full StallAfter of observed silence resumes the healthy run only.
	f.clock.now = now.Add(10 * time.Minute)
	res = f.tick(t)
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "resume" || actions[0].Task != "T-2" {
		t.Fatalf("actions = %+v, want one resume for T-2 only", actions)
	}
}

// TestObserverHistoryRecovers checks that the same run is evaluated normally
// once its history is available again.
func TestObserverHistoryRecovers(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-time.Hour)}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "still here"
	f.events.err["T-1"] = errors.New("ledger busy")

	res := f.tick(t)
	if actions := watchdog.Evaluate(res.Input); len(actions) != 1 || actions[0].Kind != "escalate" {
		t.Fatalf("actions = %+v, want one escalate while the history is unavailable", actions)
	}

	delete(f.events.err, "T-1")
	f.clock.now = now.Add(10 * time.Minute)
	res = f.tick(t)
	if res.Runs[0].HistoryUnavailable {
		t.Fatal("HistoryUnavailable = true after the history recovered")
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "resume" {
		t.Fatalf("actions = %+v, want one resume after recovery", actions)
	}
}

// TestObserverMissingPaneSkipsTail checks that a pane the source reported
// cleanly as absent is not asked for a tail: a pane_not_found tail error would
// otherwise suppress the row-a relaunch.
func TestObserverMissingPaneSkipsTail(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now.Add(-2 * time.Minute)}}
	f.panes.states["p1"] = loop.PaneState{Exists: false, Status: "working"}
	f.panes.tailErr["p1"] = errors.New("pane_not_found")

	res := f.tick(t)
	if f.panes.tailCalls != 0 {
		t.Fatalf("Tail calls = %d for a cleanly absent pane, want 0", f.panes.tailCalls)
	}
	if res.Runs[0].SourceError {
		t.Fatal("SourceError = true for a cleanly absent pane")
	}
	actions := watchdog.Evaluate(res.Input)
	if len(actions) != 1 || actions[0].Kind != "relaunch" {
		t.Fatalf("actions = %+v, want one relaunch", actions)
	}
}

// TestObserverPresentPaneReadsTail checks that a pane that exists is still
// asked for its tail.
func TestObserverPresentPaneReadsTail(t *testing.T) {
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: now}}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = "still here"

	f.tick(t)
	if f.panes.tailCalls != 1 {
		t.Fatalf("Tail calls = %d for a present pane, want 1", f.panes.tailCalls)
	}
}

// TestObserverManagerDoneCountsAsIdle: herdr reports done for a finished turn
// in an unfocused manager pane. The idle start is the first tick that saw it
// done, as it is for idle.
func TestObserverManagerDoneCountsAsIdle(t *testing.T) {
	t0 := time.Date(2026, 11, 12, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, t0)
	f.manager.configured = true
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "done"}
	f.tasks.n = 2

	res := f.tick(t)
	if !res.ManagerIdle || !res.ManagerIdleSince.Equal(t0) {
		t.Fatalf("done = idle %v since %v, want idle since %v", res.ManagerIdle, res.ManagerIdleSince, t0)
	}
}

// TestObserverUsesTheSeatsItIsGiven: the observer recognises the writer and the
// reviewer by the seat names its caller gives it, not by any name of its own.
func TestObserverUsesTheSeatsItIsGiven(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.obs.WithRoles("alt-writer", "alt-reviewer")
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "alt-writer", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-1", Role: "alt-reviewer", Pane: "p2", Started: now},
		{RunID: 3, Task: "T-2", Role: "code-reviewer", Pane: "p3", Started: now},
	}
	for _, p := range []string{"p1", "p2", "p3"} {
		f.panes.states[p] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	}
	f.reports.filed[reportKey("T-1", "reviewer")] = true
	res := f.tick(t)
	if !res.Runs[0].Writer || res.Runs[1].Writer {
		t.Errorf("Writer = %v, %v; want the alt-writer run only", res.Runs[0].Writer, res.Runs[1].Writer)
	}
	if !res.Runs[0].ReviewerActive {
		t.Error("the alt-writer run sees no running alt-reviewer")
	}
	if !res.Runs[1].ReportFiled {
		t.Error("the alt-reviewer run does not read its report under the reviewer role")
	}
	if res.Runs[2].Writer || res.Runs[2].ReviewerActive {
		t.Error("a run in a seat the observer was not given is treated as a writer or reviewer")
	}
}

// TestObserverTreatsEveryReviewerSeatAsAReviewer: a run in a second review seat
// is read like the first: its report is a review report, and while it runs the
// writer of its task sees an active review.
func TestObserverTreatsEveryReviewerSeatAsAReviewer(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	now := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	f.obs.WithRoles("w-seat", "rev-a", "rev-b")
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "w-seat", Pane: "p1", Started: now},
		{RunID: 2, Task: "T-1", Role: "rev-b", Pane: "p2", Started: now},
		{RunID: 3, Task: "T-2", Role: "other-writer", Pane: "p3", Started: now},
		{RunID: 4, Task: "T-2", Role: "reviewer", Pane: "p4", Started: now},
	}
	for _, p := range []string{"p1", "p2", "p3", "p4"} {
		f.panes.states[p] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	}
	f.reports.filed[reportKey("T-1", "reviewer")] = true
	res := f.tick(t)
	if !res.Runs[0].ReviewerActive {
		t.Error("the writer sees no active review while rev-b runs")
	}
	if !res.Runs[1].ReportFiled {
		t.Error("the rev-b run does not read its report under the reviewer role")
	}
	if !res.Runs[2].ReviewerActive {
		t.Error("the legacy role word reviewer no longer counts as a reviewer")
	}
	if res.Runs[0].ReportFiled {
		t.Error("a write seat run reads a review report as its own")
	}
}
