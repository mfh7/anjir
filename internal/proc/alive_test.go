package proc

import (
	"os"
	"os/exec"
	"testing"
)

// TestAliveThisProcess checks that this process reads as alive.
func TestAliveThisProcess(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Fatalf("Alive(%d) = false, want true for this process", os.Getpid())
	}
}

// TestAliveNonPositivePid checks that 0 and a negative pid name no process.
func TestAliveNonPositivePid(t *testing.T) {
	for _, pid := range []int{0, -1} {
		if Alive(pid) {
			t.Errorf("Alive(%d) = true, want false", pid)
		}
	}
}

// TestAliveEndedChild checks that a child that ended and was waited for reads
// as dead.
func TestAliveEndedChild(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start child: %v", err)
	}
	pid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait child: %v", err)
	}
	if Alive(pid) {
		t.Fatalf("Alive(%d) = true, want false for an ended child", pid)
	}
}
