//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// goroutineDump logs every goroutine's stack so a flake shows where it sat.
func goroutineDump(t *testing.T) {
	t.Helper()
	var buf [1 << 20]byte
	n := runtime.Stack(buf[:], true)
	if n == 0 {
		return
	}
	t.Log(string(buf[:n]))
}

// TestRulesNoticeFIFO: session start must not block when rules.toml is a named
// pipe a writer never opens.
func TestRulesNoticeFIFO(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "rules.toml"), 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan string, 1)
	go func() { done <- rulesNotice() }()
	select {
	case line := <-done:
		if !strings.Contains(line, "anjir2 rule ls") {
			t.Fatalf("rulesNotice = %q, want the one line naming anjir2 rule ls", line)
		}
	case <-time.After(200 * time.Millisecond):
		goroutineDump(t)
		t.Fatal("rulesNotice blocked on a FIFO")
	}
}

// noticeWithin runs rulesNotice and fails the test when it does not return
// within one second.
func noticeWithin(t *testing.T) string {
	t.Helper()
	done := make(chan string, 1)
	go func() { done <- rulesNotice() }()
	select {
	case line := <-done:
		return line
	case <-time.After(time.Second):
		goroutineDump(t)
		t.Fatal("rulesNotice did not return within 1s")
		return ""
	}
}

// TestRulesNoticeSwap: a rules path swapped between a symlink to a regular file
// and a symlink to a FIFO never makes session start hang.
func TestRulesNoticeSwap(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	regular := filepath.Join(dir, "regular.toml")
	if err := os.WriteFile(regular, []byte("[rules.a]\nseats = \"all\"\nwords = \"one\"\n"), 0o600); err != nil {
		t.Fatalf("write regular file: %v", err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	path := filepath.Join(dir, "rules.toml")
	next := filepath.Join(dir, "next")

	stop := make(chan struct{})
	swapped := make(chan struct{})
	go func() {
		defer close(swapped)
		for {
			select {
			case <-stop:
				return
			default:
			}
			for _, target := range []string{regular, fifo} {
				if err := os.Symlink(target, next); err != nil {
					return
				}
				if err := os.Rename(next, path); err != nil {
					return
				}
			}
		}
	}()

	deadline := time.Now().Add(time.Second)
	calls := 0
	for time.Now().Before(deadline) {
		line := noticeWithin(t)
		calls++
		if line != "" && !strings.Contains(line, "anjir2 rule ls") {
			t.Fatalf("rulesNotice during a swap = %q, want silence or the one line naming anjir2 rule ls", line)
		}
	}
	close(stop)
	<-swapped
	if calls == 0 {
		t.Fatal("no rulesNotice call ran during the swap")
	}
}
