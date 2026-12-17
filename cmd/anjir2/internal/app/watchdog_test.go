package app

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// watchdogRepo writes a project config with the given stall_after_minutes and
// returns the repository directory. Zero leaves the key out, so the config
// default (10 minutes) applies. An empty worktrees leaves the key out, so the
// config default applies.
func watchdogRepo(t *testing.T, worktrees string) string {
	t.Helper()
	return watchdogRepoStall(t, 0, worktrees)
}

// watchdogRepoStall writes a project config with a stall_after_minutes and a
// worktrees directory; a zero stall or an empty worktrees leaves that key out.
func watchdogRepoStall(t *testing.T, stallMinutes int, worktrees string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"true\"\n"
	if stallMinutes > 0 {
		content += fmt.Sprintf("stall_after_minutes = %d\n", stallMinutes)
	}
	if worktrees != "" {
		content += fmt.Sprintf("worktrees_dir = %q\n", worktrees)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// watchdogRunner is a herdr.Runner that records every call and answers pane
// get and pane read from fixed values.
type watchdogRunner struct {
	mu        sync.Mutex
	calls     [][]string
	paneState string
	tail      string
}

func (r *watchdogRunner) Run(_ context.Context, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, append([]string(nil), args...))
	if len(args) >= 2 && args[0] == "pane" && args[1] == "get" {
		return r.paneState, nil
	}
	if len(args) >= 2 && args[0] == "pane" && args[1] == "read" {
		return r.tail, nil
	}
	return "", nil
}

// countCalls counts the calls whose first two arguments are prefix.
func (r *watchdogRunner) countCalls(prefix ...string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, call := range r.calls {
		if len(call) < len(prefix) {
			continue
		}
		match := true
		for i, want := range prefix {
			if call[i] != want {
				match = false
				break
			}
		}
		if match {
			n++
		}
	}
	return n
}

// TestWatchdogStallThresholdComesFromTheProject proves the watchdog uses the
// project's stall_after_minutes, the same value the flow's live stall guard
// reads, and the 10 minute default when the key is absent. There is no second
// threshold: the loop and the observer get the one value.
func TestWatchdogStallThresholdComesFromTheProject(t *testing.T) {
	for _, tc := range []struct {
		name    string
		minutes int
		want    time.Duration
	}{
		{name: "default is 10 minutes", minutes: 0, want: 10 * time.Minute},
		{name: "project value", minutes: 25, want: 25 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := watchdogRepoStall(t, tc.minutes, "")
			p, err := config.Load(repo)
			if err != nil {
				t.Fatalf("config.Load: %v", err)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			defer l.Close()

			// The flow builds its live stall guard from the same expression.
			if got := time.Duration(p.StallAfterMinutes) * time.Minute; got != tc.want {
				t.Fatalf("project stall = %s, want %s", got, tc.want)
			}
			loop := New(Opts{Herdr: &watchdogRunner{}}).watchdogLoop(l, repo, p, WatchdogOpts{})
			if loop.StallAfter != tc.want {
				t.Fatalf("loop.StallAfter = %s, want %s", loop.StallAfter, tc.want)
			}
			res, err := loop.Observer.Tick(context.Background())
			if err != nil {
				t.Fatalf("observer Tick: %v", err)
			}
			if res.Input.StallAfter != tc.want {
				t.Fatalf("input.StallAfter = %s, want %s", res.Input.StallAfter, tc.want)
			}
		})
	}
}

// TestNoSecondStallThresholdConstant proves the watchdog code declares no
// threshold constant of its own: the only threshold is the project value.
func TestNoSecondStallThresholdConstant(t *testing.T) {
	for _, dir := range []string{".", "internal/watchdog", "internal/loop"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			path := filepath.Join(dir, name)
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			for _, decl := range f.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || (gen.Tok != token.CONST && gen.Tok != token.VAR) {
					continue
				}
				for _, spec := range gen.Specs {
					value, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for _, id := range value.Names {
						if strings.Contains(strings.ToLower(id.Name), "stall") {
							t.Errorf("%s declares %s: the stall threshold is the project's stall_after_minutes, not a constant", path, id.Name)
						}
					}
				}
			}
		}
	}
}

