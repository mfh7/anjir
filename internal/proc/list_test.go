package proc

import (
	"context"
	"os"
	"testing"
)

// TestListThisProcess checks that the real list finds this test process with
// its own parent pid and a non-empty command.
func TestListThisProcess(t *testing.T) {
	procs, err := List(context.Background(), ExecRunner)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	pid := os.Getpid()
	var self Proc
	found := false
	for _, p := range procs {
		if p.PID == pid {
			self = p
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("List did not include this process (pid %d) among %d processes", pid, len(procs))
	}
	if self.PPID != os.Getppid() {
		t.Errorf("this process PPID = %d, want %d", self.PPID, os.Getppid())
	}
	if self.Command == "" {
		t.Errorf("this process Command is empty")
	}
}
