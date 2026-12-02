package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// landRunner is the fake test runner of the land tests: it records every
// directory and can fail the merge test.
type landRunner struct {
	dirs     []string
	landRuns int
	// onCall runs before the answer; a non-nil error fails the run.
	onCall func(dir string) error
}

func (r *landRunner) run(_ context.Context, dir, _ string) (string, error) {
	r.dirs = append(r.dirs, dir)
	if r.onCall != nil {
		if err := r.onCall(dir); err != nil {
			return "FAIL", err
		}
	}
	return "ok", nil
}

// runOneShot runs a one-shot task to its end with the worker reporting.
func runOneShot(t *testing.T, e env) (string, error) {
	t.Helper()
	e.herdr.onRun = e.workerReports("did it")
	return Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
}

// movedBase makes the fake report a fork point other than the base head.
func movedBase(e *env) {
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-fork", nil }
}

// TestLandUnmovedBaseSkipsMergeTest: a base that did not move lands as before,
// with no land worktree, no merge test and no tree read.
func TestLandUnmovedBaseSkipsMergeTest(t *testing.T) {
	e := newEnv(t)
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.git.landAdds) != 0 || len(e.git.squashes) != 0 {
		t.Fatalf("land worktree used on an unmoved base: %v %v", e.git.landAdds, e.git.squashes)
	}
	if len(e.git.treeCalls) != 0 {
		t.Fatalf("TreeOf called on an unmoved base: %v", e.git.treeCalls)
	}
	if len(r.dirs) != 1 {
		t.Fatalf("test runs = %v, want only the gate", r.dirs)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
}

// TestLandMovedBaseTestsMergeGreen: a moved base is tested in the .land
// worktree, the green event is recorded, the work lands and the worktree goes.
func TestLandMovedBaseTestsMergeGreen(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	landDir := e.git.worktrees[0] + ".land"
	if len(e.git.landAdds) != 1 || e.git.landAdds[0] != landDir {
		t.Fatalf("land worktrees = %v, want %s", e.git.landAdds, landDir)
	}
	if len(e.git.squashes) != 1 || e.git.squashes[0] != landDir {
		t.Fatalf("squashes = %v, want %s", e.git.squashes, landDir)
	}
	tested := false
	for _, dir := range r.dirs {
		if dir == landDir {
			tested = true
		}
	}
	if !tested {
		t.Fatalf("test runs = %v, want one in %s", r.dirs, landDir)
	}
	lines := eventLines(t, e.led, id, "test")
	if !containsLine(lines, "land: main moved to sha-1; the tests passed on the merge") {
		t.Fatalf("test events = %v, want the green merge line", lines)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	if len(e.git.landRemoved) != 2 || e.git.landRemoved[0] != landDir || e.git.landRemoved[1] != landDir {
		t.Fatalf("removed land worktrees = %v, want %s before the add and after the land", e.git.landRemoved, landDir)
	}
	wantStatus(t, e.led, id, "done")
}

// TestLandMovedBaseTestsMergeRedStops: a red merge test stops outside, lands
// nothing, removes the land worktree and keeps the task worktree.
func TestLandMovedBaseTestsMergeRedStops(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	r := &landRunner{onCall: func(dir string) error {
		if strings.HasSuffix(dir, ".land") {
			return errors.New("exit 1")
		}
		return nil
	}}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "tests fail on the merge with main at sha-1") {
		t.Fatalf("Run error = %v, want the red merge stop", err)
	}
	wantCause(t, e.led, id, causeOutside)
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	landDir := e.git.worktrees[0] + ".land"
	if len(e.git.landRemoved) != 2 || e.git.landRemoved[0] != landDir || e.git.landRemoved[1] != landDir {
		t.Fatalf("removed land worktrees = %v, want %s before the add and after the red test", e.git.landRemoved, landDir)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("task worktree removed after a red merge test: %v", e.git.removed)
	}
	if _, err := os.Stat(e.git.worktrees[0]); err != nil {
		t.Fatalf("task worktree is gone: %v", err)
	}
	logs, err := filepath.Glob(filepath.Join(e.reportDir, id, "gate-*.log"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("failed merge-test output was not saved once: %v, %v", logs, err)
	}
	lines := eventLines(t, e.led, id, "test")
	want := "land: tests fail on the merge with main sha-1: true; output: " + logs[0]
	if len([]rune(want)) > maxGateLine {
		want = "land: tests fail on the merge with main sha-1: true; output: " + filepath.Join("inbox", id, filepath.Base(logs[0]))
	}
	if !containsLine(lines, want) {
		t.Fatalf("test events = %v, want %q", lines, want)
	}
}

// TestLandLockHeldWaitsThenStops: a claim held by another owner makes the land
// wait on the fake clock and stop "land busy" after the ttl.
func TestLandLockHeldWaitsThenStops(t *testing.T) {
	e := newEnv(t)
	if ok, err := e.led.Claim("land.main", "other", time.Hour); err != nil || !ok {
		t.Fatalf("hold the land lock: %v, %v", ok, err)
	}
	t0 := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	var jump bool
	var clockCalls int
	e.deps.Now = func() time.Time {
		if !jump {
			return time.Now()
		}
		clockCalls++
		if clockCalls == 1 {
			return t0
		}
		return t0.Add(time.Hour)
	}
	r := &landRunner{onCall: func(string) error {
		jump = true
		return nil
	}}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "land busy: other holds the land lock of main") {
		t.Fatalf("Run error = %v, want the land-busy stop", err)
	}
	wantCause(t, e.led, id, causeOutside)
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("task worktree removed on a land-busy stop: %v", e.git.removed)
	}
	if _, ok, err := e.led.Setting("land.main"); err != nil || !ok {
		t.Fatalf("the other owner's claim is gone: %v, %v", ok, err)
	}
}

