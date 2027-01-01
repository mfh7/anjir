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

// applyWriteLine is the dispatch line an apply records before it writes into
// the main checkout.
const applyWriteLine = "apply: writing onto main at aaaaaaa"

// appliedLine is the merge line an apply records once the tested tree is in the
// main checkout's working tree.
func appliedLine(id string) string {
	return fmt.Sprintf("applied %s onto main at aaaaaaa: 1 files, not committed", id)
}

// applyPlanInput is a one-shot task with one tested checkpoint and the given
// events after it: "merge " and "cause " name the event kind, anything else is
// a dispatch. A crash input holds a working task with a dead client, every
// other input a task stopped outside.
func applyPlanInput(t *testing.T, crash bool, events ...string) ContinueInput {
	t.Helper()
	var in ContinueInput
	var log *planLog
	if crash {
		in, log = crashInput(t, TierOneShot)
	} else {
		in, log = planInputBase(t, TierOneShot)
	}
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	for _, event := range events {
		kind, line := "dispatch", event
		if rest, ok := strings.CutPrefix(event, "merge "); ok {
			kind, line = "merge", rest
		}
		if rest, ok := strings.CutPrefix(event, "cause "); ok {
			kind, line = "cause", rest
		}
		log.add(kind, line)
	}
	in.Events = log.events
	return in
}

// seedApplyCrash leaves a task the way a client that died in an apply left it:
// status working, a client pid no process has any more, and the apply lock held
// under the task's own id.
func seedApplyCrash(t *testing.T, e *env, id string) {
	t.Helper()
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := e.led.SetClientPID(id, 7777); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	e.deps.ClientAlive = func(int) bool { return false }
	if ok, err := e.led.Claim(applyLockKey, id, time.Hour); err != nil || !ok {
		t.Fatalf("Claim = %v, %v; want the test to hold the apply lock", ok, err)
	}
}

// TestPlanContinueApplyWrite pins the plan of a task an apply may have written
// for: a crash is stopped first, and a dirty main checkout refuses.
func TestPlanContinueApplyWrite(t *testing.T) {
	write := []string{"apply: onto main at aaaaaaa", applyWriteLine}
	rows := []struct {
		name       string
		in         ContinueInput
		next       ContinueNext
		reason     string
		applyCrash bool
	}{
		{
			name:       "crash, dirty main checkout",
			in:         func() ContinueInput { in := applyPlanInput(t, true, write...); in.MainDirty = true; return in }(),
			reason:     applyWriteRefusal("T-1"),
			applyCrash: true,
		},
		{
			name: "crash, clean main checkout",
			in:   applyPlanInput(t, true, write...),
			next: NextLand,
		},
		{
			name:   "stopped outside, dirty main checkout",
			in:     func() ContinueInput { in := applyPlanInput(t, false, write...); in.MainDirty = true; return in }(),
			reason: applyWriteRefusal("T-1"),
		},
		{
			name: "stopped outside, clean main checkout",
			in:   applyPlanInput(t, false, write...),
			next: NextLand,
		},
		{
			name: "stopped unset, dirty main checkout",
			in: func() ContinueInput {
				in := applyPlanInput(t, false, applyWriteLine, "cause "+causeUnset)
				in.MainDirty = true
				return in
			}(),
			reason: "the last stop was not an outside cause (cause: unset)",
		},
		{
			name: "a continue after the write line",
			in: func() ContinueInput {
				events := append(append([]string{}, write...), "continue: at land after an outside stop (1 of 3)")
				in := applyPlanInput(t, false, events...)
				in.MainDirty = true
				return in
			}(),
			next: NextLand,
		},
		{
			name: "no apply event, dirty main checkout",
			in:   func() ContinueInput { in := applyPlanInput(t, false); in.MainDirty = true; return in }(),
			next: NextLand,
		},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			plan := PlanContinue(r.in)
			if r.reason != "" {
				if plan.Reason != r.reason {
					t.Fatalf("reason = %q, want %q", plan.Reason, r.reason)
				}
				if plan.Next != "" {
					t.Fatalf("next = %q on a refusal", plan.Next)
				}
				if plan.ApplyCrash != r.applyCrash {
					t.Fatalf("ApplyCrash = %v, want %v", plan.ApplyCrash, r.applyCrash)
				}
				return
			}
			if plan.Reason != "" {
				t.Fatalf("reason = %q, want a plan", plan.Reason)
			}
			if plan.Next != r.next {
				t.Fatalf("next = %q, want %q", plan.Next, r.next)
			}
		})
	}
}

