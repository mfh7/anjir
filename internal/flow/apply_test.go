package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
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

// TestApplyReadySelfHeldLockLine: the apply lock held under the task's own id
// comes from an apply of this task that ended without releasing it, or from one
// that runs now; the task stays ready and the claim is kept.
func TestApplyReadySelfHeldLockLine(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	eventsBefore := len(mustEvents(t, e, id))
	pidBefore := clientPIDOf(t, e, id)
	if ok, err := e.led.Claim(applyLockKey, id, time.Hour); err != nil || !ok {
		t.Fatalf("Claim = %v, %v; want the test to hold the lock", ok, err)
	}

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: the apply lock is held by %s itself, from an apply that ended without releasing it or one that runs now; it expires at most %s after it was taken; %s stays ready",
		id, id, e.deps.landLockTTL(), id)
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
	if err != nil || !ok || !strings.HasSuffix(value, ":"+id) {
		t.Fatalf("%s lock = %q, %v, %v; want the task's own claim kept", applyLockKey, value, ok, err)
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

// TestApplyReadyAppliesOnTheFork: an unmoved head takes the verified tree as
// it is: the change lands in the main checkout's working tree uncommitted and
// the task ends done.
func TestApplyReadyAppliesOnTheFork(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	fork := applySHA("a")
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(rev string) (string, error) {
		if rev != "sha-1" {
			t.Fatalf("TreeOf(%q), want the verified sha", rev)
		}
		return "tree-verified", nil
	}
	eventsBefore := len(mustEvents(t, e, id))
	used := continueCount(mustEvents(t, e, id))

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: applied onto main at %s: 1 files, not committed", id, shortSHA(fork))
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}

	events := mustEvents(t, e, id)
	if len(events) != eventsBefore+3 {
		t.Fatalf("events = %d, want the %d from before plus three", len(events), eventsBefore)
	}
	wantLines := []struct{ kind, line string }{
		{"dispatch", fmt.Sprintf("apply: onto main at %s", shortSHA(fork))},
		{"dispatch", fmt.Sprintf("apply: writing onto main at %s", shortSHA(fork))},
		{"merge", fmt.Sprintf("applied %s onto main at %s: 1 files, not committed", id, shortSHA(fork))},
	}
	for i, w := range wantLines {
		ev := events[eventsBefore+i]
		if ev.Kind != w.kind || ev.Line != w.line {
			t.Fatalf("event %d = %s %q, want %s %q", eventsBefore+i, ev.Kind, ev.Line, w.kind, w.line)
		}
	}
	if got := continueCount(events); got != used {
		t.Fatalf("continue count = %d, want the unchanged %d", got, used)
	}
	wantStatus(t, e.led, id, "done")
	if got := clientPIDOf(t, e, id); got != applyPID {
		t.Fatalf("client pid = %d, want the claimed %d", got, applyPID)
	}
	wantNoApplyLock(t, e)
	if len(e.git.applies) != 1 || e.git.applies[0] != [2]string{fork, "tree-verified"} {
		t.Fatalf("applies = %v, want one apply of the verified tree onto the fork", e.git.applies)
	}
	if e.git.workTreeCalls != 1 {
		t.Fatalf("WorkTreeTree calls = %d, want 1", e.git.workTreeCalls)
	}
	if len(e.git.landAddRevs) != 0 || len(e.git.squashRevs) != 0 {
		t.Fatalf("land worktrees = %v, squashes = %v; want no re-test on the fork", e.git.landAddRevs, e.git.squashRevs)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != worktree {
		t.Fatalf("removed = %v, want the worktree %s", e.git.removed, worktree)
	}
}

// TestApplyReadyRetestsAMovedHead: a head that is not the fork is tested with
// the verified change squashed onto it, and the tested tree is what lands.
func TestApplyReadyRetestsAMovedHead(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	b := applySHA("b")
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	e.git.checkoutFn = func() (string, string, error) { return b, "main", nil }

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: applied onto main at %s: 1 files, not committed", id, shortSHA(b))
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	if len(e.git.landAddRevs) != 1 || e.git.landAddRevs[0] != b {
		t.Fatalf("land worktrees = %v, want one at %s", e.git.landAddRevs, b)
	}
	if len(e.git.squashRevs) != 1 || e.git.squashRevs[0] != "sha-1" {
		t.Fatalf("squashes = %v, want the verified sha", e.git.squashRevs)
	}
	wantTest := fmt.Sprintf("apply: main at %s is not the fork; the tests passed on the merge", shortSHA(b))
	if lines := eventLines(t, e.led, id, "test"); !containsLine(lines, wantTest) {
		t.Fatalf("test events = %v, want %q", lines, wantTest)
	}
	if len(e.git.applies) != 1 || e.git.applies[0] != [2]string{b, "tree-merge"} {
		t.Fatalf("applies = %v, want the merge tree onto the new head", e.git.applies)
	}
	wantStatus(t, e.led, id, "done")
	if !containsLine(e.git.landRemoved, worktree+".land") {
		t.Fatalf("land worktrees removed = %v, want %s", e.git.landRemoved, worktree+".land")
	}
}

// TestApplyReadyUsesTheHeadReadUnderTheLock: the run applies onto the head it
// re-reads under the apply lock, not the one it read before the lock.
func TestApplyReadyUsesTheHeadReadUnderTheLock(t *testing.T) {
	fork := applySHA("a")
	moved := applySHA("b")
	tests := []struct {
		name string
		// heads answers the n-th CheckoutHead call (1-based).
		heads    func(n int) string
		wantHead string
		// retest reports whether the run must take a land worktree.
		retest bool
	}{
		{
			name: "a head that moves before the lock",
			heads: func(n int) string {
				if n == 1 {
					return fork
				}
				return moved
			},
			wantHead: moved, retest: true,
		},
		{
			name: "a head that moves back to the fork",
			heads: func(n int) string {
				if n == 1 {
					return moved
				}
				return fork
			},
			wantHead: fork,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project.Land.Mode = config.LandApply
			id := seedReady(t, &e)
			n := 0
			e.git.checkoutFn = func() (string, string, error) {
				n++
				return tc.heads(n), "main", nil
			}
			e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }

			line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err != nil {
				t.Fatalf("Continue: %v", err)
			}
			want := fmt.Sprintf("continue %s: applied onto main at %s: 1 files, not committed", id, shortSHA(tc.wantHead))
			if line != want {
				t.Fatalf("line = %q, want %q", line, want)
			}
			wantOnto := fmt.Sprintf("apply: onto main at %s", shortSHA(tc.wantHead))
			if lines := eventLines(t, e.led, id, "dispatch"); !containsLine(lines, wantOnto) {
				t.Fatalf("dispatch events = %v, want %q", lines, wantOnto)
			}
			if len(e.git.applies) != 1 || e.git.applies[0][0] != tc.wantHead {
				t.Fatalf("applies = %v, want the apply onto %s", e.git.applies, tc.wantHead)
			}
			if tc.retest {
				if len(e.git.landAddRevs) != 1 || e.git.landAddRevs[0] != tc.wantHead {
					t.Fatalf("land worktrees = %v, want one at the re-read head %s", e.git.landAddRevs, tc.wantHead)
				}
			} else if len(e.git.landAddRevs) != 0 {
				t.Fatalf("land worktrees = %v, want none for the fork", e.git.landAddRevs)
			}
			wantStatus(t, e.led, id, "done")
		})
	}
}