// TestWatchdogOnceCleanStopClearsTheHeartbeatAndReleasesTheLock runs one real
// tick over an empty ledger: the clean stop (--once is a clean stop) deletes
// the heartbeat setting and releases the single-instance claim, in that order,
// so the next run finds neither a stale heartbeat nor a held lock.
func TestWatchdogOnceCleanStopClearsTheHeartbeatAndReleasesTheLock(t *testing.T) {
	repo := watchdogRepo(t, "")
	runner := &watchdogRunner{}
	if err := New(Opts{Herdr: runner}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true}); err != nil {
		t.Fatalf("Watchdog: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if _, ok, err := l.Setting(loop.LockKey); err != nil || ok {
		t.Fatalf("lock still held: ok = %v, err = %v", ok, err)
	}
	if value, ok, err := l.Setting(loop.HeartbeatKey); err != nil || ok {
		t.Fatalf("heartbeat = %q, %v, %v; want it gone after a clean stop", value, ok, err)
	}
	if n := runner.countCalls("pane", "get"); n != 0 {
		t.Fatalf("pane get calls = %d, want none without a running run", n)
	}
}

// TestWatchdogCleanStopKeepsTheNewOwnersHeartbeat proves a process that lost
// the lock does not delete the heartbeat of the watchdog that took over, and
// does not release that watchdog's claim either.
func TestWatchdogCleanStopKeepsTheNewOwnersHeartbeat(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	// The new owner holds the lock and wrote its own heartbeat.
	if won, err := l.Claim(loop.LockKey, "999999:newtoken", time.Hour); err != nil || !won {
		t.Fatalf("Claim = %v, %v, want the new owner to win", won, err)
	}
	stamp := time.Now().UTC().Format(time.RFC3339)
	if err := l.SetSetting(loop.HeartbeatKey, stamp); err != nil {
		t.Fatal(err)
	}
	lost := loop.Lock{Key: loop.LockKey, Owner: "1:losttoken", TTL: time.Hour, Store: l}
	New(Opts{}).cleanStop(lost)

	if value, ok, err := l.Setting(loop.HeartbeatKey); err != nil || !ok || value != stamp {
		t.Fatalf("heartbeat = %q, %v, %v; want the new owner's stamp kept", value, ok, err)
	}
	if value, ok, err := l.Setting(loop.LockKey); err != nil || !ok || !strings.Contains(value, "999999:newtoken") {
		t.Fatalf("lock = %q, %v, %v; want the new owner's claim kept", value, ok, err)
	}
}

