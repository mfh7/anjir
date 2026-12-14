//go:build unix

package reap

import (
	"context"
	"os/exec"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// TestStopRealProcessInOwnSession: a real shell started in its own session,
// an orphan whose command line names its scratch folder, is planned from the
// real process list and ends on Term, with no Kill; the group signal ends its
// sleep child too. Every wait is bounded, and the cleanup signals the group
// only while the shell still leads it with the test's own command line.
func TestStopRealProcessInOwnSession(t *testing.T) {
	mark := t.TempDir()
	script := "sleep 60; echo " + mark
	cmd := exec.Command("sh", "-c", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	shell := []proc.Proc{{PID: pid, Command: "sh -c " + script}}
	o := Ops{
		List:   func(ctx context.Context) ([]proc.Proc, error) { return proc.List(ctx, proc.ExecRunner) },
		Signal: signal,
		Sleep:  func(_ context.Context, d time.Duration) error { time.Sleep(d); return nil },
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		left, err := same(context.Background(), o, shell)
		if pgid, gerr := syscall.Getpgid(pid); err == nil && len(left) == 1 && gerr == nil && pgid == pid {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	})
	var plan, kids []proc.Proc
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the shell %d and its one child never showed with the mark %s", pid, mark)
		}
		all, err := o.List(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for i := range all {
			if all[i].PID == pid {
				all[i].PPID = 1 // the test is its parent; an orphan's is init
			}
		}
		if kids = proc.Descendants(all, pid); len(kids) == 1 {
			plan = Plan(all, nil, []string{mark}, 0)
			break
		}
	}
	if want := []int{min(pid, kids[0].PID), max(pid, kids[0].PID)}; !reflect.DeepEqual(pidsOf(plan), want) {
		t.Fatalf("Plan = %v, want the shell and its child %v (pid order)", pidsOf(plan), want)
	}
	r, err := Stop(context.Background(), shell, o)
	if err != nil || !reflect.DeepEqual(r.Stopped, []int{pid}) || len(r.Killed) != 0 {
		t.Fatalf("Stop = %+v, %v; want pid %d stopped, none killed", r, err, pid)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "terminated") {
			t.Fatalf("sh ended with %v, want terminated by SIGTERM", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("sh did not end within 10 s of Stop")
	}
	// Only the shell got its own signal; the sleep ends through the group.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		left, err := same(context.Background(), o, kids)
		if err == nil && len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the sleep child %d still runs 5 s after the group signal", kids[0].PID)
		}
	}
}
