//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestWatchdogSIGTERMReleasesTheLock proves SIGTERM stops the watchdog cleanly:
// the command returns nil and the single-instance claim is free again, so the
// next process starts at once.
func TestWatchdogSIGTERMReleasesTheLock(t *testing.T) {
	isolateGitConfig(t)
	t.Setenv("HERDR_PANE_ID", "")
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)

	ctx, stop := commandContext(&bytes.Buffer{})
	defer stop()
	done := make(chan error, 1)
	go func() {
		done <- cmdWatchdog(ctx, []string{"--interval", "10ms"})
	}()

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok, err := l.Setting("watchdog.lock"); err != nil {
			t.Fatalf("Setting: %v", err)
		} else if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the watchdog never took the lock")
		}
		time.Sleep(5 * time.Millisecond)
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cmdWatchdog after SIGTERM = %v, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the watchdog did not stop on SIGTERM")
	}
	if _, ok, err := l.Setting("watchdog.lock"); err != nil || ok {
		t.Fatalf("lock after SIGTERM: ok = %v, err = %v, want released", ok, err)
	}
}