// TestLandBaseMovedDuringTestRefuses: a base that moves during the merge test
// stops the land before the squash merge.
func TestLandBaseMovedDuringTestRefuses(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	e.git.headFn = func(n int) string {
		if n <= 4 {
			return "sha-base"
		}
		return "sha-new"
	}
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "land refused: main moved during the merge test") {
		t.Fatalf("Run error = %v, want the moved-base refusal", err)
	}
	wantCause(t, e.led, id, causeOutside)
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("task worktree removed after the refusal: %v", e.git.removed)
	}
}

// TestContinueAfterMergeRedRetests: a continue at the verified checkpoint runs
// the merge test again, and a green second run lands.
func TestContinueAfterMergeRedRetests(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, e, id, "VERDICT: OK")
	addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: "other", Model: "rev-model"})
	movedBase(&e)
	r := &landRunner{}
	r.onCall = func(dir string) error {
		if !strings.HasSuffix(dir, ".land") {
			return nil
		}
		r.landRuns++
		if r.landRuns == 1 {
			return errors.New("exit 1")
		}
		return nil
	}
	e.deps.TestRunner = r.run

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || !strings.Contains(err.Error(), "tests fail on the merge") {
		t.Fatalf("first Continue error = %v, want the red merge stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("second Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if r.landRuns != 2 {
		t.Fatalf("merge test runs = %d, want 2", r.landRuns)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestLandTreeMismatchStops: a landed commit whose tree differs from the
// tested merge stops outside, and the commit stays.
func TestLandTreeMismatchStops(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	e.git.treeFn = func(string) (string, error) { return "tree-other", nil }
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "the landed tree differs from the tested merge") {
		t.Fatalf("Run error = %v, want the tree mismatch stop", err)
	}
	wantCause(t, e.led, id, causeOutside)
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want the commit to stay", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("task worktree removed after the mismatch: %v", e.git.removed)
	}
	if len(e.git.treeCalls) != 1 {
		t.Fatalf("TreeOf calls = %v, want one", e.git.treeCalls)
	}
}

// TestLandMergeUsesLandBranch: the moved-base land adds and removes the land
// worktree on the task's land branch.
func TestLandMergeUsesLandBranch(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := "anjir2-land/" + id
	if len(e.git.landAddBranches) != 1 || e.git.landAddBranches[0] != want {
		t.Fatalf("added land branches = %v, want %s", e.git.landAddBranches, want)
	}
	if len(e.git.landRemoveBranches) != 2 || e.git.landRemoveBranches[0] != want || e.git.landRemoveBranches[1] != want {
		t.Fatalf("removed land branches = %v, want %s before the add and after the land", e.git.landRemoveBranches, want)
	}
	wantStatus(t, e.led, id, "done")
}

// TestLandMergeLeftoverRemovedWithBranch: a .land directory a crashed land
// left behind is removed with the land branch before the add.
func TestLandMergeLeftoverRemovedWithBranch(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	r := &landRunner{onCall: func(dir string) error {
		if strings.HasSuffix(dir, ".land") {
			return nil
		}
		return os.MkdirAll(dir+".land", 0o755)
	}}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	landDir := e.git.worktrees[0] + ".land"
	want := "anjir2-land/" + id
	if len(e.git.landRemoved) < 2 || e.git.landRemoved[0] != landDir {
		t.Fatalf("removed land worktrees = %v, want %s first", e.git.landRemoved, landDir)
	}
	if got := e.git.landRemoveBranches[0]; got != want {
		t.Fatalf("removed land branch = %s, want %s", got, want)
	}
	if len(e.git.landAddBranches) != 1 || e.git.landAddBranches[0] != want {
		t.Fatalf("added land branches = %v, want %s", e.git.landAddBranches, want)
	}
	if _, err := os.Stat(landDir); !os.IsNotExist(err) {
		t.Fatalf("the leftover land directory survived: %v", err)
	}
	wantStatus(t, e.led, id, "done")
}

// containsLine reports whether lines holds want.
func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}
