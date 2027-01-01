//go:build windows

package proc

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

// TestAliveEndedChildHandleOpen checks that an ended child reads as dead even
// while this test holds a SYNCHRONIZE handle to it, which lets OpenProcess
// succeed.
func TestAliveEndedChildHandleOpen(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start child: %v", err)
	}
	pid := cmd.Process.Pid
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatalf("OpenProcess(%d): %v", pid, err)
	}
	defer syscall.CloseHandle(h)
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait child: %v", err)
	}
	if Alive(pid) {
		t.Fatalf("Alive(%d) = true, want false for an ended child with a handle open", pid)
	}
}

// TestAliveOversizedPid checks that a pid above 32 bits is dead and is never
// truncated to a smaller pid.
func TestAliveOversizedPid(t *testing.T) {
	if strconv.IntSize < 64 {
		t.Skip("a pid over 32 bits needs a 64-bit int")
	}
	pid := int(uint64(os.Getpid()) + 1<<32)
	if Alive(pid) {
		t.Fatalf("Alive(%d) = true, want false for a pid over 32 bits", pid)
	}
}