// TestWatchdogCleanStopClearsItsOwnHeartbeat is the positive half: the owner
// deletes its own heartbeat and then releases its own lock.
func TestWatchdogCleanStopClearsItsOwnHeartbeat(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	lock := loop.NewProcessLock(l, 10*time.Minute)
	if won, err := lock.Acquire(); err != nil || !won {
		t.Fatalf("Acquire = %v, %v, want the first claim to win", won, err)
	}
	if err := l.SetSetting(loop.HeartbeatKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	New(Opts{}).cleanStop(lock)

	if _, ok, err := l.Setting(loop.HeartbeatKey); err != nil || ok {
		t.Fatalf("heartbeat still set: ok = %v, err = %v", ok, err)
	}
	if _, ok, err := l.Setting(loop.LockKey); err != nil || ok {
		t.Fatalf("lock still held: ok = %v, err = %v", ok, err)
	}
}

// takeoverStore takes the claim over in the very moment the old owner asks for
// its clean stop: between the ownership test and the deletes, as a successor
// that claimed the key in that window. The read-then-delete implementation
// deletes the successor's heartbeat here; the atomic one does not.
type takeoverStore struct {
	*ledger.Ledger
	owner     string
	heartbeat string
}

func (s *takeoverStore) ReleaseClaimSetting(claimKey, oldOwner, settingKey string) (bool, error) {
	if err := s.Ledger.SetSetting(claimKey, s.owner); err != nil {
		return false, err
	}
	if err := s.Ledger.SetSetting(settingKey, s.heartbeat); err != nil {
		return false, err
	}
	return s.Ledger.ReleaseClaimSetting(claimKey, oldOwner, settingKey)
}

// TestWatchdogCleanStopSurvivesATakeoverDuringCleanup proves the takeover that
// happens DURING the clean stop, not only before it: the ownership test, the
// heartbeat delete and the claim release are one ledger step, so the old
// process cannot delete the heartbeat or the claim of the successor that took
// over in that window.
func TestWatchdogCleanStopSurvivesATakeoverDuringCleanup(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()

	// The old process holds the claim and its heartbeat.
	old := loop.Lock{Key: loop.LockKey, Owner: "1:oldtoken", TTL: time.Hour, Store: l}
	if won, err := old.Acquire(); err != nil || !won {
		t.Fatalf("Acquire = %v, %v, want the old owner to win", won, err)
	}
	if err := l.SetSetting(loop.HeartbeatKey, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}

	// The successor claims the lock and writes its own heartbeat right before
	// the old owner's cleanup statement runs.
	successorStamp := time.Now().UTC().Format(time.RFC3339)
	store := &takeoverStore{Ledger: l, owner: "999999:newtoken", heartbeat: successorStamp}
	old.Store = store
	New(Opts{}).cleanStop(old)

	if value, ok, err := l.Setting(loop.HeartbeatKey); err != nil || !ok || value != successorStamp {
		t.Fatalf("heartbeat = %q, %v, %v; want the successor's stamp kept", value, ok, err)
	}
	if value, ok, err := l.Setting(loop.LockKey); err != nil || !ok || !strings.Contains(value, "999999:newtoken") {
		t.Fatalf("lock = %q, %v, %v; want the successor's claim kept", value, ok, err)
	}
}

// TestWatchdogSecondProcessIsRefused proves a second watchdog on the same
// repository does not run: it names the pid that holds the claim.
func TestWatchdogSecondProcessIsRefused(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if won, err := l.Claim(loop.LockKey, "4242:token", time.Minute); err != nil || !won {
		t.Fatalf("Claim = %v, %v, want the first claim to win", won, err)
	}
	err = New(Opts{Herdr: &watchdogRunner{}}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true})
	if err == nil || !strings.Contains(err.Error(), "another watchdog is running (pid 4242)") {
		t.Fatalf("error = %v, want the pid of the holder", err)
	}
}

// TestWatchdogShutdownReleasesTheLock proves a stopped watchdog (SIGTERM and
// SIGINT cancel the command context) releases the claim, so the next process
// starts at once.
func TestWatchdogShutdownReleasesTheLock(t *testing.T) {
	repo := watchdogRepo(t, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- New(Opts{Herdr: &watchdogRunner{}}).Watchdog(ctx, repo, WatchdogOpts{Interval: 10 * time.Millisecond})
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok, err := l.Setting(loop.LockKey); err != nil {
			t.Fatalf("Setting: %v", err)
		} else if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the watchdog never took the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Watchdog after shutdown: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watchdog did not stop")
	}
	if _, ok, err := l.Setting(loop.LockKey); err != nil || ok {
		t.Fatalf("lock after shutdown: ok = %v, err = %v, want released", ok, err)
	}
	// The clean stop also clears the heartbeat, which the loop wrote on its tick.
	if value, ok, err := l.Setting(loop.HeartbeatKey); err != nil || ok {
		t.Fatalf("heartbeat after shutdown = %q, %v, %v; want it gone", value, ok, err)
	}
}

