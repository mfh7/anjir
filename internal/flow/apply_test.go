package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// applyPID is the client pid an apply test claims a ready task with: it differs
// from the pid the seed left behind, so the claim shows.
const applyPID = 4242

// seedReady leaves a task ready for apply: its start state written, its status
// ready, and a client pid the test itself does not claim with.
func seedReady(t *testing.T, e *env) string {
	t.Helper()
	id := seedTestedApplyTask(t, *e)
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("seed Continue: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	e.deps.PID = func() int { return applyPID }
	return id
}

// clientPIDOf reads the stored client pid of a task.
func clientPIDOf(t *testing.T, e env, id string) int {
	t.Helper()
	pid, _, err := e.led.ClientPID(id)
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

// wantNoApplyLock fails unless the repo's apply lock is free.
func wantNoApplyLock(t *testing.T, e env) {
	t.Helper()
	if value, ok, err := e.led.Setting(applyLockKey); err != nil || ok {
		t.Fatalf("%s lock = %q, %v; want it released", applyLockKey, value, err)
	}
}

// wantUnchanged fails unless the apply wrote nothing: no new event, the same
// client pid, the status still ready and the apply lock free.
func wantUnchanged(t *testing.T, e env, id string, eventsBefore, pidBefore int) {
	t.Helper()
	if got := len(mustEvents(t, e, id)); got != eventsBefore {
		t.Fatalf("events = %d, want the %d from before", got, eventsBefore)
	}
	if got := clientPIDOf(t, e, id); got != pidBefore {
		t.Fatalf("client pid = %d, want the unchanged %d", got, pidBefore)
	}
	wantStatus(t, e.led, id, "ready")
	wantNoApplyLock(t, e)
}

// TestApplyReadyRefusals: every refusal comes before the apply lock and the
// claim, so it writes nothing and reads no checkout head.
func TestApplyReadyRefusals(t *testing.T) {
	lane := Lane{Harness: "fake", Model: "other"}
	tests := []struct {
		name string
		// setup changes the env or the worktree the refusal reads.
		setup func(t *testing.T, e *env, worktree string)
		opts  ContinueOptions
		want  func(id, worktree string) string
		// checkout is the CheckoutHead calls the refusal may take.
		checkout int
	}{
		{
			name: "reviewer lane",
			opts: ContinueOptions{Reviewer: lane, Decision: "D-1"},
			want: func(_, _ string) string { return "a ready task takes no reviewer lane change" },
		},
		{
			name:  "squash mode",
			setup: func(_ *testing.T, e *env, _ string) { e.project.Land.Mode = config.LandSquash },
			want: func(id, _ string) string {
				return fmt.Sprintf("task %s is ready for apply mode, but [land] mode is not apply; set mode = \"apply\" again or close it", id)
			},
		},
		{
			name:  "no mode",
			setup: func(_ *testing.T, e *env, _ string) { e.project.Land.Mode = "" },
			want: func(id, _ string) string {
				return fmt.Sprintf("task %s is ready for apply mode, but [land] mode is not apply; set mode = \"apply\" again or close it", id)
			},
		},
		{
			name: "worktree removed",
			setup: func(t *testing.T, _ *env, worktree string) {
				if err := os.RemoveAll(worktree); err != nil {
					t.Fatalf("remove the worktree: %v", err)
				}
			},
			want: func(id, worktree string) string {
				return fmt.Sprintf("the worktree %s of ready task %s is missing; close it", worktree, id)
			},
		},
		{
			name: "checkout head fails",
			setup: func(_ *testing.T, e *env, _ string) {
				e.git.checkoutFn = func() (string, string, error) { return "", "", errors.New("boom") }
			},
			want:     func(_, _ string) string { return "read the main checkout: boom" },
			checkout: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project.Land.Mode = config.LandApply
			id := seedReady(t, &e)
			_, worktree, _, err := e.led.TaskRequest(id)
			if err != nil {
				t.Fatal(err)
			}
			eventsBefore := len(mustEvents(t, e, id))
			pidBefore := clientPIDOf(t, e, id)
			if tc.setup != nil {
				tc.setup(t, &e, worktree)
			}

			_, err = ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, tc.opts)
			want := continueRefused + tc.want(id, worktree)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("ContinueWith = %v, want the refusal %q", err, want)
			}
			wantUnchanged(t, e, id, eventsBefore, pidBefore)
			if got := e.git.checkoutCalls; got != tc.checkout {
				t.Fatalf("CheckoutHead calls = %d, want %d", got, tc.checkout)
			}
		})
	}
}

// TestApplyReadyMissingStartIsRefused: a ready task whose start state is gone
// cannot be applied, and the refusal names the file.
func TestApplyReadyMissingStartIsRefused(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	eventsBefore := len(mustEvents(t, e, id))
	pidBefore := clientPIDOf(t, e, id)
	path := applyStartPath(e.reportDir, id)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove the start state: %v", err)
	}

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil {
		t.Fatal("Continue succeeded, want the missing start state refusal")
	}
	for _, want := range []string{continueRefused, "apply-start " + path, "cannot be read"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
	wantUnchanged(t, e, id, eventsBefore, pidBefore)
}

