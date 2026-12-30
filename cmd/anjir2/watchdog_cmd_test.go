package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWatchdogIsRegistered proves the command is reachable without editing the
// commands map literal.
func TestWatchdogIsRegistered(t *testing.T) {
	if commands["watchdog"] == nil {
		t.Fatal("commands[watchdog] is nil")
	}
}

// TestWatchdogArgParsing proves the flags are checked before the repository is
// looked up: an extra argument and a non-positive interval are usage errors.
func TestWatchdogArgParsing(t *testing.T) {
	if err := cmdWatchdog(context.Background(), []string{"extra"}); err == nil ||
		!strings.Contains(err.Error(), "usage: anjir2 watchdog") {
		t.Errorf("extra argument: error = %v, want the usage line", err)
	}
	for _, interval := range []string{"0s", "-1s"} {
		err := cmdWatchdog(context.Background(), []string{"--interval", interval})
		if err == nil || !strings.Contains(err.Error(), "--interval") {
			t.Errorf("--interval %s: error = %v, want the interval refused", interval, err)
		}
	}
}

// TestWatchdogExitCodes proves the command exits 1 with the error text when it
// cannot run: a bad flag, a bad interval and a failed tick all fail closed.
func TestWatchdogExitCodes(t *testing.T) {
	for _, args := range [][]string{
		{"watchdog", "--nope"},
		{"watchdog", "--interval", "0s"},
		{"watchdog", "--once", "extra"},
	} {
		if code := execute(args); code != 1 {
			t.Errorf("execute(%v) = %d, want 1", args, code)
		}
	}
	// --once outside a repository fails the tick path with the error text.
	t.Chdir(t.TempDir())
	if code := execute([]string{"watchdog", "--once"}); code != 1 {
		t.Errorf("execute(watchdog --once) outside a repository = %d, want 1", code)
	}
}

// TestWatchdogUsageIsListed proves the top-level usage names the command.
func TestWatchdogUsageIsListed(t *testing.T) {
	if !strings.Contains(usage, "watchdog") {
		t.Fatal("usage does not mention watchdog")
	}
}

// TestWatchdogIdleExitFlag: --idle-exit takes a duration, refuses a negative
// one, and the usage line names it and --repo.
func TestWatchdogIdleExitFlag(t *testing.T) {
	err := cmdWatchdog(context.Background(), []string{"--idle-exit", "-1s"})
	if err == nil || !strings.Contains(err.Error(), "--idle-exit") {
		t.Errorf("--idle-exit -1s: error = %v, want the flag refused", err)
	}
	for _, want := range []string{"--idle-exit 15m", "--repo DIR"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
}

// TestRunUsageNamesNoWatchdog: the run usage lists the flag that turns the
// automatic watchdog off.
func TestRunUsageNamesNoWatchdog(t *testing.T) {
	if !strings.Contains(usage, "--no-watchdog") {
		t.Errorf("usage lacks --no-watchdog:\n%s", usage)
	}
}

// TestWatchdogStopRouting proves `watchdog stop` goes to the stop function
// (no ledger: not running, exit 0, nothing created) and any other positional
// stays the usage error.
func TestWatchdogStopRouting(t *testing.T) {
	repo := t.TempDir()
	if err := cmdWatchdog(context.Background(), []string{"stop", "--repo", repo}); err != nil {
		t.Errorf("stop without a ledger: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2")); err == nil {
		t.Error("stop created .anjir2")
	}
	for _, args := range [][]string{{"stop", "extra"}, {"start"}} {
		if err := cmdWatchdog(context.Background(), args); err == nil || !strings.Contains(err.Error(), "usage: anjir2 watchdog") {
			t.Errorf("%v: error = %v, want the usage line", args, err)
		}
	}
}