// TestHeartbeatSettingRoundTrip checks the real heartbeat store: an RFC3339
// UTC stamp in the ledger setting, and a clear error for a broken value.
func TestHeartbeatSettingRoundTrip(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	store := loop.NewHeartbeatSetting(l)
	if _, ok, err := store.Get(); err != nil || ok {
		t.Fatalf("Get on an empty ledger = %v, %v, want none", ok, err)
	}
	// A fraction proves the stamp is whole-second RFC3339, not RFC3339Nano.
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	if err := store.Set(now); err != nil {
		t.Fatalf("Set: %v", err)
	}
	value, _, err := l.Setting(loop.HeartbeatKey)
	if err != nil || value != "2026-01-02T03:04:05Z" {
		t.Fatalf("stored heartbeat = %q, %v, want the RFC3339 UTC stamp", value, err)
	}
	got, ok, err := store.Get()
	if err != nil || !ok || !got.Equal(now.Truncate(time.Second)) {
		t.Fatalf("Get = %v, %v, %v, want %v", got, ok, err, now.Truncate(time.Second))
	}
	if err := l.SetSetting(loop.HeartbeatKey, "yesterday"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Get(); err == nil {
		t.Fatal("Get accepted a broken heartbeat")
	}
}

// TestWatchdogResolvesTheRunWorktree drives the real command path over a temp
// ledger and a fake herdr: the run's worktree must come from the project's
// worktrees_dir, so a folder-trust dialog naming that worktree is answered by
// the rules decider with one Enter, while one naming a sibling directory is
// not answered at all.
func TestWatchdogResolvesTheRunWorktree(t *testing.T) {
	for _, tc := range []struct {
		name     string
		dialog   string
		wantKeys int
	}{
		{
			name:     "the run's own worktree is trusted",
			dialog:   "", // filled below
			wantKeys: 1,
		},
		{
			name:     "a sibling worktree is not trusted",
			dialog:   "", // filled below
			wantKeys: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			worktrees := t.TempDir()
			repo := watchdogRepo(t, worktrees)
			// The owner check resolves the repository's main worktree, so the repo is a git repo.
			if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v\n%s", err, out)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			defer l.Close()
			task, err := l.NewTask("blocked dialog", "one-shot", "b")
			if err != nil {
				t.Fatalf("NewTask: %v", err)
			}
			if _, err := l.StartRun(task, "code-writer", "pi", "m", "p1", ""); err != nil {
				t.Fatalf("StartRun: %v", err)
			}

			named := filepath.Join(worktrees, task)
			if tc.wantKeys == 0 {
				named = filepath.Join(worktrees, "T-99")
			}
			runner := &watchdogRunner{
				paneState: `{"result":{"pane":{"pane_id":"p1","cwd":"` + repo + `","agent_status":"blocked","agent":"claude"}}}`,
				tail:      "Do you trust the files in this folder?\n" + named + "\n",
			}
			if err := New(Opts{Herdr: runner}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true}); err != nil {
				t.Fatalf("Watchdog: %v", err)
			}
			events, err := l.Events(task)
			if err != nil {
				t.Fatalf("Events: %v", err)
			}
			keys := 0
			rules := 0
			for _, ev := range events {
				switch {
				case ev.Kind == "watchdog" && strings.HasPrefix(ev.Line, "decide p1:"):
					keys++
					if strings.Contains(ev.Line, "by rules") {
						rules++
					}
				}
			}
			if keys != tc.wantKeys {
				t.Fatalf("decide rows = %d, want %d (events %+v)", keys, tc.wantKeys, events)
			}
			if tc.wantKeys == 1 && rules != 1 {
				t.Fatalf("decided by %d rules rows, want 1", rules)
			}
			sends := runner.countCalls("agent", "send-keys")
			if sends != tc.wantKeys {
				t.Fatalf("send-keys calls = %d, want %d", sends, tc.wantKeys)
			}
		})
	}
}