// TestApplyReadyRedRetestStops: a red re-test stops the task with cause
// outside, keeps the worktree and the gate log, and a continue recovers.
func TestApplyReadyRedRetestStops(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	b := applySHA("b")
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	e.git.checkoutFn = func() (string, string, error) { return b, "main", nil }
	r := &landRunner{}
	r.onCall = func(dir string) error {
		if strings.HasSuffix(dir, ".land") {
			return errors.New("exit 1")
		}
		return nil
	}
	e.deps.TestRunner = r.run

	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("tests fail on main at %s", shortSHA(b))) {
		t.Fatalf("Continue error = %v, want the red re-test stop", err)
	}
	wantTest := fmt.Sprintf("apply: tests fail on main at %s: true", shortSHA(b))
	if lines := eventLines(t, e.led, id, "test"); !containsLine(lines, wantTest) {
		t.Fatalf("test events = %v, want %q", lines, wantTest)
	}
	if got := lastCauseLine(t, e, id); got != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.applies) != 0 {
		t.Fatalf("applies = %v, want nothing applied", e.git.applies)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s: %v", worktree, err)
	}
	if logs := gateLogs(t, e.reportDir, id); len(logs) == 0 {
		t.Fatal("no gate log recorded for the red re-test")
	}

	// The recovery: a passing runner lets the continue plan the land stage
	// again, which ends ready.
	e.deps.TestRunner = nil
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("second Continue: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
}

