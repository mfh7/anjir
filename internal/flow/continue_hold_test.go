package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// heldBranch reads the branch a held task kept.
func heldBranch(t *testing.T, e env, id string) string {
	t.Helper()
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Branch == "" {
		t.Fatal("task has no branch, want it kept")
	}
	return task.Branch
}

// heldLandedLines returns the task's landed merge lines.
func heldLandedLines(t *testing.T, e env, id string) []string {
	t.Helper()
	var out []string
	for _, line := range mergeLines(t, e, id) {
		if strings.HasPrefix(line, landedPrefix) {
			out = append(out, line)
		}
	}
	return out
}

// heldLandingDispatches returns the task's landing dispatch lines.
func heldLandingDispatches(t *testing.T, e env, id string) []string {
	t.Helper()
	var out []string
	for _, line := range dispatchLines(t, e.led, id) {
		if strings.HasPrefix(line, heldLandingPrefix) {
			out = append(out, line)
		}
	}
	return out
}

// crashedHeldFixture is a crashed held task with its landing dispatch already
// written and a dead client.
func crashedHeldFixture(t *testing.T, base string) (env, string, string) {
	t.Helper()
	e, id, dir := crashedHeld(t, "")
	if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+base); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
	return e, id, dir
}

// heldLandedFixture is crashedHeldFixture with the anjir2-written landed line
// newer than the held-ready event.
func heldLandedFixture(t *testing.T, base string) (env, string, string) {
	t.Helper()
	e, id, dir := crashedHeldFixture(t, base)
	branch := heldBranch(t, e, id)
	if err := e.led.AddEvent(id, "merge", fmt.Sprintf("landed %s into %s as %s; verified %s", branch, base, "sha-c", "sha-1")); err != nil {
		t.Fatalf("AddEvent merge: %v", err)
	}
	return e, id, dir
}

// wantNoApplyHeld fails when the task shows any apply write or apply start.
func wantNoApplyHeld(t *testing.T, e env, id string) {
	t.Helper()
	for _, rec := range eventRecords(t, e, id) {
		if strings.HasPrefix(rec, "dispatch apply:") || strings.HasPrefix(rec, "merge applied ") {
			t.Fatalf("apply event recorded: %q", rec)
		}
	}
	if len(e.git.applies) != 0 {
		t.Fatalf("ApplyTree calls = %v, want none", e.git.applies)
	}
	if _, err := os.Stat(applyStartPath(e.reportDir, id)); !os.IsNotExist(err) {
		t.Fatalf("apply-start file exists or cannot be read: %v", err)
	}
}