// TestWatchdogRecordsItsMode: the watchdog writes watchdog.mode at start, so
// the board can show that a running watchdog is a dry-run one.
func TestWatchdogRecordsItsMode(t *testing.T) {
	for _, tt := range []struct {
		dry  bool
		want string
	}{{true, "dry-run"}, {false, "on"}} {
		repo := watchdogRepo(t, "")
		if err := New(Opts{Herdr: &watchdogRunner{}}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true, DryRun: tt.dry}); err != nil {
			t.Fatalf("Watchdog: %v", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		value, ok, err := l.Setting(watchdogModeKey)
		l.Close()
		if err != nil || !ok || value != tt.want {
			t.Errorf("watchdog.mode = %q, %v, %v; want %q", value, ok, err, tt.want)
		}
	}
}

// TestWatchdogLoopWiresRefresh proves the watchdog loop carries the refresh
// stage in every mode, dry-run included.
func TestWatchdogLoopWiresRefresh(t *testing.T) {
	repo := watchdogRepoStall(t, 0, "")
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	for _, dry := range []bool{false, true} {
		loop := New(Opts{Herdr: &watchdogRunner{}}).watchdogLoop(l, repo, p, WatchdogOpts{DryRun: dry})
		if loop.Refresh == nil {
			t.Fatalf("dry run %v: the watchdog loop has no refresh stage", dry)
		}
	}
}

// TestRefresherSeatsFromProject: the refresher takes the project's manager and
// architect roles and languages; a project without roles takes the built-in
// ones.
func TestRefresherSeatsFromProject(t *testing.T) {
	load := func(t *testing.T, toml string) config.Project {
		t.Helper()
		repo := t.TempDir()
		if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := config.Load(repo)
		if err != nil {
			t.Fatalf("config.Load: %v", err)
		}
		return p
	}
	project := load(t, "test_cmd = \"true\"\n"+
		"[seats.alt-manager]\nposition = \"M\"\nduties = \"d\"\ndoes = \"write\"\n"+
		"[seats.alt-architect]\nposition = \"A\"\nduties = \"d\"\ndoes = \"write\"\n"+
		"[roles]\nmanager = \"alt-manager\"\narchitect = \"alt-architect\"\n"+
		"[language]\nseats = \"English\"\nuser = \"Indonesian\"\n")
	want := refresher.Seats{Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: "alt-manager", ArchitectRole: "alt-architect", Language: "English", User: "Indonesian"}
	if got := refresherSeats(project); got != want {
		t.Errorf("refresherSeats with project roles = %+v, want %+v", got, want)
	}
	builtin := load(t, "test_cmd = \"true\"\n")
	want = refresher.Seats{Manager: managerPaneKey, Architect: architectPaneKey, ManagerRole: "manager", ArchitectRole: "architect", Language: "English"}
	if got := refresherSeats(builtin); got != want {
		t.Errorf("refresherSeats with built-in roles = %+v, want %+v", got, want)
	}
}

// TestWatchdogStoresItsTickInterval: the watchdog writes its own --interval to
// the ledger for the board's heartbeat colour; without one the setting is empty.
func TestWatchdogStoresItsTickInterval(t *testing.T) {
	for _, c := range []struct {
		in   time.Duration
		want string
	}{{10 * time.Second, "10s"}, {0, ""}} {
		repo := watchdogRepo(t, "")
		if err := New(Opts{Herdr: &watchdogRunner{}}).Watchdog(context.Background(), repo, WatchdogOpts{Once: true, Interval: c.in}); err != nil {
			t.Fatalf("Watchdog: %v", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		v, ok, err := l.Setting(watchdogstate.WatchdogIntervalKey)
		l.Close()
		if err != nil || !ok || v != c.want {
			t.Errorf("interval %v: setting = %q, %v, %v; want %q", c.in, v, ok, err, c.want)
		}
	}
}
