//go:build unix

package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestKillGateTreeKillsDescendants: a child in its own process group and the
// gate pid itself are both gone after killGateTree. The gate pid is not a group
// leader here, so the group kill misses it and the final kill is what stops it.
func TestKillGateTreeKillsDescendants(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not found")
	}
	dir := t.TempDir()
	childFile := filepath.Join(dir, "child.pid")
	marker := filepath.Join(dir, "marker")
	perl := "perl -MPOSIX -e 'setpgid(0,0) or die; " +
		"open(P,\">\",\"" + childFile + "\") or die; print P getpid(); close P; " +
		"select(undef,undef,undef,5); " +
		"open(F,\">\",\"" + marker + "\") or die; print F \"late\"'"
	cmd := exec.Command("sh", "-c", perl+" & exec sleep 30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the tree: %v", err)
	}
	parent := cmd.Process.Pid
	waited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waited) }()
	t.Cleanup(func() {
		_ = syscall.Kill(parent, syscall.SIGKILL)
		if pid := readPID(childFile); pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	child := waitPID(t, childFile)
	if pgid, err := syscall.Getpgid(child); err != nil || pgid != child {
		t.Fatalf("child pgid = %d, %v; want its own group %d", pgid, err, child)
	}
	if pgid, err := syscall.Getpgid(parent); err != nil || pgid == parent {
		t.Fatalf("parent pgid = %d, %v; want a group other than its own pid", pgid, err)
	}

	killGateTree(parent)
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("the parent did not exit after killGateTree")
	}
	if err := syscall.Kill(parent, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("parent %d is still alive after killGateTree: %v", parent, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(child, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(child, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("child %d is still alive after killGateTree: %v", child, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("the child wrote its marker after killGateTree")
	}
}