// TestPlanContinueAppliedTask pins the plan of a task whose change is already in
// the main checkout: only the cleanup is left.
func TestPlanContinueAppliedTask(t *testing.T) {
	rows := []struct {
		name       string
		in         ContinueInput
		next       ContinueNext
		reason     string
		afterCrash bool
	}{
		{
			name: "stopped outside after the applied line",
			in:   applyPlanInput(t, false, "merge "+appliedLine("T-1")),
			next: NextApplyCleanup,
		},
		{
			name:       "a client crash after the applied line",
			in:         applyPlanInput(t, true, "merge "+appliedLine("T-1")),
			next:       NextApplyCleanup,
			afterCrash: true,
		},
		{
			name:       "a continue after the applied line",
			in:         applyPlanInput(t, true, "merge "+appliedLine("T-1"), "continue: at land after an outside stop (1 of 3)"),
			next:       NextApplyCleanup,
			afterCrash: true,
		},
		{
			name: "three continues used",
			in: func() ContinueInput {
				in := applyPlanInput(t, false, "merge "+appliedLine("T-1"))
				in.Continues = 3
				return in
			}(),
			reason: "continue is limited to 3; this task already used 3",
		},
		{
			name:   "newest cause unset",
			in:     applyPlanInput(t, false, "merge "+appliedLine("T-1"), "cause "+causeUnset),
			reason: "the last stop was not an outside cause (cause: unset)",
		},
		{
			name: "a reviewer lane change",
			in: func() ContinueInput {
				in := applyPlanInput(t, false, "merge "+appliedLine("T-1"))
				in.ReviewerOverride = true
				return in
			}(),
			reason: reviewerOverrideRefusal,
		},
		{
			name: "another task's applied line under a newer ready line",
			in: applyPlanInput(t, false,
				"merge "+appliedLine("T-2"),
				"merge ready: verified sha-a, waits for a clean checkout"),
			next: NextLand,
		},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			plan := PlanContinue(r.in)
			if r.reason != "" {
				if plan.Reason != r.reason {
					t.Fatalf("reason = %q, want %q", plan.Reason, r.reason)
				}
				if plan.Next != "" {
					t.Fatalf("next = %q on a refusal", plan.Next)
				}
				return
			}
			if plan.Reason != "" {
				t.Fatalf("reason = %q, want a plan", plan.Reason)
			}
			if plan.Next != r.next || plan.AfterCrash != r.afterCrash {
				t.Fatalf("plan = %+v, want next %q and AfterCrash %v", plan, r.next, r.afterCrash)
			}
		})
	}
}

// TestContinueStopsAfterAnApplyCrash: a continue that finds an open apply and a
// dirty main checkout stops the crashed task first, then refuses until the user
// discards the files.
func TestContinueStopsAfterAnApplyCrash(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	for _, line := range []string{"apply: onto main at aaaaaaa", applyWriteLine} {
		if err := e.led.AddEvent(id, "dispatch", line); err != nil {
			t.Fatalf("AddEvent %q: %v", line, err)
		}
	}
	seedApplyCrash(t, &e, id)
	e.git.dirty = map[string]bool{e.repo: true}
	refusal := applyWriteRefusal(id)
	eventsBefore := len(mustEvents(t, e, id))
	used := continueCount(mustEvents(t, e, id))

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
	if err == nil || err.Error() != continueRefused+refusal {
		t.Fatalf("Continue(dry) = %v, want %q", err, continueRefused+refusal)
	}
	if got := len(mustEvents(t, e, id)); got != eventsBefore {
		t.Fatalf("events = %d after the dry run, want the %d from before", got, eventsBefore)
	}
	wantStatus(t, e.led, id, "working")
	if _, ok, err := e.led.Setting(applyLockKey); err != nil || !ok {
		t.Fatalf("%s lock = %v, %v; want it still held after the dry run", applyLockKey, ok, err)
	}

	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), refusal) {
		t.Fatalf("Continue = %v, want the stop with %q", err, refusal)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := lastCauseLine(t, e, id); got != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	escalates := eventLines(t, e.led, id, "escalate")
	if len(escalates) == 0 || !strings.HasPrefix(escalates[len(escalates)-1], refusal) {
		t.Fatalf("escalate events = %v, want the newest to start with %q", escalates, refusal)
	}
	wantNoApplyLock(t, e)
	if got := continueCount(mustEvents(t, e, id)); got != used {
		t.Fatalf("continue count = %d, want the unchanged %d: the stop records no continue", got, used)
	}
	if len(e.git.applies) != 0 {
		t.Fatalf("applies = %v, want nothing applied", e.git.applies)
	}

	eventsAfterStop := len(mustEvents(t, e, id))
	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || err.Error() != continueRefused+refusal {
		t.Fatalf("Continue = %v, want %q", err, continueRefused+refusal)
	}
	if got := len(mustEvents(t, e, id)); got != eventsAfterStop {
		t.Fatalf("events = %d after the refusal, want the %d from before", got, eventsAfterStop)
	}

	e.git.dirty = nil
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue after the discard: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
}

