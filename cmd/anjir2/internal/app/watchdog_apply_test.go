package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeApplyStarter records every start instead of running a process, and
// answers with its err.
type fakeApplyStarter struct {
	specs []StartSpec
	err   error
}

func (f *fakeApplyStarter) StartApply(spec StartSpec) error {
	f.specs = append(f.specs, spec)
	return f.err
}

// applyIdleObserver returns an empty input every tick, so the idle test sees
// no busy run, open task or seat.
type applyIdleObserver struct{}

func (applyIdleObserver) Tick(context.Context) (loop.TickResult, error) {
	return loop.TickResult{}, nil
}

// applyClock is a loop.Clock the test moves by hand.
type applyClock struct{ now time.Time }

func (c *applyClock) Now() time.Time { return c.now }

// applyTestRepo is a clean git repository on main with one committed file and
// the anjir2 paths excluded, so an open ledger keeps it clean.
func applyTestRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "init", "-b", "main")
	gateGit(t, repo, "config", "user.name", "Test")
	gateGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "file.txt")
	gateGit(t, repo, "commit", "-m", "first")
	if err := ignoreAnjirFiles(repo); err != nil {
		t.Fatalf("ignoreAnjirFiles: %v", err)
	}
	return repo
}

// readyApplyTask makes a ready task with the ready line flow records.
func readyApplyTask(t *testing.T, l *ledger.Ledger) string {
	t.Helper()
	id, err := l.NewTask("apply", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "merge", "ready: verified abc, waits for a clean checkout"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// TestWatchdogLoopApplyOnlyInApplyMode: the loop carries the apply trigger only
// when the project's [land] mode is apply; every other mode, and a project
// built without Load (mode ""), keeps Apply nil.
func TestWatchdogLoopApplyOnlyInApplyMode(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if err := l.SetSetting(managerPaneKey, "p-mgr"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	a := New(Opts{Herdr: &watchdogRunner{}})

	for _, p := range []config.Project{
		{Land: config.Land{Mode: config.LandSquash}},
		{Land: config.Land{Mode: config.LandApply, ApplyTrigger: false}},
		{},
	} {
		for _, dry := range []bool{false, true} {
			lp := a.watchdogLoop(l, repo, p, WatchdogOpts{DryRun: dry})
			if lp.Apply != nil {
				t.Errorf("mode %q dry %v: Apply = %T, want nil", p.Land.Mode, dry, lp.Apply)
			}
		}
	}

	apply := config.Project{Land: config.Land{Mode: config.LandApply, ApplyTrigger: true}}
	for _, dry := range []bool{false, true} {
		lp := a.watchdogLoop(l, repo, apply, WatchdogOpts{DryRun: dry})
		tr, ok := lp.Apply.(*loop.ApplyTrigger)
		if !ok {
			t.Fatalf("dry %v: Apply = %T, want *loop.ApplyTrigger", dry, lp.Apply)
		}
		if tr.Source != l {
			t.Errorf("dry %v: Source = %v, want the ledger", dry, tr.Source)
		}
		if tr.Checkout != (checkoutProbe{repo: repo}) {
			t.Errorf("dry %v: Checkout = %#v, want the checkout probe of %s", dry, tr.Checkout, repo)
		}
		st, ok := tr.Starter.(applyTriggerStarter)
		if !ok {
			t.Fatalf("dry %v: Starter = %T, want an applyTriggerStarter", dry, tr.Starter)
		}
		if st.app != a || st.repo != repo || st.manager != "p-mgr" {
			t.Errorf("dry %v: starter = %#v, want the app, %s and the manager pane", dry, st, repo)
		}
		if tr.DryRun != dry {
			t.Errorf("Starter.DryRun = %v, want %v", tr.DryRun, dry)
		}
	}
}

// TestWatchdogApplyStarterSpec: the starter runs the binary's own continue in
// the main checkout, with the watchdog's environment and the manager pane as
// HERDR_PANE_ID, and its log beside the watchdog's log under the home.
func TestWatchdogApplyStarterSpec(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	fs := &fakeApplyStarter{}
	a := New(Opts{Herdr: &watchdogRunner{}, ApplyStarter: fs})

	if err := (applyTriggerStarter{app: a, repo: repo}).StartApply(context.Background(), "T-7"); err != nil {
		t.Fatalf("StartApply: %v", err)
	}
	if len(fs.specs) != 1 {
		t.Fatalf("started %d processes, want one", len(fs.specs))
	}
	spec := fs.specs[0]
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if want := []string{exe, "continue", "T-7"}; !slices.Equal(spec.Argv, want) {
		t.Errorf("Argv = %v, want %v", spec.Argv, want)
	}
	if spec.Dir != repo {
		t.Errorf("Dir = %q, want %q", spec.Dir, repo)
	}
	if !slices.Equal(spec.Env, os.Environ()) {
		t.Errorf("Env without a manager pane = %v, want the watchdog's environment", spec.Env)
	}
	wantLog, err := applyLogPath(repo, "T-7")
	if err != nil {
		t.Fatalf("applyLogPath: %v", err)
	}
	if spec.Log != wantLog {
		t.Errorf("Log = %q, want %q", spec.Log, wantLog)
	}
	if base := filepath.Base(spec.Log); base != "T-7.log" {
		t.Errorf("log base = %q, want T-7.log", base)
	}
	dir, err := repoLogPath(repo, "apply")
	if err != nil {
		t.Fatalf("repoLogPath: %v", err)
	}
	if got := filepath.Dir(spec.Log); got != dir {
		t.Errorf("log dir = %q, want %q", got, dir)
	}
	home := os.Getenv("HOME")
	if rel, err := filepath.Rel(home, spec.Log); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Errorf("log %q is not under the home %q", spec.Log, home)
	}
	if rel, err := filepath.Rel(repo, spec.Log); err == nil && !strings.HasPrefix(rel, "..") {
		t.Errorf("log %q is inside the repository %q", spec.Log, repo)
	}

	// The manager pane replaces the pane the watchdog inherited, once.
	t.Setenv("HERDR_PANE_ID", "p-old")
	fs.specs = nil
	if err := (applyTriggerStarter{app: a, repo: repo, manager: "p-mgr"}).StartApply(context.Background(), "T-7"); err != nil {
		t.Fatalf("StartApply with a manager pane: %v", err)
	}
	if len(fs.specs) != 1 {
		t.Fatalf("started %d processes, want one", len(fs.specs))
	}
	env := fs.specs[0].Env
	panes := 0
	for _, entry := range env {
		if strings.HasPrefix(entry, "HERDR_PANE_ID=") {
			panes++
			if entry != "HERDR_PANE_ID=p-mgr" {
				t.Errorf("pane entry = %q, want HERDR_PANE_ID=p-mgr", entry)
			}
		}
	}
	if panes != 1 {
		t.Errorf("%d HERDR_PANE_ID entries, want exactly one", panes)
	}
	kept := 0
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HERDR_PANE_ID=") {
			continue
		}
		kept++
		if !slices.Contains(env, entry) {
			t.Errorf("the environment lost %q", entry)
		}
	}
	if len(env) != kept+1 {
		t.Errorf("env has %d entries, want %d", len(env), kept+1)
	}

	// A start error comes back unchanged, for the trigger to wrap.
	fs.err = errors.New("boom")
	if err := (applyTriggerStarter{app: a, repo: repo}).StartApply(context.Background(), "T-7"); !errors.Is(err, fs.err) {
		t.Errorf("StartApply error = %v, want the starter's own error", err)
	}
}

