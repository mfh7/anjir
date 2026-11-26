package flow

import (
	"context"
	"strings"
	"testing"
	"time"
)

// workingRefusal is the plan's refusal of a working task with a live client.
const workingRefusal = `task status "working" is not stopped`

// claimLostRefusal is the continue's refusal of a claim another client won.
const claimLostRefusal = "another client took the task"

// seedClaimable leaves a reviewed task stopped outside, its tested checkpoint
// in place and pid 100 stored.
func seedClaimable(t *testing.T, e env) string {
	t.Helper()
	withOther(&e)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	if err := e.led.SetClientPID(id, 100); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	return id
}

// TestContinueAfterClaimSeesWorking: a second continue that reads the task
// after the first claim sees working with a live client, and the plan refuses.
func TestContinueAfterClaimSeesWorking(t *testing.T) {
	e := newEnv(t)
	id := seedClaimable(t, e)
	e.deps.PID = func() int { return 200 }
	e.deps.ClientAlive = func(pid int) bool { return pid == 200 }
	// Bound a run that a regression lets start.
	e.deps.WorkerTimeout = time.Second

	won, err := e.led.ClaimTask(id, 100, 200, "stopped")
	if err != nil || !won {
		t.Fatalf("ClaimTask = %v, %v; want true", won, err)
	}
	continueRefusal(t, e, id, workingRefusal)
	if dispatch := eventLines(t, e.led, id, "dispatch"); len(dispatch) != 0 {
		t.Fatalf("dispatch events = %q, want none from the refused continue", dispatch)
	}
	if pid, ok, _ := e.led.ClientPID(id); !ok || pid != 200 {
		t.Fatalf("ClientPID = %d, %v; want the first continue's 200", pid, ok)
	}
}

// TestContinueClaimLostInWindow: on the crash path the status is working before
// and after the first claim, so only the pid predicate refuses the second one.
func TestContinueClaimLostInWindow(t *testing.T) {
	e := newEnv(t)
	id := seedClaimable(t, e)
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	e.deps.PID = func() int { return 300 }
	e.deps.ClientAlive = func(int) bool { return false }
	// B plans the crash continue from pid 100 and reaches its quota check; A
	// then claims under the unchanged status, so only the pid moved.
	opts := ContinueOptions{QuotaCheck: func(context.Context, Lane, ContinueNext) error {
		won, err := e.led.ClaimTask(id, 100, 200, "working")
		if err != nil || !won {
			t.Fatalf("the first continue's ClaimTask = %v, %v; want true", won, err)
		}
		return nil
	}}
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, opts)
	if err == nil || !strings.HasPrefix(err.Error(), continueRefused) || !strings.Contains(err.Error(), claimLostRefusal) {
		t.Fatalf("ContinueWith error = %v, want %q", err, claimLostRefusal)
	}
	if dispatch := eventLines(t, e.led, id, "dispatch"); len(dispatch) != 0 {
		t.Fatalf("dispatch events = %q, want none from the refused continue", dispatch)
	}
	if pid, ok, _ := e.led.ClientPID(id); !ok || pid != 200 {
		t.Fatalf("ClientPID = %d, %v; want the first continue's 200", pid, ok)
	}
	wantStatus(t, e.led, id, "working")
}

// TestContinueClaimInWindowSeesWorking runs a second continue inside the first
// one's claim window, after the claim and before the status write.
func TestContinueClaimInWindowSeesWorking(t *testing.T) {
	e := newEnv(t)
	id := seedClaimable(t, e)
	// The task is stopped outside, so a size answer is admitted.
	e.deps.PID = func() int { return 200 }
	e.deps.ClientAlive = func(pid int) bool { return pid == 200 }
	e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)

	var seen string
	var innerLine string
	var innerErr error
	e.deps.storeRequest = func(id, requestJSON, worktree string) error {
		task, err := e.led.Task(id)
		if err != nil {
			t.Errorf("Task in the window: %v", err)
		} else {
			seen = task.Status
		}
		dB := e.deps
		dB.PID = func() int { return 300 }
		dB.storeRequest = nil
		innerLine, innerErr = ContinueWith(context.Background(), dB, e.repo, e.project, id, true, ContinueOptions{})
		return e.led.SetTaskRequest(id, requestJSON, worktree)
	}

	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{SizeOK: "D-7"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if seen != "working" {
		t.Fatalf("status inside the claim window = %q, want working", seen)
	}
	if innerErr == nil || !strings.HasPrefix(innerErr.Error(), continueRefused) || !strings.Contains(innerErr.Error(), workingRefusal) {
		t.Fatalf("inner continue = %q, %v; want the status refusal", innerLine, innerErr)
	}
	if strings.Contains(innerLine, "review after the tested checkpoint") {
		t.Fatalf("inner line = %q, want no plan line", innerLine)
	}
	if !strings.Contains(line, "review after the tested checkpoint") {
		t.Fatalf("plan line = %q, want the review after the tested checkpoint", line)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}
