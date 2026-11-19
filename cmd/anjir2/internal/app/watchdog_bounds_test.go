package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// TestWatchdogStallIsMinutes proves the watchdog's stall bound is the project's
// stall_after_minutes in minutes. The single-instance lock's TTL is three stall
// bounds, so a 25 minute project holds a claim of about 75 minutes; a stall
// that lost its minute factor would fall back to the 30 minute default.
func TestWatchdogStallIsMinutes(t *testing.T) {
	repo := watchdogRepoStall(t, 25, "")
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- New(Opts{Herdr: &watchdogRunner{}}).Watchdog(ctx, repo, WatchdogOpts{Interval: time.Hour})
	}()

	var value string
	deadline := time.Now().Add(5 * time.Second)
	for {
		v, ok, err := l.Setting(loop.LockKey)
		if err != nil {
			t.Fatalf("Setting: %v", err)
		}
		if ok {
			value = v
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the watchdog never took the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}
	expiry, _, err := parseLockValue(value)
	if err != nil {
		t.Fatalf("parseLockValue(%q): %v", value, err)
	}
	ttl := time.Until(expiry)
	if ttl < 60*time.Minute || ttl > 90*time.Minute {
		t.Fatalf("lock TTL = %s, want about 75m (three 25m stall bounds)", ttl)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Watchdog: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watchdog did not stop")
	}
}

// failingLockStore is a lock store whose clean release fails, so the error path
// of cleanStop is reachable without a broken ledger.
type failingLockStore struct{}

func (failingLockStore) Claim(string, string, time.Duration) (bool, error) { return true, nil }
func (failingLockStore) RenewClaim(string, string, time.Duration) (bool, error) {
	return true, nil
}
func (failingLockStore) ReleaseClaim(string, string) (bool, error) { return true, nil }
func (failingLockStore) ReleaseClaimSetting(string, string, string) (bool, error) {
	return false, errors.New("release failed")
}
func (failingLockStore) Setting(string) (string, bool, error) { return "", false, nil }

// TestCleanStopSilentOnSuccess proves a clean stop whose release works writes
// nothing, and one whose release fails writes the one clear-the-heartbeat line.
func TestCleanStopSilentOnSuccess(t *testing.T) {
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
	var ok bytes.Buffer
	New(Opts{Stderr: &ok}).cleanStop(lock)
	if ok.Len() != 0 {
		t.Fatalf("stderr after a clean release = %q, want nothing", ok.String())
	}

	var failed bytes.Buffer
	New(Opts{Stderr: &failed}).cleanStop(loop.Lock{Key: loop.LockKey, Owner: "1:test", TTL: time.Minute, Store: failingLockStore{}})
	if !strings.Contains(failed.String(), "clear the heartbeat and release the lock") {
		t.Fatalf("stderr after a failed release = %q, want the clear-the-heartbeat line", failed.String())
	}
}

// TestDefaultClaudeHomeEnvAndFallback proves an inherited CLAUDE_CONFIG_DIR does
// not choose the home: both halves give <home>/.claude.
func TestDefaultClaudeHomeEnvAndFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "/custom/claude")
	if got, want := defaultClaudeHome(), filepath.Join(home, ".claude"); got != want {
		t.Fatalf("defaultClaudeHome with CLAUDE_CONFIG_DIR = %q, want %q", got, want)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if got, want := defaultClaudeHome(), filepath.Join(home, ".claude"); got != want {
		t.Fatalf("defaultClaudeHome without CLAUDE_CONFIG_DIR = %q, want %q", got, want)
	}
}

// TestHandoffDefaultAndOverride proves a zero Handoff gives the start claim's
// TTL and a positive one gives that value.
func TestHandoffDefaultAndOverride(t *testing.T) {
	if got := New(Opts{}).handoff(); got != watchdogStartClaimTTL {
		t.Fatalf("handoff with no override = %s, want %s", got, watchdogStartClaimTTL)
	}
	if got := New(Opts{Handoff: 7 * time.Second}).handoff(); got != 7*time.Second {
		t.Fatalf("handoff with an override = %s, want 7s", got)
	}
}

// TestWatchdogLogPathRelativeRepo proves a relative repository path gives the
// same log path as its absolute form.
func TestWatchdogLogPathRelativeRepo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	base := t.TempDir()
	t.Chdir(base)
	if err := os.Mkdir("repo", 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(base, "repo")
	relLog, err := watchdogLogPath("repo")
	if err != nil {
		t.Fatalf("watchdogLogPath(relative): %v", err)
	}
	absLog, err := watchdogLogPath(abs)
	if err != nil {
		t.Fatalf("watchdogLogPath(absolute): %v", err)
	}
	if relLog != absLog {
		t.Fatalf("relative log = %q, absolute log = %q; want the same path", relLog, absLog)
	}
}

// TestSameDirRelativePath proves sameDir of a relative path and its absolute
// form is true.
func TestSameDirRelativePath(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(base, "sub")
	if !sameDir("sub", abs) {
		t.Fatalf("sameDir(%q, %q) = false, want true", "sub", abs)
	}
}