// TestApplyReadyHeadMovedDuringTheTest: a head that moves while the re-test
// runs sends the task back to ready with no write.
func TestApplyReadyHeadMovedDuringTheTest(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	b := applySHA("b")
	c := applySHA("c")
	n := 0
	e.git.checkoutFn = func() (string, string, error) {
		n++
		if n <= 2 {
			return b, "main", nil
		}
		return c, "main", nil
	}

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: main moved during the test; %s stays ready", id, id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantDispatch := fmt.Sprintf("apply: main moved during the test; %s stays ready", id)
	if err := wantLastEventKindLine(t, e, id, "dispatch", wantDispatch); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.led, id, "ready")
	if len(e.git.applies) != 0 {
		t.Fatalf("applies = %v, want nothing applied", e.git.applies)
	}
	if e.git.workTreeCalls != 0 {
		t.Fatalf("WorkTreeTree calls = %d, want none", e.git.workTreeCalls)
	}
	wantNoApplyLock(t, e)
}

// TestApplyReadyDirtyAfterTheTest: the main checkout that was clean at the
// first check can be dirty after the re-test; the task then stays ready.
func TestApplyReadyDirtyAfterTheTest(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	b := applySHA("b")
	e.git.checkoutFn = func() (string, string, error) { return b, "main", nil }
	r := &landRunner{}
	r.onCall = func(string) error {
		e.git.dirty = map[string]bool{e.repo: true}
		return nil
	}
	e.deps.TestRunner = r.run

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: the main checkout is not clean; %s stays ready", id, id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "ready")
	if len(e.git.applies) != 0 {
		t.Fatalf("applies = %v, want nothing applied", e.git.applies)
	}
	if lines := eventLines(t, e.led, id, "dispatch"); containsLine(lines, fmt.Sprintf("apply: writing onto main at %s", shortSHA(b))) {
		t.Fatalf("dispatch events = %v, want no write line", lines)
	}
}

// TestApplyReadyApplyErrors: a refused or failed write stops the task, says
// why and leaves the worktree in place.
func TestApplyReadyApplyErrors(t *testing.T) {
	fork := applySHA("a")
	tests := []struct {
		name  string
		err   error
		want  string
		cause string
	}{
		{
			name:  "conflict",
			err:   fmt.Errorf("%w: a, b, c, d, e, f", gitx.ErrApplyConflict),
			want:  "apply refused: git apply found conflicts in a, b, c, d, e, ...; nothing was written",
			cause: causeUnset,
		},
		{
			name:  "nothing to apply",
			err:   gitx.ErrNothingToLand,
			want:  fmt.Sprintf("apply refused: nothing to apply, the tested tree equals main at %s", shortSHA(fork)),
			cause: causeUnset,
		},
		{
			name:  "write fails",
			err:   errors.New("disk full"),
			want:  "apply failed: disk full",
			cause: causeOutside,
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
			e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
			e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
			e.git.applyErr = tc.err

			_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Continue error = %v, want %q", err, tc.want)
			}
			if got := lastCauseLine(t, e, id); got != tc.cause {
				t.Fatalf("cause = %q, want %q", got, tc.cause)
			}
			wantStatus(t, e.led, id, "stopped")
			wantWrite := fmt.Sprintf("apply: writing onto main at %s", shortSHA(fork))
			if lines := eventLines(t, e.led, id, "dispatch"); !containsLine(lines, wantWrite) {
				t.Fatalf("dispatch events = %v, want %q", lines, wantWrite)
			}
			if e.git.workTreeCalls != 0 {
				t.Fatalf("WorkTreeTree calls = %d, want none after a failed write", e.git.workTreeCalls)
			}
			if len(e.git.removed) != 0 {
				t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
			}
			if _, err := os.Stat(worktree); err != nil {
				t.Fatalf("worktree %s: %v", worktree, err)
			}
		})
	}
}

