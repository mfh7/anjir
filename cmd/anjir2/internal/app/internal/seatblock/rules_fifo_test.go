//go:build !windows

package seatblock

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hangWait is how long a RulesNotice call may take before the test calls it a
// hang. A blocked FIFO open never returns, so a wide bound loses no strength,
// and a call slowed by a loaded machine (a brief check on 2026-11-27 waited over 1s) still passes.
const hangWait = 10 * time.Second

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
	go func() { done <- RulesNotice() }()
	select {
	case line := <-done:
		if !strings.Contains(line, "anjir2 rule ls") {
			t.Fatalf("RulesNotice = %q, want the one line naming anjir2 rule ls", line)
		}
	case <-time.After(hangWait):
		goroutineDump(t)
		t.Fatal("RulesNotice blocked on a FIFO")
	}
}

// noticeWithin waits for one RulesNotice result and fails the test when it does
// not arrive within hangWait.
func noticeWithin(t *testing.T, done <-chan string) string {
	t.Helper()
	select {
	case line := <-done:
		return line
	case <-time.After(hangWait):
		goroutineDump(t)
		t.Fatalf("RulesNotice did not return within %v", hangWait)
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

	type swap struct {
		target string
		done   chan struct{}
	}
	requests := make(chan swap)
	stop := make(chan struct{})
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		for {
			select {
			case <-stop:
				return
			case req := <-requests:
				if err := os.Symlink(req.target, next); err == nil {
					if err := os.Rename(next, path); err == nil {
						// 20 ms keeps the test's own rename churn from saturating the filesystem.
						time.Sleep(20 * time.Millisecond)
					}
				}
				close(req.done)
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-workerDone
	})

	results := make(chan string)
	stopNotice := make(chan struct{})
	go func() {
		for {
			select {
			case <-stopNotice:
				return
			default:
			}
			results <- RulesNotice()
		}
	}()
	t.Cleanup(func() { close(stopNotice) })

	deadline := time.Now().Add(time.Second)
	targets := []string{regular, fifo}
	calls := 0
	for i := 0; time.Now().Before(deadline); i++ {
		req := swap{target: targets[i%2], done: make(chan struct{})}
		requests <- req
		line := noticeWithin(t, results)
		<-req.done
		calls++
		if line != "" && !strings.Contains(line, "anjir2 rule ls") {
			t.Fatalf("RulesNotice during a swap = %q, want silence or the one line naming anjir2 rule ls", line)
		}
	}
	if calls == 0 {
		t.Fatal("no RulesNotice call ran during the swap")
	}
}