// TestApplyReadyDryRun: a dry run answers the planned apply in one line and
// writes nothing, lock included.
func TestApplyReadyDryRun(t *testing.T) {
	fork := applySHA("a")
	other := applySHA("b")
	tests := []struct {
		name   string
		head   string
		branch string
		dirty  bool
		want   string
	}{
		{
			name: "head is the fork",
			head: fork, branch: "main",
			want: "apply onto main at aaaaaaa; the head is the fork, no re-test",
		},
		{
			name: "the base moved",
			head: other, branch: "main",
			want: "apply onto main at bbbbbbb; re-test on main at bbbbbbb",
		},
		{
			name: "detached head",
			head: fork, branch: "",
			want: "apply onto detached HEAD at aaaaaaa; the head is the fork, no re-test",
		},
		{
			name: "dirty checkout",
			head: fork, branch: "main", dirty: true,
			want: "apply onto main at aaaaaaa; the head is the fork, no re-test; the main checkout is not clean, T-1 stays ready",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project.Land.Mode = config.LandApply
			id := seedReady(t, &e)
			eventsBefore := len(mustEvents(t, e, id))
			pidBefore := clientPIDOf(t, e, id)
			e.git.checkoutFn = func() (string, string, error) { return tc.head, tc.branch, nil }
			if tc.dirty {
				e.git.dirty = map[string]bool{e.repo: true}
			}

			line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
			if err != nil {
				t.Fatalf("Continue(dry): %v", err)
			}
			want := fmt.Sprintf("continue %s: %s", id, tc.want)
			if line != want {
				t.Fatalf("line = %q, want %q", line, want)
			}
			wantUnchanged(t, e, id, eventsBefore, pidBefore)
		})
	}
}

// TestApplyReadyLockBusy: another apply holds the repo's lock, so the task
// stays ready and the holder's claim is left alone.
func TestApplyReadyLockBusy(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	eventsBefore := len(mustEvents(t, e, id))
	pidBefore := clientPIDOf(t, e, id)
	if ok, err := e.led.Claim(applyLockKey, "T-9", time.Hour); err != nil || !ok {
		t.Fatalf("Claim = %v, %v; want the test to hold the lock", ok, err)
	}

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: an apply runs (T-9); %s stays ready", id, id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	if got := len(mustEvents(t, e, id)); got != eventsBefore {
		t.Fatalf("events = %d, want the %d from before", got, eventsBefore)
	}
	if got := clientPIDOf(t, e, id); got != pidBefore {
		t.Fatalf("client pid = %d, want the unchanged %d", got, pidBefore)
	}
	wantStatus(t, e.led, id, "ready")
	value, ok, err := e.led.Setting(applyLockKey)
	if err != nil || !ok || !strings.HasSuffix(value, ":T-9") {
		t.Fatalf("%s lock = %q, %v, %v; want the holder's claim kept", applyLockKey, value, ok, err)
	}
}

// TestApplyReadyDirtyCheckout: a clean head but a dirty main checkout stops the
// apply with one line, and the lock is released again.
func TestApplyReadyDirtyCheckout(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	eventsBefore := len(mustEvents(t, e, id))
	pidBefore := clientPIDOf(t, e, id)
	e.git.checkoutFn = func() (string, string, error) { return applySHA("a"), "main", nil }
	e.git.dirty = map[string]bool{e.repo: true}

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: the main checkout is not clean; %s stays ready", id, id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantUnchanged(t, e, id, eventsBefore, pidBefore)
}

// TestApplyReadyClaimsAndStaysReady: a clean checkout and the fork at head take
// the task and record the apply, then stop before the write and put the task
// back to ready with the worktree, the branch and the start state kept.
func TestApplyReadyClaimsAndStaysReady(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	e.git.checkoutFn = func() (string, string, error) { return applySHA("a"), "main", nil }
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	eventsBefore := len(mustEvents(t, e, id))
	used := continueCount(mustEvents(t, e, id))

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: the write step is not built yet (LANDMODE L4a2b2); %s stays ready", id, id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}

	events := mustEvents(t, e, id)
	if len(events) != eventsBefore+2 {
		t.Fatalf("events = %d, want the %d from before plus two", len(events), eventsBefore)
	}
	wantLines := []string{
		fmt.Sprintf("apply: onto main at %s", shortSHA(applySHA("a"))),
		fmt.Sprintf("apply: the write step is not built yet (LANDMODE L4a2b2); %s stays ready", id),
	}
	for i, w := range wantLines {
		ev := events[eventsBefore+i]
		if ev.Kind != "dispatch" || ev.Line != w {
			t.Fatalf("event %d = %s %q, want dispatch %q", eventsBefore+i, ev.Kind, ev.Line, w)
		}
	}
	if got := continueCount(events); got != used {
		t.Fatalf("continue count = %d, want the unchanged %d", got, used)
	}
	wantStatus(t, e.led, id, "ready")
	if got := clientPIDOf(t, e, id); got != applyPID {
		t.Fatalf("client pid = %d, want the claimed %d", got, applyPID)
	}
	wantNoApplyLock(t, e)
	if len(e.git.applies) != 0 || e.git.workTreeCalls != 0 || len(e.git.landAddRevs) != 0 || len(e.git.squashRevs) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("applies = %v, tree calls = %d, land worktrees = %v, squashes = %v, removed = %v; want nothing touched",
			e.git.applies, e.git.workTreeCalls, e.git.landAddRevs, e.git.squashRevs, e.git.removed)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s: %v", worktree, err)
	}
	if _, err := os.Stat(applyStartPath(e.reportDir, id)); err != nil {
		t.Fatalf("apply-start %s: %v", applyStartPath(e.reportDir, id), err)
	}
}
