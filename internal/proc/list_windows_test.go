//go:build windows

package proc

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestListChildCommandLine checks that the Windows list reads the command line
// of a child process as Windows holds it, with a space and a backslash
// unchanged, and reports the parent pid and a small elapsed time.
func TestListChildCommandLine(t *testing.T) {
	const arg = `arg with a space and a \ backslash`
	cmd := exec.Command(os.Args[0], "-test.run=^TestListChildHelper$", arg)
	cmd.Env = append(os.Environ(), "PROC_LIST_CHILD=1")
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start child: %v", err)
	}
	t.Cleanup(func() {
		stdin.Close()
		cmd.Wait()
	})
	procs, err := List(context.Background(), ExecRunner)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var child Proc
	found := false
	for _, p := range procs {
		if p.PID == cmd.Process.Pid {
			child = p
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("List did not include child pid %d", cmd.Process.Pid)
	}
	if !strings.Contains(child.Command, arg) {
		t.Errorf("child Command = %q, want it to hold %q", child.Command, arg)
	}
	if child.PPID != os.Getpid() {
		t.Errorf("child PPID = %d, want %d", child.PPID, os.Getpid())
	}
	if child.Elapsed < 0 || child.Elapsed >= time.Minute {
		t.Errorf("child Elapsed = %v, want 0 or more and under a minute", child.Elapsed)
	}
}

// TestListChildHelper is the child of TestListChildCommandLine: it stays alive
// until its stdin is closed.
func TestListChildHelper(t *testing.T) {
	if os.Getenv("PROC_LIST_CHILD") != "1" {
		t.Skip("helper for TestListChildCommandLine")
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}