// wantNoHeldWrites fails unless a refused ready held continue wrote nothing.
func wantNoHeldWrites(t *testing.T, e env, id string, before []string, pid int) {
	t.Helper()
	wantStatus(t, e.led, id, "ready")
	if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("events changed:\nbefore %q\nafter  %q", before, got)
	}
	if got := clientPIDOf(t, e, id); got != pid {
		t.Fatalf("client pid = %d, want the unchanged %d", got, pid)
	}
	if len(e.git.landed) != 0 || len(e.git.landAdds) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
		t.Fatalf("landed %v adds %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.landAdds, e.git.removed, e.git.landedCommitCalls)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueLands: a held ready squash task lands once on continue and
// cleans its worktree, branch and scratch folder.
func TestHeldContinueLands(t *testing.T) {
	e, id := runHoldSquash(t, false)
	branch := heldBranch(t, e, id)
	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task onto main", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 || e.git.landed[0] != [3]string{branch, "main", "Fix x (T-1)"} {
		t.Fatalf("landed = %v, want one LandVerified with the message", e.git.landed)
	}
	landed := heldLandedLines(t, e, id)
	wantLine := fmt.Sprintf("landed %s into main as sha-1; verified sha-1", branch)
	if len(landed) != 1 || landed[0] != wantLine {
		t.Fatalf("landed merge lines = %q, want [%q]", landed, wantLine)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != e.git.worktrees[0] {
		t.Fatalf("removed = %v, want the worktree once", e.git.removed)
	}
	if _, err := os.Stat(scratch.Dir(e.repo, id)); !os.IsNotExist(err) {
		t.Fatalf("scratch dir exists, want removed: %v", err)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 || got[0] != "land: held task onto main" {
		t.Fatalf("landing dispatches = %q, want one", got)
	}
	if got := continueCount(mustEvents(t, e, id)); got != 0 {
		t.Fatalf("continue count = %d, want 0: a landing dispatch is not a continue", got)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueDryRun: a dry run answers the landing plan in one line and
// writes nothing, clean or dirty.
func TestHeldContinueDryRun(t *testing.T) {
	tests := []struct {
		name  string
		dirty bool
		want  string
	}{
		{name: "clean", want: "continue T-1: land onto main at aaaaaa1"},
		{name: "dirty", dirty: true, want: "continue T-1: land onto main at aaaaaa1; the main checkout is not clean, T-1 stays ready"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, id := runHoldSquash(t, false)
			e.git.checkoutFn = func() (string, string, error) { return "aaaaaa1", "main", nil }
			if tc.dirty {
				e.git.dirty = map[string]bool{e.repo: true}
			}
			before := eventRecords(t, e, id)
			pid := clientPIDOf(t, e, id)
			line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
			if err != nil {
				t.Fatalf("Continue(dry): %v", err)
			}
			if line != tc.want {
				t.Fatalf("line = %q, want %q", line, tc.want)
			}
			wantNoHeldWrites(t, e, id, before, pid)
		})
	}
}

// TestHeldContinueRefusals: every invalid ready continuation refuses before
// any claim or write.
func TestHeldContinueRefusals(t *testing.T) {
	t.Run("reviewer lane", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{Reviewer: Lane{Harness: "other", Model: "m"}, Decision: "D-1"})
		if want := continueRefused + "a ready task takes no reviewer lane change"; err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	t.Run("apply mode", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		e.project.Land.Mode = config.LandApply
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		want := fmt.Sprintf("task %s was held with --hold in squash mode, but [land] mode is not squash; set mode = \"squash\" again or close it", id)
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || err.Error() != continueRefused+want {
			t.Fatalf("Continue = %v, want %q", err, continueRefused+want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	t.Run("missing worktree", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		_, worktree, _, err := e.led.TaskRequest(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(worktree); err != nil {
			t.Fatal(err)
		}
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		want := fmt.Sprintf("the worktree %s of ready task %s is missing; close it", worktree, id)
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || err.Error() != continueRefused+want {
			t.Fatalf("Continue = %v, want %q", err, continueRefused+want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	t.Run("dirty main", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		e.git.dirty = map[string]bool{e.repo: true}
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := fmt.Sprintf("continue %s: the main checkout is not clean; %s stays ready", id, id)
		if line != want {
			t.Fatalf("line = %q, want %q", line, want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	t.Run("no held-ready event", func(t *testing.T) {
		e := newEnv(t)
		req := applyReq()
		req.Hold = true
		id, _ := seedStopped(t, e, req)
		if err := e.led.SetStatus(id, "ready"); err != nil {
			t.Fatal(err)
		}
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		want := fmt.Sprintf("task %s has no held-ready event; close it", id)
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || err.Error() != continueRefused+want {
			t.Fatalf("Continue = %v, want %q", err, continueRefused+want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	t.Run("base too long", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		e.project.BaseBranch = strings.Repeat("b", 1000)
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		want := continueRefused + "base branch name too long for the landing record"
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil || err.Error() != want {
			t.Fatalf("Continue = %v, want %q", err, want)
		}
		wantNoHeldWrites(t, e, id, before, pid)
	})
	for _, tc := range []struct {
		name string
		add  func(t *testing.T, e env, id string)
	}{
		{
			name: "orphan landing dispatch",
			add: func(t *testing.T, e env, id string) {
				if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "orphan landed line",
			add: func(t *testing.T, e env, id string) {
				if err := e.led.AddEvent(id, "merge", "landed main into main as sha-c; verified sha-1"); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			req := applyReq()
			req.Hold = true
			id, _ := seedStopped(t, e, req)
			addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
			addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
			tc.add(t, e, id)
			beforeLanded := len(heldLandedLines(t, e, id))
			want := fmt.Sprintf("task %s has no held-ready event; close it", id)
			_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("Continue = %v, want %q", err, want)
			}
			wantStatus(t, e.led, id, "stopped")
			if len(e.git.landed) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
				t.Fatalf("landed %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.removed, e.git.landedCommitCalls)
			}
			if got := heldLandedLines(t, e, id); len(got) != beforeLanded {
				t.Fatalf("landed lines = %q, want no landing evidence created", got)
			}
			wantNoApplyHeld(t, e, id)
		})
	}
}

// TestHeldContinueMovedBaseRetests: a held continue whose base moved re-tests
// the squash on the moved base and lands once.
func TestHeldContinueMovedBaseRetests(t *testing.T) {
	e, id := runHoldSquash(t, false)
	movedBase(&e)
	e.deps.TestRunner = (&landRunner{}).run
	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task onto main", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landAdds) != 1 || len(e.git.landed) != 1 {
		t.Fatalf("land worktrees = %v, landed = %v; want one re-test and one landing", e.git.landAdds, e.git.landed)
	}
	if got := heldLandedLines(t, e, id); len(got) != 1 {
		t.Fatalf("landed lines = %q, want one", got)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueReusesDispatch: an existing landing dispatch is reused, not
// written twice, and is not counted as a continue.
func TestHeldContinueReusesDispatch(t *testing.T) {
	e, id := runHoldSquash(t, false)
	if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
		t.Fatal(err)
	}
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if got := heldLandingDispatches(t, e, id); len(got) != 1 {
		t.Fatalf("landing dispatches = %q, want exactly one", got)
	}
	if got := continueCount(mustEvents(t, e, id)); got != 0 {
		t.Fatalf("continue count = %d, want 0", got)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueRecordedBase: a landing dispatch naming another base stops
// outside for a ready restart and for W1/W2 crash recovery, while W3 cleans up
// from the anjir2-written landed line without comparing bases.
func TestHeldContinueRecordedBase(t *testing.T) {
	t.Run("ready restart", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
			t.Fatal(err)
		}
		e.project.BaseBranch = "other"
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), "named base main") || !strings.Contains(err.Error(), "now other") {
			t.Fatalf("Continue = %v, want an outside stop naming both bases", err)
		}
		wantStatus(t, e.led, id, "stopped")
		if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
			t.Fatalf("causes = %q, want the last outside", got)
		}
		if got := clientPIDOf(t, e, id); got != pid {
			t.Fatalf("client pid = %d, want unchanged %d", got, pid)
		}
		if len(e.git.landed) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
			t.Fatalf("landed %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.removed, e.git.landedCommitCalls)
		}
		if heldBranch(t, e, id) == "" {
			t.Fatal("branch gone, want kept")
		}
		if got := eventRecords(t, e, id); len(got) <= len(before) {
			t.Fatalf("events = %q, want the outside stop recorded", got)
		}
		wantNoApplyHeld(t, e, id)
	})
	t.Run("malformed dispatch", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix); err != nil {
			t.Fatal(err)
		}
		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), "malformed") {
			t.Fatalf("Continue = %v, want the malformed record stop", err)
		}
		wantStatus(t, e.led, id, "stopped")
		if len(e.git.landed) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
			t.Fatalf("landed %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.removed, e.git.landedCommitCalls)
		}
		wantNoApplyHeld(t, e, id)
	})
	for _, tc := range []struct {
		name string
		// found makes the helper report a matching commit, as W2 would.
		found bool
	}{
		{name: "crash W1"},
		{name: "crash W2", found: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, id, dir := crashedHeldFixture(t, "main")
			e.project.BaseBranch = "other"
			if tc.found {
				e.git.landedCommit = "sha-c"
				e.git.landedCommitOK = true
			}
			_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err == nil || !strings.Contains(err.Error(), "named base main") || !strings.Contains(err.Error(), "now other") {
				t.Fatalf("Continue = %v, want an outside stop naming both bases", err)
			}
			wantStatus(t, e.led, id, "stopped")
			if e.git.landedCommitCalls != 0 || len(e.git.landed) != 0 {
				t.Fatalf("landedCommitCalls %d landed %v, want none", e.git.landedCommitCalls, e.git.landed)
			}
			if got := heldLandedLines(t, e, id); len(got) != 0 {
				t.Fatalf("landed lines = %q, want none", got)
			}
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("worktree gone, want kept: %v", err)
			}
			if len(e.git.removed) != 0 || heldBranch(t, e, id) == "" {
				t.Fatalf("removed %v, branch %q; want both kept", e.git.removed, heldBranch(t, e, id))
			}
			wantNoApplyHeld(t, e, id)
		})
	}
	t.Run("crash W3", func(t *testing.T) {
		e, id, _ := heldLandedFixture(t, "main")
		e.project.BaseBranch = "other"
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if got := heldLandedLines(t, e, id); len(got) != 1 {
			t.Fatalf("landed lines = %q, want the one landed line", got)
		}
		if e.git.landedCommitCalls != 0 || len(e.git.landed) != 0 {
			t.Fatalf("landedCommitCalls %d landed %v, want none", e.git.landedCommitCalls, e.git.landed)
		}
		wantNoApplyHeld(t, e, id)
	})
}

// TestHeldContinueLivePID: a live pid already claimed while the task still
// reads ready makes a second caller refuse before the claim.
func TestHeldContinueLivePID(t *testing.T) {
	e, id := runHoldSquash(t, false)
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatal(err)
	}
	e.deps.PID = func() int { return 9999 }
	e.deps.ClientAlive = func(pid int) bool { return pid == 4242 }
	before := eventRecords(t, e, id)
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if want := continueRefused + "another client took the task"; err == nil || err.Error() != want {
		t.Fatalf("Continue = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "ready")
	if got := clientPIDOf(t, e, id); got != 4242 {
		t.Fatalf("client pid = %d, want unchanged 4242", got)
	}
	if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("events changed:\nbefore %q\nafter  %q", before, got)
	}
	if len(e.git.landed) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
		t.Fatalf("landed %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.removed, e.git.landedCommitCalls)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueDispatchCount: only continue: dispatches count as continues;
// a landing dispatch counts as neither a continue nor an uncounted one.
func TestHeldContinueDispatchCount(t *testing.T) {
	land := ledger.Event{ID: 1, Kind: "dispatch", Time: "2026-01-01T10:00:00Z", Line: heldLandingPrefix + "main"}
	if got := continueCount([]ledger.Event{land}); got != 0 {
		t.Fatalf("continueCount on a landing dispatch = %d, want 0", got)
	}
	if got := uncountedContinues([]ledger.Event{land}, nil); got != 0 {
		t.Fatalf("uncountedContinues on a landing dispatch = %d, want 0", got)
	}
	continued := []ledger.Event{
		{ID: 2, Kind: "dispatch", Time: "2026-01-01T10:00:00Z", Line: "continue: at held cleanup after an outside stop (1 of 3)"},
		{ID: 3, Kind: "escalate", Time: "2026-01-01T10:00:01Z", Line: noLaneStartedLine},
	}
	if got := continueCount(continued); got != 1 {
		t.Fatalf("continueCount on a continue dispatch = %d, want 1", got)
	}
	if got := uncountedContinues(continued, nil); got != 1 {
		t.Fatalf("uncountedContinues on a continue dispatch = %d, want 1", got)
	}
	mixed := append([]ledger.Event{land}, continued...)
	if got := continueCount(mixed); got != 1 {
		t.Fatalf("continueCount on mixed dispatches = %d, want 1", got)
	}
	if got := uncountedContinues(mixed, nil); got != 1 {
		t.Fatalf("uncountedContinues on mixed dispatches = %d, want 1", got)
	}
}

// TestHeldContinueCrashW1BeforeLock: a crash after the landing dispatch and
// before the lock lands the task once and ends it done.
func TestHeldContinueCrashW1BeforeLock(t *testing.T) {
	e, id, _ := crashedHeldFixture(t, "main")
	branch := heldBranch(t, e, id)
	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantLine := fmt.Sprintf("continue %s: land after a client crash (pid 4242) (1 of 3)", id)
	if line != wantLine {
		t.Fatalf("line = %q, want %q", line, wantLine)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 || e.git.landed[0] != [3]string{branch, "main", "Fix x (T-1)"} {
		t.Fatalf("landed = %v, want one LandVerified", e.git.landed)
	}
	if got := heldLandedLines(t, e, id); len(got) != 1 {
		t.Fatalf("landed lines = %q, want one", got)
	}
	if e.git.landedCommitCalls != 1 {
		t.Fatalf("landedCommitCalls = %d, want 1", e.git.landedCommitCalls)
	}
	if len(e.git.removed) != 1 {
		t.Fatalf("removed = %v, want the worktree once", e.git.removed)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueCrashW1Staged: a staged squash left dirty in main stops on
// the checkout guard without a second land, and keeps the worktree and branch.
func TestHeldContinueCrashW1Staged(t *testing.T) {
	e, id, dir := crashedHeldFixture(t, "main")
	branch := heldBranch(t, e, id)
	// The crashed client had already called LandVerified once.
	e.git.landed = [][3]string{{branch, "main", "Fix x (T-1)"}}
	e.git.dirtyFiles = func(int) []string { return []string{"file.txt"} }
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "the main checkout changed during the run: file.txt") {
		t.Fatalf("Continue = %v, want the checkout guard stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
		t.Fatalf("causes = %q, want the last outside", got)
	}
	for _, name := range e.git.order {
		if name == "land" {
			t.Fatal("LandVerified called a second time after the staged squash")
		}
	}
	if len(e.git.landed) != 1 || len(e.git.removed) != 0 || e.git.commits != 0 {
		t.Fatalf("landed %v removed %v commits %d, want no second land or cleanup", e.git.landed, e.git.removed, e.git.commits)
	}
	if got := heldLandedLines(t, e, id); len(got) != 0 {
		t.Fatalf("landed lines = %q, want none", got)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
	if heldBranch(t, e, id) == "" {
		t.Fatal("branch gone, want kept")
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueCrashW2LandedCommit: the helper proves a committed match and
// the continue records it without a second land, at the base head or later.
func TestHeldContinueCrashW2LandedCommit(t *testing.T) {
	for _, baseHead := range []string{"sha-c", "sha-d"} {
		t.Run(baseHead, func(t *testing.T) {
			e, id, _ := crashedHeldFixture(t, "main")
			branch := heldBranch(t, e, id)
			e.git.landedCommit = "sha-c"
			e.git.landedCommitOK = true
			e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-fork", nil }
			e.git.headFn = func(n int) string {
				if n == 3 {
					return baseHead
				}
				return "sha-1"
			}
			line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantLine := fmt.Sprintf("continue %s: land after a client crash (pid 4242) (1 of 3)", id)
			if line != wantLine {
				t.Fatalf("line = %q, want %q", line, wantLine)
			}
			wantStatus(t, e.led, id, "done")
			if len(e.git.landed) != 0 {
				t.Fatalf("landed = %v, want no second land", e.git.landed)
			}
			landed := heldLandedLines(t, e, id)
			wantLanded := fmt.Sprintf("landed %s into main as sha-c; verified sha-1", branch)
			if len(landed) != 1 || landed[0] != wantLanded {
				t.Fatalf("landed lines = %q, want [%q]", landed, wantLanded)
			}
			wantArgs := [4]string{"main", "sha-fork", "sha-1", "Fix x (T-1)"}
			if e.git.landedCommitCalls != 1 || e.git.landedCommitArgs[0] != wantArgs {
				t.Fatalf("landedCommit calls %d args %v, want one %v", e.git.landedCommitCalls, e.git.landedCommitArgs, wantArgs)
			}
			if len(e.git.removed) != 1 {
				t.Fatalf("removed = %v, want the worktree once", e.git.removed)
			}
			wantNoApplyHeld(t, e, id)
		})
	}
}

// TestHeldContinueCollisionStops: a helper error from a content mismatch, an
// ambiguity or a moved-base squash stops outside and keeps the work.
func TestHeldContinueCollisionStops(t *testing.T) {
	tests := []struct {
		name  string
		moved bool
		err   error
		shas  []string
	}{
		{
			name: "content mismatch",
			err:  fmt.Errorf("commit %s has the task's subject and its content does not match verified %s", "sha-b", "sha-1"),
			shas: []string{"sha-b", "sha-1"},
		},
		{
			name: "ambiguous match",
			err:  fmt.Errorf("commits %s and %s both have the task's subject and matching content: ambiguous", "sha-b", "sha-c"),
			shas: []string{"sha-b", "sha-c"},
		},
		{
			name:  "moved base same-file mismatch",
			moved: true,
			err:   fmt.Errorf("commit %s has the task's subject and its content does not match verified %s", "sha-b", "sha-1"),
			shas:  []string{"sha-b", "sha-1"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e, id, dir := crashedHeldFixture(t, "main")
			if tc.moved {
				e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-fork", nil }
			}
			e.git.landedCommitErr = tc.err
			_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err == nil || !strings.Contains(err.Error(), "find landed commit:") {
				t.Fatalf("Continue = %v, want the helper error stop", err)
			}
			for _, sha := range tc.shas {
				if !strings.Contains(err.Error(), sha) {
					t.Fatalf("Continue = %v, want it to name %s", err, sha)
				}
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
				t.Fatalf("causes = %q, want the last outside", got)
			}
			if e.git.landedCommitCalls != 1 || len(e.git.landed) != 0 || len(e.git.removed) != 0 {
				t.Fatalf("landedCommitCalls %d landed %v removed %v, want one helper call and no land or cleanup", e.git.landedCommitCalls, e.git.landed, e.git.removed)
			}
			if got := heldLandedLines(t, e, id); len(got) != 0 {
				t.Fatalf("landed lines = %q, want none", got)
			}
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("worktree gone, want kept: %v", err)
			}
			if heldBranch(t, e, id) == "" {
				t.Fatal("branch gone, want kept")
			}
			wantNoApplyHeld(t, e, id)
		})
	}
}

// heldRemoveGit records the branch RemoveWorktree is asked to delete.
type heldRemoveGit struct {
	*fakeGit
	branches []string
}

func (g *heldRemoveGit) RemoveWorktree(repo, dir, branch string) error {
	g.branches = append(g.branches, branch)
	return g.fakeGit.RemoveWorktree(repo, dir, branch)
}

// TestHeldContinueCrashW3Cleanup: an anjir2-written landed line proves the
// landing, so cleanup runs without a tip or worktree read, with the directory
// present or gone, and the limit still refuses.
func TestHeldContinueCrashW3Cleanup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		absent bool
	}{
		{name: "worktree present"},
		{name: "worktree gone branch left", absent: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, id, dir := heldLandedFixture(t, "main")
			branch := heldBranch(t, e, id)
			rg := &heldRemoveGit{fakeGit: e.git}
			e.deps.Git = rg
			if tc.absent {
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
			}
			e.git.headErr = errors.New("no tip read for a landed cleanup")
			before := eventRecords(t, e, id)
			line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if err != nil {
				t.Fatalf("Continue: %v", err)
			}
			wantLine := fmt.Sprintf("continue %s: held cleanup after a client crash (pid 4242) (1 of 3)", id)
			if line != wantLine {
				t.Fatalf("line = %q, want %q", line, wantLine)
			}
			wantStatus(t, e.led, id, "done")
			if len(e.git.removed) != 1 || e.git.removed[0] != dir {
				t.Fatalf("removed = %v, want the original worktree dir %s", e.git.removed, dir)
			}
			if len(rg.branches) != 1 || rg.branches[0] != branch {
				t.Fatalf("branch removals = %q, want [%s]", rg.branches, branch)
			}
			if got := heldLandedLines(t, e, id); len(got) != 1 {
				t.Fatalf("landed lines = %q, want the one landed line", got)
			}
			if len(e.git.landed) != 0 || e.git.landedCommitCalls != 0 || len(e.git.cleanDirs) != 0 || e.git.headCalls != 0 {
				t.Fatalf("landed %v landedCommitCalls %d cleanDirs %v headCalls %d, want no land, helper or worktree read", e.git.landed, e.git.landedCommitCalls, e.git.cleanDirs, e.git.headCalls)
			}
			if got := eventRecords(t, e, id); len(got) <= len(before) {
				t.Fatalf("events = %q, want the cleanup dispatch and landed proof only", got)
			}
			if _, err := os.Stat(scratch.Dir(e.repo, id)); !os.IsNotExist(err) {
				t.Fatalf("scratch dir exists, want removed: %v", err)
			}
			wantNoApplyHeld(t, e, id)
		})
	}
	t.Run("limited", func(t *testing.T) {
		e, id, dir := heldLandedFixture(t, "main")
		for i := 1; i <= continueLimit; i++ {
			if err := e.led.AddEvent(id, "dispatch", fmt.Sprintf("continue: at land after an outside stop (%d of 3)", i)); err != nil {
				t.Fatal(err)
			}
		}
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		want := "continue is limited to 3; this task already used 3"
		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Continue = %v, want the limit refusal %q", err, want)
		}
		if task, err := e.led.Task(id); err != nil || task.Status != "working" {
			t.Fatalf("task = %+v, %v; want status working unchanged", task, err)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed:\nbefore %q\nafter  %q", before, got)
		}
		if got := clientPIDOf(t, e, id); got != pid {
			t.Fatalf("client pid = %d, want unchanged %d", got, pid)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Fatalf("worktree gone, want kept: %v", err)
		}
		if heldBranch(t, e, id) == "" || len(e.git.removed) != 0 || len(e.git.landed) != 0 {
			t.Fatalf("removed %v landed %v branch %q, want worktree and branch kept and no land", e.git.removed, e.git.landed, heldBranch(t, e, id))
		}
		wantNoApplyHeld(t, e, id)
	})
}

// TestHeldContinueCrashResumeRefuses: at W0-W3 a resume of a dead client with
// no running run refuses, records one escalate and leaves everything else.
func TestHeldContinueCrashResumeRefuses(t *testing.T) {
	fixtures := map[string]func(t *testing.T) (env, string, string){
		"W0": func(t *testing.T) (env, string, string) {
			return crashedHeld(t, "")
		},
		"W1": func(t *testing.T) (env, string, string) {
			return crashedHeldFixture(t, "main")
		},
		"W2": func(t *testing.T) (env, string, string) {
			e, id, dir := crashedHeldFixture(t, "main")
			e.git.landedCommit = "sha-c"
			e.git.landedCommitOK = true
			return e, id, dir
		},
		"W3": func(t *testing.T) (env, string, string) {
			return heldLandedFixture(t, "main")
		},
	}
	for name, fixture := range fixtures {
		t.Run(name, func(t *testing.T) {
			e, id, dir := fixture(t)
			before := eventRecords(t, e, id)
			refuse := func() {
				t.Helper()
				if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil || !strings.Contains(err.Error(), "no running run") {
					t.Fatalf("Resume = %v, want the no-running-run refusal", err)
				}
			}
			refuse()
			refuse()
			if task, err := e.led.Task(id); err != nil || task.Status != "working" {
				t.Fatalf("task = %+v, %v; want status working unchanged", task, err)
			}
			if got := clientPIDOf(t, e, id); got != 4242 {
				t.Fatalf("client pid = %d, want unchanged 4242", got)
			}
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("worktree gone, want kept: %v", err)
			}
			var escalates, nonRefusal []string
			for _, rec := range eventRecords(t, e, id) {
				if strings.HasPrefix(rec, "escalate ") {
					escalates = append(escalates, rec)
				} else {
					nonRefusal = append(nonRefusal, rec)
				}
			}
			if len(escalates) != 1 {
				t.Fatalf("escalate events = %q, want exactly one after two refusals", escalates)
			}
			if strings.Join(nonRefusal, "\n") != strings.Join(before, "\n") {
				t.Fatalf("non-refusal events changed:\nbefore %q\nafter  %q", before, nonRefusal)
			}
			if len(e.git.landed) != 0 || len(e.git.removed) != 0 || e.git.landedCommitCalls != 0 {
				t.Fatalf("landed %v removed %v landedCommitCalls %d, want none", e.git.landed, e.git.removed, e.git.landedCommitCalls)
			}
			wantNoApplyHeld(t, e, id)
		})
	}
}

// TestHeldContinueNoChangeStops: an absent helper match followed by
// ErrNothingToLand stops outside without a landed event.
func TestHeldContinueNoChangeStops(t *testing.T) {
	e, id, dir := crashedHeldFixture(t, "main")
	e.git.landErr = gitx.ErrNothingToLand
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "land failed: nothing to land") {
		t.Fatalf("Continue = %v, want the nothing-to-land stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
		t.Fatalf("causes = %q, want the last outside", got)
	}
	if got := heldLandedLines(t, e, id); len(got) != 0 {
		t.Fatalf("landed lines = %q, want none", got)
	}
	if e.git.landedCommitCalls != 1 || len(e.git.landed) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("landedCommitCalls %d landed %v removed %v, want one helper call, no land and no cleanup", e.git.landedCommitCalls, e.git.landed, e.git.removed)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueMergeBaseError: a merge base read error stops outside and
// never calls the helper or lands.
func TestHeldContinueMergeBaseError(t *testing.T) {
	e, id, dir := crashedHeldFixture(t, "main")
	e.git.landedCommit = "sha-c"
	e.git.landedCommitOK = true
	e.git.mergeBaseFn = func(string, string) (string, error) { return "", errors.New("merge base boom") }
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "read the merge base: merge base boom") {
		t.Fatalf("Continue = %v, want the merge base stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
		t.Fatalf("causes = %q, want the last outside", got)
	}
	if e.git.landedCommitCalls != 0 || len(e.git.landed) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("landedCommitCalls %d landed %v removed %v, want no helper, no land and no cleanup", e.git.landedCommitCalls, e.git.landed, e.git.removed)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
	if heldBranch(t, e, id) == "" {
		t.Fatal("branch gone, want kept")
	}
	wantNoApplyHeld(t, e, id)
}