// TestApplyReadyTreeMismatchStops: a working tree that holds another tree
// than the tested one stops the task with the applied files left in place.
func TestApplyReadyTreeMismatchStops(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	fork := applySHA("a")
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	e.git.workTreeFn = func(string) (string, error) { return "tree-other", nil }

	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	want := "the applied tree differs from the tested tree; the applied files stay in the main checkout"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Continue error = %v, want %q", err, want)
	}
	if got := lastCauseLine(t, e, id); got != causeUnset {
		t.Fatalf("cause = %q, want %q", got, causeUnset)
	}
	wantStatus(t, e.led, id, "stopped")
	for _, line := range eventLines(t, e.led, id, "merge") {
		if strings.HasPrefix(line, "applied ") {
			t.Fatalf("merge events = %v, want no applied line", line)
		}
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s: %v", worktree, err)
	}
}

// TestApplyReadyRecordsTheAppliedList: an apply keeps the files it wrote in the
// task's inbox, in the order ApplyTree answered them, and records no event for
// the list.
func TestApplyReadyRecordsTheAppliedList(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	fork := applySHA("a")
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	e.git.applyFiles = []string{"CHANGELOG.md", "line\nbreak.txt"}
	eventsBefore := len(mustEvents(t, e, id))

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: applied onto main at %s: 2 files, not committed", id, shortSHA(fork))
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	got, err := readAppliedList(e.reportDir, id)
	if err != nil {
		t.Fatalf("readAppliedList: %v", err)
	}
	if strings.Join(got, "|") != strings.Join(e.git.applyFiles, "|") {
		t.Fatalf("applied list = %q, want %q", got, e.git.applyFiles)
	}
	events := mustEvents(t, e, id)
	if len(events) != eventsBefore+3 {
		t.Fatalf("events = %d, want the %d from before plus three: the list writes no event", len(events), eventsBefore)
	}
	for i, want := range []string{
		fmt.Sprintf("apply: onto main at %s", shortSHA(fork)),
		fmt.Sprintf("apply: writing onto main at %s", shortSHA(fork)),
		fmt.Sprintf("applied %s onto main at %s: 2 files, not committed", id, shortSHA(fork)),
	} {
		if got := events[eventsBefore+i].Line; got != want {
			t.Fatalf("event %d = %q, want %q", eventsBefore+i, got, want)
		}
	}
	wantStatus(t, e.led, id, "done")
}