// TestWatchdogStopDefaults proves a zero Stall loads the project's stall, and a
// zero Poll and Timeout use the 200ms and 10s defaults: the stop completes
// against the fakes and a zero timeout does not end the wait at once.
func TestWatchdogStopDefaults(t *testing.T) {
	t.Run("stall from the project", func(t *testing.T) {
		e := newStopEnv(t, true)
		if err := os.WriteFile(filepath.Join(e.repo, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\nstall_after_minutes = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		o := e.opts()
		o.Stall = 0
		o.Poll = time.Millisecond
		o.Timeout = 100 * time.Millisecond
		e.procs[0].Elapsed = 10 * time.Minute
		e.releaseAfter = 2
		if err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o); err != nil {
			t.Fatalf("WatchdogStop with a zero Stall = %v, want the project's 1m stall to accept the process", err)
		}
		if len(e.signals) != 1 {
			t.Fatalf("signals = %v, want one", e.signals)
		}
	})

	t.Run("poll default", func(t *testing.T) {
		e := newStopEnv(t, true)
		o := e.opts()
		o.Poll = 0
		o.Timeout = time.Second
		e.releaseAfter = 2
		if err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o); err != nil {
			t.Fatalf("WatchdogStop with a zero Poll = %v, want the 200ms default to complete", err)
		}
	})

	t.Run("timeout default", func(t *testing.T) {
		e := newStopEnv(t, true)
		o := e.opts()
		o.Poll = time.Millisecond
		o.Timeout = 0
		e.releaseAfter = 2
		if err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o); err != nil {
			t.Fatalf("WatchdogStop with a zero Timeout = %v, want the 10s default to complete", err)
		}
	})
}

// TestRepoArgsEdges proves a --repo at the very start of the remaining text and
// an empty value followed by " --flag" are both parsed exactly.
func TestRepoArgsEdges(t *testing.T) {
	if got := repoArgs(" --repo /a"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs at the start of the text = %v, want [/a]", got)
	}
	if got := repoArgs("anjir2 watchdog --repo  --dry-run"); len(got) != 1 || got[0] != "" {
		t.Fatalf("repoArgs with an empty value before --dry-run = %v, want one empty value", got)
	}
	if got := repoArgs("anjir2 watchdog --repo /a --dry-run"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs with a value before --dry-run = %v, want [/a]", got)
	}
}

// TestCutExactLength proves a string of exactly n bytes is returned whole and
// one byte longer is cut to n.
func TestCutExactLength(t *testing.T) {
	s := strings.Repeat("a", 10)
	if got := cut(s, 10); got != s {
		t.Fatalf("cut of exactly n = %q, want the whole string", got)
	}
	if got := cut(s+"b", 10); got != s {
		t.Fatalf("cut of n+1 = %q, want the first n bytes", got)
	}
}

// TestStopTaskDefaults proves a zero Poll and Timeout use the 200ms and 60s
// defaults: the stop completes against the fakes and is not cut at once.
func TestStopTaskDefaults(t *testing.T) {
	t.Run("poll default", func(t *testing.T) {
		e := newTaskStopEnv(t)
		e.workingClient(t)
		o := e.opts()
		o.Poll = 0
		o.Timeout = time.Second
		changed := make(chan struct{})
		e.onSignal = func(int, os.Signal) error {
			go func() {
				defer close(changed)
				time.Sleep(50 * time.Millisecond)
				_ = e.ledger.SetStatus(e.id, "stopped")
			}()
			return nil
		}
		err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o)
		<-changed
		if err != nil {
			t.Fatalf("StopTask with a zero Poll = %v, want the 200ms default to complete", err)
		}
	})

	t.Run("timeout default", func(t *testing.T) {
		e := newTaskStopEnv(t)
		e.workingClient(t)
		o := e.opts()
		o.Poll = time.Millisecond
		o.Timeout = 0
		changed := make(chan struct{})
		e.onSignal = func(int, os.Signal) error {
			go func() {
				defer close(changed)
				time.Sleep(50 * time.Millisecond)
				_ = e.ledger.SetStatus(e.id, "stopped")
			}()
			return nil
		}
		err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o)
		<-changed
		if err != nil {
			t.Fatalf("StopTask with a zero Timeout = %v, want the 60s default to complete", err)
		}
	})
}

// TestCheckStopProcTwoFieldCommand proves a command line of exactly two fields,
// "anjir2 run", is accepted and one field, "anjir2", is refused.
func TestCheckStopProcTwoFieldCommand(t *testing.T) {
	now := time.Now()
	procs := []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: "anjir2 run"}}
	if err := checkStopProc(procs, 1234, now, now); err != nil {
		t.Fatalf("checkStopProc with a two-field command = %v, want it accepted", err)
	}
	procs[0].Command = "anjir2"
	if err := checkStopProc(procs, 1234, now, now); err == nil {
		t.Fatal("checkStopProc with a one-field command = nil, want a refusal")
	}
}
