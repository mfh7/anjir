package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// fakeStarter records every start instead of running a process. onStart runs
// inside Start, so a test can model a child that becomes visible.
type fakeStarter struct {
	mu      sync.Mutex
	specs   []StartSpec
	err     error
	onStart func()
}

func (f *fakeStarter) Start(spec StartSpec) error {
	f.mu.Lock()
	f.specs = append(f.specs, spec)
	err := f.err
	onStart := f.onStart
	f.mu.Unlock()
	if onStart != nil {
		onStart()
	}
	return err
}

func (f *fakeStarter) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.specs)
}

func (f *fakeStarter) last(t *testing.T) StartSpec {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.specs) == 0 {
		t.Fatal("the starter was not called")
	}
	return f.specs[len(f.specs)-1]
}

// startRepo is a repository with an open ledger and its own home directory, so
// the log path never reaches the real user's home.
func startRepo(t *testing.T) (string, *ledger.Ledger) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return repo, l
}

// TestDecideStartTable is the start decision: the setting, the flag, herdr,
// the lock and the heartbeat each decide on their own, and anything unknown
// starts nothing. "A watchdog is running" is the lock held by a live process:
// a fresh heartbeat alone, a dead owner, a lapsed claim and an unparsable owner
// all start one. (The lock of the previous ticket makes a second watchdog exit
// harmlessly if that reading is wrong, so the decision fails toward watching.)
func TestDecideStartTable(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	fresh := watchdogstate.WatchdogState{Last: now.Add(-time.Minute), HasHeartbeat: true}
	stale := watchdogstate.WatchdogState{Last: now.Add(-11 * time.Minute), HasHeartbeat: true, Stale: true}
	live := watchdogstate.WatchdogState{LockPID: 42, LockHeld: true}
	tests := []struct {
		name string
		in   startInput
		want string
	}{
		{"on, no watchdog", startInput{pane: "w8:pA", mode: watchdog.ModeOn}, watchdog.ModeOn},
		{"dry-run", startInput{pane: "w8:pA", mode: watchdog.ModeDryRun}, watchdog.ModeDryRun},
		{"off setting", startInput{pane: "w8:pA", mode: watchdog.ModeOff}, ""},
		{"unknown setting", startInput{pane: "w8:pA", mode: "sometimes"}, ""},
		{"no-watchdog flag", startInput{noFlag: true, pane: "w8:pA", mode: watchdog.ModeOn}, ""},
		{"not inside herdr", startInput{mode: watchdog.ModeOn}, ""},
		{"fresh heartbeat, no lock, starts", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: fresh}, watchdog.ModeOn},
		{"stale heartbeat", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: stale}, watchdog.ModeOn},
		{"zero heartbeat", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{}}, watchdog.ModeOn},
		{"lock held by a live pid", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: live}, ""},
		{"lock held by a dead pid starts", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{LockPID: 42}}, watchdog.ModeOn},
		{"expired lock starts", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{LockPID: 42, LockHeld: false}}, watchdog.ModeOn},
		{"unparsable owner starts", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{}}, watchdog.ModeOn},
		{"stale heartbeat but lock held", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{Last: stale.Last, HasHeartbeat: true, Stale: true, LockHeld: true}}, ""},
		{"fresh heartbeat and a held lock", startInput{pane: "w8:pA", mode: watchdog.ModeOn, state: watchdogstate.WatchdogState{Last: fresh.Last, HasHeartbeat: true, LockPID: 42, LockHeld: true}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := decideStart(tt.in); got != tt.want {
				t.Errorf("decideStart(%+v) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// startOpts is the App of a test: a fake starter and a captured stderr. The
// handoff is short, because a fake child never writes a heartbeat.
func startOpts(st Starter) (Opts, *bytes.Buffer) {
	stderr := &bytes.Buffer{}
	return Opts{Starter: st, Stderr: stderr, Handoff: 50 * time.Millisecond}, stderr
}

// ensure runs ensureWatchdog for the repository and returns the starter.
func ensure(t *testing.T, opts Opts, repo string, l *ledger.Ledger, pane string, stall time.Duration) *fakeStarter {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", pane)
	fake, _ := opts.Starter.(*fakeStarter)
	a := New(opts)
	a.ensureWatchdog(l, repo, "/x/anjir2", stall)
	return fake
}

// TestEnsureWatchdogStartsAndWritesNothingInsideTheRepo: a repository with no
// heartbeat gets one detached start whose log is outside the repository.
func TestEnsureWatchdogStartsAndWritesNothingInsideTheRepo(t *testing.T) {
	repo, l := startRepo(t)
	fake := &fakeStarter{}
	opts, stderr := startOpts(fake)
	ensure(t, opts, repo, l, "w8:pA", 10*time.Minute)

	if got := fake.count(); got != 1 {
		t.Fatalf("starts = %d, want 1 (stderr %q)", got, stderr.String())
	}
	spec := fake.last(t)
	if spec.Dir != repo {
		t.Errorf("dir = %q, want %q", spec.Dir, repo)
	}
	if len(spec.Argv) != 4 || spec.Argv[1] != "watchdog" || spec.Argv[2] != "--repo" || spec.Argv[3] != repo {
		t.Errorf("argv = %v, want [exe watchdog --repo %s]", spec.Argv, repo)
	}
	if !filepath.IsAbs(spec.Log) {
		t.Errorf("log %q is not absolute", spec.Log)
	}
	if strings.HasPrefix(spec.Log, repo) {
		t.Errorf("log %q is inside the repository", spec.Log)
	}
	if err := os.MkdirAll(filepath.Dir(spec.Log), 0o755); err != nil {
		t.Fatal(err)
	}
	// The fake wrote nothing; the log path is the starter's to create, so only
	// the repository's cleanliness is asserted here.
	if _, err := os.Stat(spec.Log); err == nil {
		t.Errorf("log %q exists although the fake starter ran nothing", spec.Log)
	}
	// The only file the ledger writes is gitignored, and nothing else appeared.
	entries, err := os.ReadDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != ".anjir2" {
			t.Errorf("start created %q inside the repository", e.Name())
		}
	}
}

// ownerLivePID is the pid the start-decision tests treat as alive, so a dead
// owner and a live one are deterministic without depending on a real pid.
const ownerLivePID = 777888

// ownerAlive is the injected liveness check: only ownerLivePID is alive.
func ownerAlive(pid int) bool { return pid == ownerLivePID }

// TestEnsureWatchdogDecisionOnTheLedger drives the decision with real ledger
// rows: off, the flag, no pane and a lock held by a live process start nothing.
// A fresh or stale heartbeat without that lock, a lapsed lock, the lock of a
// dead pid and an unparsable owner all start one: a heartbeat alone is not a
// running watchdog.
func TestEnsureWatchdogDecisionOnTheLedger(t *testing.T) {
	stall := 10 * time.Minute
	live := lockValue(time.Now().Add(time.Hour), ownerLivePID)
	tests := []struct {
		name      string
		setting   string
		heartbeat time.Time
		lock      string
		pane      string
		noFlag    bool
		want      int
		wantLog   string
	}{
		{name: "off setting", setting: "off", pane: "w8:pA", want: 0},
		{name: "flag", setting: "on", pane: "w8:pA", noFlag: true, want: 0},
		{name: "not inside herdr", setting: "on", want: 0},
		{name: "no heartbeat", setting: "on", pane: "w8:pA", want: 1},
		{name: "fresh heartbeat without a lock starts", setting: "on", heartbeat: time.Now().Add(-time.Minute), pane: "w8:pA", want: 1},
		{name: "stale heartbeat", setting: "on", heartbeat: time.Now().Add(-time.Hour), pane: "w8:pA", want: 1},
		{name: "fresh heartbeat and a live lock", setting: "on", heartbeat: time.Now().Add(-time.Minute), lock: live, pane: "w8:pA", want: 0},
		{name: "dry-run", setting: "dry-run", pane: "w8:pA", want: 1, wantLog: "--dry-run"},
		{name: "on has no dry-run flag", setting: "on", pane: "w8:pA", want: 1},
		{name: "invalid setting", setting: "sometimes", pane: "w8:pA", want: 0, wantLog: "must be on, dry-run or off"},
		{name: "lock held by a live pid", setting: "on", lock: live, pane: "w8:pA", want: 0},
		{name: "lock lapsed", setting: "on", lock: lockValue(time.Now().Add(-time.Hour), ownerLivePID), pane: "w8:pA", want: 1},
		{name: "lock of a dead pid starts", setting: "on", lock: lockValue(time.Now().Add(time.Hour), 4194304), pane: "w8:pA", want: 1},
		{name: "unparsable owner starts", setting: "on", lock: "not-a-lock", pane: "w8:pA", want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, l := startRepo(t)
			if tt.setting != "" {
				if err := l.SetSetting("watchdog", tt.setting); err != nil {
					t.Fatal(err)
				}
			}
			if !tt.heartbeat.IsZero() {
				if err := l.SetSetting("watchdog.heartbeat", tt.heartbeat.UTC().Format(time.RFC3339)); err != nil {
					t.Fatal(err)
				}
			}
			if tt.lock != "" {
				if err := l.SetSetting("watchdog.lock", tt.lock); err != nil {
					t.Fatal(err)
				}
			}
			fake := &fakeStarter{}
			opts, stderr := startOpts(fake)
			opts.NoWatchdog = tt.noFlag
			opts.Alive = ownerAlive
			got := ensure(t, opts, repo, l, tt.pane, stall)
			if n := got.count(); n != tt.want {
				t.Fatalf("starts = %d, want %d (stderr %q)", n, tt.want, stderr.String())
			}
			if tt.wantLog == "" {
				return
			}
			argv := ""
			if got.count() > 0 {
				argv = strings.Join(got.last(t).Argv, " ")
			}
			if !strings.Contains(argv, tt.wantLog) && !strings.Contains(stderr.String(), tt.wantLog) {
				t.Errorf("argv %q and stderr %q lack %q", argv, stderr.String(), tt.wantLog)
			}
		})
	}
}

// TestCleanStopThenStartStartsAWatchingWatchdog is the live bug of
// 2026-11-11: a watchdog stopped with SIGTERM (clean stop) left a fresh
// heartbeat, and the next run saw it and did not start a watchdog. After the
// fix the clean stop leaves no heartbeat, the board says "not running", and
// the run starts one.
func TestCleanStopThenStartStartsAWatchingWatchdog(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if err := New(Opts{Herdr: &watchdogRunner{}}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true}); err != nil {
		t.Fatalf("Watchdog: %v", err)
	}

	// The board reads the ledger after the clean stop: not running.
	now := time.Now()
	if state := watchdogstate.ReadWatchdog(l, now, 10*time.Minute); state.Running() {
		t.Fatalf("watchdog state after a clean stop = %+v, want not running", state)
	}
	if line := watchdogstate.ReadWatchdog(l, now, 10*time.Minute).Status(now).Line; line != "watchdog: not running" {
		t.Errorf("board line after a clean stop = %q, want %q", line, "watchdog: not running")
	}

	// A fresh heartbeat with no lock (the stamp the old build left behind) is
	// still not a running watchdog for the board or for the start decision.
	if err := l.SetSetting(loop.HeartbeatKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if line := watchdogstate.ReadWatchdog(l, now, 10*time.Minute).Status(now).Line; line != "watchdog: not running" {
		t.Errorf("board line with a fresh heartbeat and no lock = %q, want %q", line, "watchdog: not running")
	}

	// The next run starts a watchdog, because no lock is held.
	fake := &fakeStarter{}
	opts, stderr := startOpts(fake)
	got := ensure(t, opts, repo, l, "w8:pA", 10*time.Minute)
	if n := got.count(); n != 1 {
		t.Fatalf("starts after a clean stop = %d, want 1 (stderr %q)", n, stderr.String())
	}
}

// TestBoardLineAfterACrashIsStale: a crash (kill -9) leaves the heartbeat, so
// the board still says a watchdog is not running and marks it stale once the
// stall bound passed. That stale heartbeat is what the next watchdog's gap
// notice reports.
func TestBoardLineAfterACrashIsStale(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if err := l.SetSetting(loop.HeartbeatKey, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	state := watchdogstate.ReadWatchdog(l, now, 10*time.Minute)
	if state.Running() {
		t.Fatalf("watchdog state with a stale heartbeat = %+v, want not running", state)
	}
	status := state.Status(now)
	if !status.Stale || !strings.HasPrefix(status.Line, "watchdog: stale (heartbeat 1h00m ago)") {
		t.Errorf("board line = %+v, want a stale line for the crashed watchdog", status)
	}
}

// lockValue is a lock claim the way the lock stores it.
func lockValue(expiry time.Time, pid int) string {
	return strconv.FormatInt(expiry.Unix(), 10) + ":" + strconv.Itoa(pid) + ":token"
}

// TestEnsureWatchdogStartFailureIsOneLine: a starter that fails prints one
// line and starts nothing, and ensureWatchdog itself does not fail a run.
func TestEnsureWatchdogStartFailureIsOneLine(t *testing.T) {
	repo, l := startRepo(t)
	fake := &fakeStarter{err: os.ErrPermission}
	opts, stderr := startOpts(fake)
	ensure(t, opts, repo, l, "w8:pA", 10*time.Minute)

	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "anjir2: watchdog: ") {
		t.Fatalf("stderr = %q, want exactly one anjir2: watchdog: line", stderr.String())
	}
}

// TestEnsureWatchdogConcurrentStart: many runs starting together start one
// watchdog. The fake child becomes visible by taking watchdog.lock on Start.
func TestEnsureWatchdogConcurrentStart(t *testing.T) {
	repo, l := startRepo(t)
	const n = 12
	fake := &fakeStarter{onStart: func() {
		if _, err := l.Claim(loop.LockKey, fmt.Sprintf("%d:fakechild", os.Getpid()), time.Hour); err != nil {
			t.Error(err)
		}
	}}
	opts, _ := startOpts(fake)
	opts.Alive = func(int) bool { return true }
	opts.Handoff = 200 * time.Millisecond
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a := New(opts)

	start := make(chan struct{})
	done := make(chan struct{}, n)
	for range n {
		go func() {
			<-start
			l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
			if err != nil {
				t.Error(err)
				done <- struct{}{}
				return
			}
			defer l.Close()
			a.ensureWatchdog(l, repo, "/x/anjir2", 10*time.Minute)
			done <- struct{}{}
		}()
	}
	close(start)
	for range n {
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("a run never returned")
		}
	}
	if got := fake.count(); got != 1 {
		t.Fatalf("starts = %d, want exactly 1", got)
	}
}

// TestEnsureWatchdogHandoffKeepsTheClaim: the start claim held for the 5 s
// handoff stops the second run, not the heartbeat.
func TestEnsureWatchdogHandoffKeepsTheClaim(t *testing.T) {
	repo, l := startRepo(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	// The fake child writes a heartbeat 100ms after Start, in its own
	// goroutine, the way a real watchdog does on its first tick.
	fake := &fakeStarter{onStart: func() {
		go func() {
			time.Sleep(100 * time.Millisecond)
			_ = l.SetSetting(loop.HeartbeatKey, time.Now().UTC().Format(time.RFC3339))
		}()
	}}
	opts, _ := startOpts(fake)
	opts.Handoff = 5 * time.Second
	a := New(opts)

	first := make(chan struct{})
	go func() {
		a.ensureWatchdog(l, repo, "/x/anjir2", 10*time.Minute)
		close(first)
	}()
	time.Sleep(20 * time.Millisecond)
	a.ensureWatchdog(l, repo, "/x/anjir2", 10*time.Minute)
	<-first
	if got := fake.count(); got != 1 {
		t.Fatalf("starts = %d, want 1: the claim was released before the child took over", got)
	}
}

// TestWatchdogStartSpecLogPath: the log path is outside the repository and
// stable for one repository, and different for another.
func TestWatchdogStartSpecLogPath(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	repo := filepath.Join(t.TempDir(), "one")
	other := filepath.Join(t.TempDir(), "two")

	spec, err := watchdogStartSpec("/x/anjir2", repo, watchdog.ModeOn, nil)
	if err != nil {
		t.Fatalf("watchdogStartSpec: %v", err)
	}
	if !strings.HasPrefix(spec.Log, filepath.Join(home, watchdogLogDir)) {
		t.Errorf("log = %q, want it under %q", spec.Log, filepath.Join(home, watchdogLogDir))
	}
	if strings.Contains(spec.Log, repo) || strings.HasPrefix(spec.Log, repo) {
		t.Errorf("log %q carries the repository path", spec.Log)
	}
	again, err := watchdogStartSpec("/x/anjir2", repo, watchdog.ModeOn, nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Log != spec.Log {
		t.Errorf("log for the same repo changed: %q then %q", spec.Log, again.Log)
	}
	otherSpec, err := watchdogStartSpec("/x/anjir2", other, watchdog.ModeOn, nil)
	if err != nil {
		t.Fatal(err)
	}
	if otherSpec.Log == spec.Log {
		t.Errorf("two repositories share the log %q", spec.Log)
	}
}

// TestWatchdogStartSpecDryRun: the dry-run mode adds --dry-run and the on mode
// does not.
func TestWatchdogStartSpecDryRun(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := t.TempDir()
	dry, err := watchdogStartSpec("/x/anjir2", repo, watchdog.ModeDryRun, []string{"HOME=/h"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(dry.Argv, " "); got != "/x/anjir2 watchdog --repo "+repo+" --dry-run" {
		t.Errorf("dry-run argv = %q", got)
	}
	if len(dry.Env) != 1 || dry.Env[0] != "HOME=/h" {
		t.Errorf("env = %v, want the run's environment", dry.Env)
	}
	on, err := watchdogStartSpec("/x/anjir2", repo, watchdog.ModeOn, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(on.Argv, " "), "--dry-run") {
		t.Errorf("on argv = %v, want no --dry-run", on.Argv)
	}
}

// TestWatchdogLogPathRefusesInsideRepo: a home directory inside the repository
// is refused, so a start can never dirty the repository.
func TestWatchdogLogPathRefusesInsideRepo(t *testing.T) {
	repo := t.TempDir()
	testenv.Home(t, filepath.Join(repo, "home"))
	if path, err := watchdogLogPath(repo); err == nil {
		t.Fatalf("watchdogLogPath = %q, want the inside-the-repository refusal", path)
	}
}

// TestExecStarterCommandIsDetached: the command the real starter builds runs
// in its own session, reads no stdin, writes both output streams to the log,
// and works in the repository. It is built but never started.
func TestExecStarterCommandIsDetached(t *testing.T) {
	testenv.Home(t, t.TempDir())
	repo := t.TempDir()
	log := filepath.Join(t.TempDir(), "logs", "watchdog.log")
	spec := StartSpec{Argv: []string{"/x/anjir2", "watchdog", "--repo", repo}, Dir: repo, Env: []string{"HOME=/h"}, Log: log}
	cmd, f, err := startCommand(spec)
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}
	defer f.Close()
	if cmd.Stdin != nil {
		t.Errorf("Stdin = %v, want nil (the child reads /dev/null)", cmd.Stdin)
	}
	if cmd.Stdout != f || cmd.Stderr != f {
		t.Errorf("stdout/stderr = %v/%v, want the log file", cmd.Stdout, cmd.Stderr)
	}
	if cmd.Dir != repo {
		t.Errorf("Dir = %q, want %q", cmd.Dir, repo)
	}
	if strings.Join(cmd.Args, " ") != strings.Join(spec.Argv, " ") {
		t.Errorf("argv = %v, want %v", cmd.Args, spec.Argv)
	}
	if len(cmd.Env) != 1 || cmd.Env[0] != "HOME=/h" {
		t.Errorf("env = %v, want the run's environment", cmd.Env)
	}
	info, err := os.Stat(log)
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	if perm := info.Mode().Perm(); !testenv.HasPerm(info, 0o644) {
		t.Errorf("log mode = %v, want 0644", perm)
	}
	if dir, err := os.Stat(filepath.Dir(log)); err != nil || !testenv.HasPerm(dir, 0o755) {
		t.Errorf("log directory = %v, %v; want mode 0755", dir, err)
	}
}

// TestExecStarterRefusesInsideATest: the real starter never starts a process
// when the guard says the process is under test, in both modes of the switch.
func TestExecStarterRefusesInsideATest(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("ANJIR_UNDER_TEST", "")
	spec := StartSpec{Argv: []string{os.Args[0], "-test.run=^$"}, Dir: t.TempDir(), Log: filepath.Join(t.TempDir(), "log")}
	withUnderTest(t, true)
	if err := (ExecStarter{}).Start(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("Start under test = %v, want the refusal", err)
	}
	// Child mode: not a test binary itself, marked by the variable.
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if err := (ExecStarter{}).Start(spec); err == nil || !strings.Contains(err.Error(), "refusing to start a process") {
		t.Fatalf("Start in a child = %v, want the refusal", err)
	}
}