// TestApplyReadyAppliedListWriteFails: a list that cannot be written stops the
// task before the applied event, with the files left in the main checkout. The
// newest write line then has nothing after it, so a continue is the open-write
// refusal until the checkout is clean again.
func TestApplyReadyAppliedListWriteFails(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	fork := applySHA("a")
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	// A directory where the list goes makes the rename fail.
	if err := os.MkdirAll(filepath.Join(appliedListPath(e.reportDir, id), "x"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	// The write error carries the inbox writer's own text, then where the files are.
	if err == nil {
		t.Fatal("Continue succeeded, want the applied list write stop")
	}
	for _, want := range []string{"record the applied files: write " + appliedListPath(e.reportDir, id), "; the applied files stay in the main checkout"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("Continue error = %v, want it to contain %q", err, want)
		}
	}
	if got := lastCauseLine(t, e, id); got != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	wantStatus(t, e.led, id, "stopped")
	for _, line := range eventLines(t, e.led, id, "merge") {
		if strings.HasPrefix(line, "applied ") {
			t.Fatalf("merge events = %v, want no applied line", line)
		}
	}
	wantWrite := fmt.Sprintf("apply: writing onto main at %s", shortSHA(fork))
	if lines := eventLines(t, e.led, id, "dispatch"); !containsLine(lines, wantWrite) {
		t.Fatalf("dispatch events = %v, want %q", lines, wantWrite)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s: %v", worktree, err)
	}
	if len(e.git.applies) != 1 {
		t.Fatalf("applies = %v, want one apply before the list", e.git.applies)
	}

	// The write line has nothing after it, so a continue is refused as an open
	// write while the main checkout is dirty.
	e.git.dirty = map[string]bool{e.repo: true}
	eventsBefore := len(mustEvents(t, e, id))
	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || err.Error() != continueRefused+applyWriteRefusal(id) {
		t.Fatalf("Continue = %v, want %q", err, continueRefused+applyWriteRefusal(id))
	}
	if got := len(mustEvents(t, e, id)); got != eventsBefore {
		t.Fatalf("events = %d after the refusal, want the %d from before", got, eventsBefore)
	}
}

// TestApplyParallelTaskGoesReadyOverAnAppliedFile: a task that started before
// another task's apply does not stop on the file that apply wrote, and stops
// with the file named when the applied list is gone.
func TestApplyParallelTaskGoesReadyOverAnAppliedFile(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	b := seedTestedApplyTask(t, e)
	if err := writeApplyStart(e.reportDir, b, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	a := seedReady(t, &e)
	fork := applySHA("a")
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	e.git.applyFiles = []string{"CHANGELOG.md"}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, a, false); err != nil {
		t.Fatalf("Continue A: %v", err)
	}
	wantStatus(t, e.led, a, "done")

	// The main checkout is dirty with the file the apply wrote, and no other checkout is.
	e.git.dirtyPaths = func(dir string) []string {
		if dir == e.repo {
			return []string{"CHANGELOG.md"}
		}
		return nil
	}
	e.git.changed = func(int) []string { return []string{"CHANGELOG.md"} }
	if err := os.Remove(appliedListPath(e.reportDir, a)); err != nil {
		t.Fatal(err)
	}

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, b, false)
	if err == nil || !strings.Contains(err.Error(), "applied list "+appliedListPath(e.reportDir, a)+" cannot be read") {
		t.Fatalf("Continue B = %v, want the unreadable applied list stop", err)
	}
	wantStatus(t, e.led, b, "stopped")
	if got := lastCauseLine(t, e, b); got != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}

	if err := writeAppliedList(e.reportDir, a, []string{"CHANGELOG.md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, b, false); err != nil {
		t.Fatalf("Continue B after the list is back: %v", err)
	}
	wantStatus(t, e.led, b, "ready")
	if lines := eventLines(t, e.led, b, "merge"); len(lines) != 1 || !strings.HasPrefix(lines[0], "ready: verified ") {
		t.Fatalf("merge events = %q, want one ready line", lines)
	}
}

// lastCauseLine is the newest cause event of a task: an apply test seeds a
// stopped task, so an older cause line is already there.
func lastCauseLine(t *testing.T, e env, id string) string {
	t.Helper()
	lines := eventLines(t, e.led, id, "cause")
	if len(lines) == 0 {
		t.Fatalf("no cause event recorded for %s", id)
	}
	return lines[len(lines)-1]
}

// wantLastEventKindLine fails unless the newest event of kind is line.
func wantLastEventKindLine(t *testing.T, e env, id, kind, line string) error {
	t.Helper()
	events := mustEvents(t, e, id)
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind != kind {
			continue
		}
		if events[i].Line != line {
			t.Fatalf("newest %s event = %q, want %q", kind, events[i].Line, line)
		}
		return nil
	}
	t.Fatalf("no %s event recorded for %s", kind, id)
	return nil
}