// TestExecApplyStarterRefusesInsideATest: the real apply starter never starts a
// process when the guard says the process is under test, in both modes of the
// switch.
func TestExecApplyStarterRefusesInsideATest(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("ANJIR_UNDER_TEST", "")
	spec := StartSpec{Argv: []string{os.Args[0], "-test.run=^$"}, Dir: t.TempDir(), Log: filepath.Join(t.TempDir(), "log")}
	withUnderTest(t, true)
	if err := (ExecApplyStarter{}).StartApply(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("StartApply under test = %v, want the refusal", err)
	}
	// Child mode: not a test binary itself, marked by the variable.
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if err := (ExecApplyStarter{}).StartApply(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("StartApply in a child = %v, want the refusal", err)
	}
}

// TestWatchdogCheckoutProbe: the probe uses gitx.Clean, the rule flow's clean
// check uses: untracked files count, and a directory that is no repository is
// an error.
func TestWatchdogCheckoutProbe(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	probe := checkoutProbe{repo: repo}

	if clean, err := probe.Clean(context.Background()); err != nil || !clean {
		t.Fatalf("Clean = %v, %v; want a clean checkout", clean, err)
	}
	untracked := filepath.Join(repo, "untracked.txt")
	if err := os.WriteFile(untracked, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if clean, err := probe.Clean(context.Background()); err != nil || clean {
		t.Fatalf("Clean with an untracked file = %v, %v; want dirty", clean, err)
	}
	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if clean, err := probe.Clean(context.Background()); err != nil || clean {
		t.Fatalf("Clean with a modified file = %v, %v; want dirty", clean, err)
	}
	if _, err := (checkoutProbe{repo: t.TempDir()}).Clean(context.Background()); err == nil {
		t.Fatal("Clean of a directory that is no repository = nil, want an error")
	}
}

// TestWatchdogApplyTriggerStartsContinue: the wired trigger starts the continue
// of the ready task in a clean checkout, records no event, and starts nothing
// while the checkout is dirty.
func TestWatchdogApplyTriggerStartsContinue(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	id := readyApplyTask(t, l)
	before, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}

	fs := &fakeApplyStarter{}
	a := New(Opts{Herdr: &watchdogRunner{}, ApplyStarter: fs})
	apply := config.Project{Land: config.Land{Mode: config.LandApply, ApplyTrigger: true}}

	lp := a.watchdogLoop(l, repo, apply, WatchdogOpts{})
	if lp.Apply == nil {
		t.Fatal("the apply-mode loop has no apply trigger")
	}
	waiting, err := lp.Apply.Tick(context.Background(), time.Now())
	if err != nil || !waiting {
		t.Fatalf("Tick = %v, %v; want a waiting ready task", waiting, err)
	}
	if len(fs.specs) != 1 {
		t.Fatalf("started %d processes, want one", len(fs.specs))
	}
	if got, want := fs.specs[0].Argv[1:], []string{"continue", id}; !slices.Equal(got, want) {
		t.Errorf("argv[1:] = %v, want %v", got, want)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) != len(before) {
		t.Errorf("the task has %d events after the start, want the %d it had: the start records none", len(events), len(before))
	}

	// A dirty checkout is no start, and it is tried again next tick.
	if err := os.WriteFile(filepath.Join(repo, "untracked.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	lp = a.watchdogLoop(l, repo, apply, WatchdogOpts{})
	waiting, err = lp.Apply.Tick(context.Background(), time.Now())
	if err != nil || !waiting {
		t.Fatalf("Tick on a dirty checkout = %v, %v; want a waiting ready task", waiting, err)
	}
	if len(fs.specs) != 1 {
		t.Errorf("a dirty checkout started %d more processes, want none", len(fs.specs)-1)
	}
}

// TestWatchdogApplyTriggerDryRun: a dry-run watchdog records the would-apply
// row and starts nothing.
func TestWatchdogApplyTriggerDryRun(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	id := readyApplyTask(t, l)

	fs := &fakeApplyStarter{}
	a := New(Opts{Herdr: &watchdogRunner{}, ApplyStarter: fs})
	apply := config.Project{Land: config.Land{Mode: config.LandApply, ApplyTrigger: true}}

	lp := a.watchdogLoop(l, repo, apply, WatchdogOpts{DryRun: true})
	if lp.Apply == nil {
		t.Fatal("the dry-run apply-mode loop has no apply trigger")
	}
	waiting, err := lp.Apply.Tick(context.Background(), time.Now())
	if err != nil || !waiting {
		t.Fatalf("Tick = %v, %v; want a waiting ready task", waiting, err)
	}
	if len(fs.specs) != 0 {
		t.Errorf("a dry-run tick started %d processes, want none", len(fs.specs))
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) == 0 {
		t.Fatal("the dry-run tick recorded no event")
	}
	newest := events[len(events)-1]
	if newest.Kind != "watchdog" {
		t.Errorf("newest event kind = %q, want watchdog", newest.Kind)
	}
	if want := "would apply " + id + " [dry-run]"; newest.Line != want {
		t.Errorf("newest line = %q, want %q", newest.Line, want)
	}
}

// TestWatchdogApplyTriggerIdleExitsWithTriggerOff: apply_trigger = false leaves
// the trigger unwired, so a ready apply task does not keep the watchdog alive
// and the loop exits after its idle window; with the trigger on the same loop
// stays alive while the task waits.
func TestWatchdogApplyTriggerIdleExitsWithTriggerOff(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	readyApplyTask(t, l)

	now := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	build := func(enabled bool) (*loop.Loop, *applyClock) {
		a := New(Opts{Herdr: &watchdogRunner{}, ApplyStarter: &fakeApplyStarter{}})
		p := config.Project{Land: config.Land{Mode: config.LandApply, ApplyTrigger: enabled}}
		lp := a.watchdogLoop(l, repo, p, WatchdogOpts{})
		clock := &applyClock{now: now}
		lp.Observer = applyIdleObserver{}
		lp.Evaluate = func(watchdog.Input) []watchdog.Action { return nil }
		lp.Executor = nil
		lp.Heartbeat = nil
		lp.Architect = nil
		lp.Refresh = nil
		lp.SeatLive = nil
		lp.Clock = clock
		lp.IdleExit = 15 * time.Minute
		return lp, clock
	}

	off, offClock := build(false)
	if off.Apply != nil {
		t.Fatalf("apply_trigger=false: Apply = %T, want nil", off.Apply)
	}
	for _, at := range []time.Time{now, now.Add(14 * time.Minute)} {
		offClock.now = at
		if err := off.Tick(context.Background()); err != nil {
			t.Fatalf("trigger off tick at %s: %v", at, err)
		}
	}
	offClock.now = now.Add(15 * time.Minute)
	if err := off.Tick(context.Background()); !errors.Is(err, loop.ErrWatchdogIdle) {
		t.Fatalf("trigger off tick after the window = %v, want ErrWatchdogIdle", err)
	}

	on, onClock := build(true)
	if _, ok := on.Apply.(*loop.ApplyTrigger); !ok {
		t.Fatalf("apply_trigger=true: Apply = %T, want *loop.ApplyTrigger", on.Apply)
	}
	for _, at := range []time.Time{now, now.Add(15 * time.Minute), now.Add(time.Hour)} {
		onClock.now = at
		if err := on.Tick(context.Background()); err != nil {
			t.Fatalf("trigger on tick at %s: %v", at, err)
		}
	}
}

// TestWatchdogApplyTriggerHeldNotCandidate: apply wiring with a held ready task
// starts nothing, records no would-apply row in dry run, and still reports
// waiting.
func TestWatchdogApplyTriggerHeldNotCandidate(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := applyTestRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	id, err := l.NewTask("held", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := l.AddEvent(id, "merge", "ready: held abc, continue lands it as a squash commit"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	apply := config.Project{Land: config.Land{Mode: config.LandApply, ApplyTrigger: true}}
	for _, dry := range []bool{false, true} {
		fs := &fakeApplyStarter{}
		a := New(Opts{Herdr: &watchdogRunner{}, ApplyStarter: fs})
		lp := a.watchdogLoop(l, repo, apply, WatchdogOpts{DryRun: dry})
		if lp.Apply == nil {
			t.Fatalf("dry %v: the apply-mode loop has no apply trigger", dry)
		}
		waiting, err := lp.Apply.Tick(context.Background(), time.Now())
		if err != nil || !waiting {
			t.Fatalf("dry %v: Tick = %v, %v; want a waiting ready task", dry, waiting, err)
		}
		if len(fs.specs) != 0 {
			t.Errorf("dry %v: started %d processes, want none", dry, len(fs.specs))
		}
		events, err := l.Events(id)
		if err != nil {
			t.Fatalf("Events: %v", err)
		}
		if len(events) != 1 {
			t.Errorf("dry %v: held task has %d events, want 1 (no would-apply row)", dry, len(events))
		}
	}
}