// TestContinueAfterAnApplyCrashBeforeTheWrite: a crash that left only the
// "apply: onto" line plans today's land stage, and a later apply then runs.
func TestContinueAfterAnApplyCrashBeforeTheWrite(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	if err := e.led.AddEvent(id, "dispatch", "apply: onto main at aaaaaaa"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	seedApplyCrash(t, &e, id)

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(line, "after a client crash (pid 7777)") {
		t.Fatalf("line = %q, want the crash line", line)
	}
	wantStatus(t, e.led, id, "ready")
	wantNoApplyLock(t, e)

	fork := applySHA("a")
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	line, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("second Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: applied onto main at %s: 1 files, not committed", id, shortSHA(fork))
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
}

// TestContinueFinishesTheApplyCleanup: a cleanup that fails stops the task with
// the worktree kept; the next continue removes it and ends the task done.
func TestContinueFinishesTheApplyCleanup(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	fork := applySHA("a")
	e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
	e.git.removeWorktreeErr = errors.New("worktree busy")

	_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	want := "cleanup after the apply failed: remove worktree: worktree busy"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Continue error = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := lastCauseLine(t, e, id); got != causeOutside {
		t.Fatalf("cause = %q, want %q", got, causeOutside)
	}
	if _, err := os.Stat(worktree); err != nil {
		t.Fatalf("worktree %s: %v", worktree, err)
	}

	// A live client keeps the second continue on the outside-stop path; the
	// dirty main checkout shows that a cleanup reads no Clean of it.
	e.deps.ClientAlive = func(int) bool { return true }
	e.git.removeWorktreeErr = nil
	e.git.cleanDirs = nil
	e.git.dirty = map[string]bool{e.repo: true}
	used := continueCount(mustEvents(t, e, id))
	mergeBefore := eventLines(t, e.led, id, "merge")

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("cleanup Continue: %v", err)
	}
	for _, dir := range e.git.cleanDirs {
		if dir == e.repo {
			t.Fatalf("Clean(%q) was called on an applied task; its main checkout is not read", dir)
		}
	}
	want = fmt.Sprintf("continue %s: apply cleanup after an outside stop (%d of %d)", id, used+1, continueLimit)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.removed) != 1 || e.git.removed[0] != worktree {
		t.Fatalf("removed = %v, want the worktree %s", e.git.removed, worktree)
	}
	if len(e.git.applies) != 1 || e.git.workTreeCalls != 1 {
		t.Fatalf("applies = %v, WorkTreeTree calls = %d; want the 1 of the first continue", e.git.applies, e.git.workTreeCalls)
	}
	writes := 0
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if line == applyWriteLine {
			writes++
		}
	}
	if writes != 1 {
		t.Fatalf("writing dispatch lines = %d, want 1", writes)
	}
	if merge := eventLines(t, e.led, id, "merge"); len(merge) != len(mergeBefore) || merge[len(merge)-1] != mergeBefore[len(mergeBefore)-1] {
		t.Fatalf("merge events = %v, want the applied line %q kept as the newest", merge, mergeBefore[len(mergeBefore)-1])
	}
}

// TestContinueFinishesTheApplyCleanupAfterACrash: an applied task whose worktree
// is already gone only gets the status change and the scratch removal.
func TestContinueFinishesTheApplyCleanupAfterACrash(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range [][2]string{{"dispatch", applyWriteLine}, {"merge", appliedLine(id)}} {
		if err := e.led.AddEvent(id, event[0], event[1]); err != nil {
			t.Fatalf("AddEvent %q: %v", event[1], err)
		}
	}
	if err := os.RemoveAll(worktree); err != nil {
		t.Fatalf("remove the worktree: %v", err)
	}
	seedApplyCrash(t, &e, id)
	e.git.dirty = map[string]bool{e.repo: true}
	used := continueCount(mustEvents(t, e, id))

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	want := fmt.Sprintf("continue %s: apply cleanup after a client crash (pid 7777) (%d of %d)", id, used+1, continueLimit)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.removed) != 0 {
		t.Fatalf("removed = %v, want nothing removed: the worktree is gone", e.git.removed)
	}
	wantNoApplyLock(t, e)
}
