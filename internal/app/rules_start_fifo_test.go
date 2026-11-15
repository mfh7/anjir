//go:build !windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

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
		t.Fatal("rulesNotice blocked on a FIFO")
	}
}
