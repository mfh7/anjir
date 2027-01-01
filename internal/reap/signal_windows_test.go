//go:build windows

package reap

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// TestStopOrphanOnWindows: a helper starts a second helper naming a path in
// t.TempDir() and reports its pid; Real List, Plan and Stop end it.
func TestStopOrphanOnWindows(t *testing.T) {
	mark, other := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var pids []int
	t.Cleanup(func() {
		for _, pid := range pids {
			_ = signal(pid, Kill)
		}
	})
	start := func(path string) int {
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStopOrphanHelper$")
		cmd.Env = append(os.Environ(), "REAP_ORPHAN_PATH="+path)
		out, err := cmd.Output()
		must(t, err)
		first, _, _ := strings.Cut(string(out), "\n")
		pid, err := strconv.Atoi(strings.TrimSpace(first))
		if err != nil || pid <= 0 {
			t.Fatalf("helper output %q has no pid", out)
		}
		pids = append(pids, pid)
		return pid
	}
	orphan, bystander := start(mark), start(other)
	deadline := time.Now().Add(10 * time.Second)
	for {
		all, err := proc.List(ctx, proc.ExecRunner)
		must(t, err)
		if slices.ContainsFunc(all, func(p proc.Proc) bool { return p.PID == orphan && p.PPID == 1 }) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d never showed as an orphan", orphan)
		}
		time.Sleep(50 * time.Millisecond)
	}
	rp := &Reaper{Ops: Real(), Self: os.Getpid()}
	targets, err := rp.Plan(ctx, "", []string{mark})
	must(t, err)
	if len(targets) != 1 || targets[0].PID != orphan {
		t.Fatalf("Plan targets = %v, want [%d] only", pidsOf(targets), orphan)
	}
	_, err = rp.Stop(ctx, targets)
	must(t, err)
	if left, err := rp.Left(ctx, targets); err != nil || len(left) != 0 {
		t.Errorf("Left = %v, %v; want nothing and nil", pidsOf(left), err)
	}
	if proc.Alive(orphan) || !proc.Alive(bystander) {
		t.Error("orphan must be ended and the bystander alive")
	}
}

// TestStopOrphanHelper: the parent prints its child's pid; the child ends itself.
func TestStopOrphanHelper(t *testing.T) {
	path := os.Getenv("REAP_ORPHAN_PATH")
	if path == "" {
		t.Skip("helper for TestStopOrphanOnWindows")
	}
	if os.Getenv("REAP_ORPHAN_CHILD") == "1" {
		time.Sleep(60 * time.Second)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestStopOrphanHelper$", path)
	cmd.Env = append(os.Environ(), "REAP_ORPHAN_CHILD=1")
	must(t, cmd.Start())
	fmt.Println(cmd.Process.Pid)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestSignalEndedProcessOnWindows: nil for an ended pid, also open, 0 and -1.
func TestSignalEndedProcessOnWindows(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	must(t, cmd.Start())
	pid := cmd.Process.Pid
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	must(t, err)
	defer syscall.CloseHandle(h)
	must(t, cmd.Wait())
	for _, s := range []Sig{Term, Kill} {
		for _, p := range []int{pid, 0, -1} {
			must(t, signal(p, s))
		}
	}
}
