package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// toBranchDispatch writes the landing dispatch of a --to-branch continue.
func toBranchDispatch(t *testing.T, e env, id, base, branch string) {
	t.Helper()
	if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+base+heldToBranchCut+branch); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
}

// rewriteHeldRequest stores the task's request with the given merge sha and
// hold flag, for the ready-task refusals of a continue --to-branch.
func rewriteHeldRequest(t *testing.T, e env, id string, hold bool, mergeSHA string) {
	t.Helper()
	encoded, worktree, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest = %v, %v", ok, err)
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatal(err)
	}
	r.Hold = hold
	r.MergeSHA = mergeSHA
	out, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetTaskRequest(id, string(out), worktree); err != nil {
		t.Fatal(err)
	}
}

// TestHeldContinueToBranchLands: a held ready task continues onto a new branch
// carrying its own commits: the branch is created at the verified tip, the
// landing dispatch names it, the landed line proves it, and the squash land of
// the base never runs.
func TestHeldContinueToBranchLands(t *testing.T) {
	e, id := runHoldSquash(t, false)
	branch := heldBranch(t, e, id)
	// The base sits at its own commit: the merge base equals it (base unmoved)
	// and differs from the verified tip (the branch has commits).
	e.git.headByBranch = map[string]string{"main": "sha-0"}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-0", nil }
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task to branch feature/x", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.createdBranches) != 1 || e.git.createdBranches[0] != [2]string{"feature/x", "sha-1"} {
		t.Fatalf("createdBranches = %v, want one feature/x at sha-1", e.git.createdBranches)
	}
	if len(e.git.landed) != 0 || e.git.landedCommitCalls != 0 {
		t.Fatalf("landed %v landedCommitCalls %d, want no squash land", e.git.landed, e.git.landedCommitCalls)
	}
	landed := heldLandedLines(t, e, id)
	wantLine := fmt.Sprintf("landed %s onto branch feature/x as sha-1; verified sha-1", branch)
	if len(landed) != 1 || landed[0] != wantLine {
		t.Fatalf("landed merge lines = %q, want [%q]", landed, wantLine)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 || got[0] != "land: held task onto main to branch feature/x" {
		t.Fatalf("landing dispatches = %q, want the named branch", got)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != e.git.worktrees[0] {
		t.Fatalf("removed = %v, want the worktree once", e.git.removed)
	}
	if len(e.git.removedBranches) != 1 || e.git.removedBranches[0] != branch {
		t.Fatalf("removedBranches = %v, want the task branch only, never feature/x", e.git.removedBranches)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueToBranchDryRun: the dry run names the branch in the plan
// line and writes nothing, clean or dirty.
func TestHeldContinueToBranchDryRun(t *testing.T) {
	tests := []struct {
		name   string
		dirty  bool
		checks int // target lookups, clean row only (GitHub #62)
		want   string
	}{
		{name: "clean", checks: 1, want: "continue T-1: land onto main at aaaaaa1 to branch feature/x"},
		{name: "dirty", dirty: true, want: "continue T-1: land onto main at aaaaaa1 to branch feature/x; the main checkout is not clean, T-1 stays ready"},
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
			line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true,
				ContinueOptions{ToBranch: "feature/x"})
			if err != nil {
				t.Fatalf("ContinueWith(dry): %v", err)
			}
			if line != tc.want {
				t.Fatalf("line = %q, want %q", line, tc.want)
			}
			wantNoHeldWrites(t, e, id, before, pid)
			if len(e.git.createdBranches) != 0 || len(e.git.branchChecks) != tc.checks || len(e.git.ontoCalls) != 0 {
				t.Fatalf("createdBranches %v branchChecks %v ontoCalls %v, want no branch made and %d lookups", e.git.createdBranches, e.git.branchChecks, e.git.ontoCalls, tc.checks)
			}
		})
	}
}

// TestHeldContinueToBranchRefusals: every invalid --to-branch command line
// refuses before any claim or write.
func TestHeldContinueToBranchRefusals(t *testing.T) {
	rows := []struct {
		name string
		twee func(e *env)
		give string
		want string
	}{
		{
			name: "branch exists",
			twee: func(e *env) { e.git.branchFn = func(string) (bool, error) { return true, nil } },
			give: "feature/x",
			want: "branch feature/x already exists: pick another name or remove it; the base, the task and its worktree are untouched",
		},
		{
			name: "branch lookup fails",
			twee: func(e *env) {
				e.git.branchFn = func(string) (bool, error) { return false, errors.New("branch lookup boom") }
			},
			give: "feature/x",
			want: "look up branch feature/x: branch lookup boom",
		},
		{
			name: "bad name",
			twee: func(e *env) {
				e.git.validNameFn = func(string) error { return errors.New(`git branch: "bad name" is not a valid branch name`) }
			},
			give: "feature/x",
			want: `--to-branch: git branch: "bad name" is not a valid branch name`,
		},
		{
			name: "reserved prefix",
			give: "anjir2-x",
			want: "--to-branch anjir2-x: anjir2 reserves the anjir2- branch prefix",
		},
		{
			name: "name too long",
			give: strings.Repeat("x", 1000),
			want: "branch name too long for the landing record",
		},
		{
			name: "base moved",
			twee: func(e *env) {
				e.git.mergeBaseFn = func(string, string) (string, error) { return "fork-old", nil }
			},
			give: "feature/x",
			want: "--to-branch lands the task's own commits from the base it forked at, and main moved to sha-1 since; plain anjir2 continue T-1 lands the squash commit on it, or close it",
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			e, id := runHoldSquash(t, false)
			if row.twee != nil {
				row.twee(&e)
			}
			before := eventRecords(t, e, id)
			pid := clientPIDOf(t, e, id)
			_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
				ContinueOptions{ToBranch: row.give})
			if err == nil || err.Error() != continueRefused+row.want {
				t.Fatalf("ContinueWith = %v, want %q", err, continueRefused+row.want)
			}
			wantNoHeldWrites(t, e, id, before, pid)
			if len(e.git.createdBranches) != 0 {
				t.Fatalf("createdBranches = %v, want none", e.git.createdBranches)
			}
		})
	}
}

// TestContinueToBranchNeedsHeldReady: a stopped held task and a ready task
// that was not held refuse --to-branch before any plan or claim.
func TestContinueToBranchNeedsHeldReady(t *testing.T) {
	t.Run("open", func(t *testing.T) {
		e := newEnv(t)
		req := applyReq()
		req.Hold = true
		id, _ := seedStopped(t, e, req)
		if err := e.led.SetStatus(id, "open"); err != nil {
			t.Fatal(err)
		}
		before := eventRecords(t, e, id)
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := continueRefused + "--to-branch lands a held task at its landing; task T-1 is open; run the plain continue, then anjir2 continue T-1 --to-branch once it is stopped or ready"
		if err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q", got)
		}
		wantStatus(t, e.led, id, "open")
	})
	t.Run("ready but not held", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		rewriteHeldRequest(t, e, id, false, "")
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := continueRefused + "--to-branch lands a task held with run --hold; this task was not held, plain anjir2 continue applies it"
		if err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		wantStatus(t, e.led, id, "ready")
	})
	t.Run("merge task", func(t *testing.T) {
		e, id := runHoldSquash(t, false)
		rewriteHeldRequest(t, e, id, true, "deadbeef")
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := continueRefused + "--to-branch does not land a merge task; plain anjir2 continue T-1 lands it on main"
		if err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		wantStatus(t, e.led, id, "ready")
		if len(e.git.createdBranches) != 0 || len(e.git.branchChecks) != 0 {
			t.Fatalf("createdBranches %v branchChecks %v, want none", e.git.createdBranches, e.git.branchChecks)
		}
	})
	t.Run("stopped before landing", func(t *testing.T) {
		// A held task stopped inside its writer stage carries no landing
		// dispatch: --to-branch must not launch a writer or claim it.
		e := newEnv(t)
		req := applyReq()
		req.Hold = true
		id, _ := seedStopped(t, e, req)
		seedWriterStopRuns(t, e, id)
		before := eventRecords(t, e, id)
		pid := clientPIDOf(t, e, id)
		runs := e.herdr.runs
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := continueRefused + "--to-branch lands a held task at its landing; task T-1 is stopped before any landing dispatch; run the plain continue to reach the landing, then anjir2 continue T-1 --to-branch"
		if err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q", got)
		}
		wantStatus(t, e.led, id, "stopped")
		if got := clientPIDOf(t, e, id); got != pid {
			t.Fatalf("client pid = %d, want the unchanged %d", got, pid)
		}
		if e.herdr.runs != runs {
			t.Fatalf("herdr runs = %d, want %d: no writer may start", e.herdr.runs, runs)
		}
		if len(e.git.createdBranches) != 0 {
			t.Fatalf("createdBranches = %v, want none", e.git.createdBranches)
		}
	})
	t.Run("crashed working before landing", func(t *testing.T) {
		e := newEnv(t)
		deadClient(&e)
		req := applyReq()
		req.Hold = true
		id, _ := seedStopped(t, e, req)
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		before := eventRecords(t, e, id)
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := continueRefused + "--to-branch lands a held task at its landing; task T-1 is working before any landing dispatch; run the plain continue to reach the landing, then anjir2 continue T-1 --to-branch"
		if err == nil || err.Error() != want {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q", got)
		}
		wantStatus(t, e.led, id, "working")
	})
}

// TestContinueToBranchDispatchMismatch: a continue whose landing differs from
// the landing the dispatch recorded stops outside and names its exits; it
// never lands on the base behind the recorded branch.
func TestContinueToBranchDispatchMismatch(t *testing.T) {
	rows := []struct {
		name     string
		recorded string
		asked    string
		want     string
	}{
		{
			name:     "plain continue after a branch dispatch",
			recorded: "feature/x",
			want:     "the landing dispatch of T-1 named branch feature/x; run anjir2 continue T-1 --to-branch feature/x to finish it, or close it",
		},
		{
			name:     "another branch after a branch dispatch",
			recorded: "feature/x",
			asked:    "feature/y",
			want:     "the landing dispatch of T-1 named branch feature/x, not feature/y; run anjir2 continue T-1 --to-branch feature/x, or close it",
		},
		{
			name:     "branch continue after a base dispatch",
			recorded: "",
			asked:    "feature/x",
			want:     "the landing dispatch of T-1 named a landing onto main; plain anjir2 continue T-1 finishes it, or close it",
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			e, id, dir := crashedHeld(t, "")
			if row.recorded != "" {
				toBranchDispatch(t, e, id, "main", row.recorded)
			} else if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
				t.Fatalf("AddEvent: %v", err)
			}
			_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
				ContinueOptions{ToBranch: row.asked})
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("ContinueWith = %v, want %q", err, row.want)
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
				t.Fatalf("causes = %q, want the last outside", got)
			}
			if e.git.landedCommitCalls != 0 || len(e.git.landed) != 0 || len(e.git.createdBranches) != 0 || len(e.git.removed) != 0 {
				t.Fatalf("landedCommitCalls %d landed %v created %v removed %v, want no landing and no cleanup", e.git.landedCommitCalls, e.git.landed, e.git.createdBranches, e.git.removed)
			}
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("worktree gone, want kept: %v", err)
			}
			if heldBranch(t, e, id) == "" {
				t.Fatal("branch gone, want kept")
			}
		})
	}
}

// TestHeldContinueToBranchCrashLanded: a crashed --to-branch landing whose
// dispatch already names the branch and whose branch already holds the verified
// tip records the landed proof and only cleans up: the branch is never
// recreated.
func TestHeldContinueToBranchCrashLanded(t *testing.T) {
	e, id, _ := crashedHeld(t, "")
	branch := heldBranch(t, e, id)
	toBranchDispatch(t, e, id, "main", "feature/x")
	e.git.branchFn = func(name string) (bool, error) { return name == "feature/x", nil }
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if want := fmt.Sprintf("continue %s: land after a client crash (pid 4242) (1 of 3)", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.createdBranches) != 0 {
		t.Fatalf("createdBranches = %v, want none (the leftover branch proves the landing)", e.git.createdBranches)
	}
	landed := heldLandedLines(t, e, id)
	wantLine := fmt.Sprintf("landed %s onto branch feature/x as sha-1; verified sha-1", branch)
	if len(landed) != 1 || landed[0] != wantLine {
		t.Fatalf("landed merge lines = %q, want [%q]", landed, wantLine)
	}
	// The dispatch was reused: still exactly one landing dispatch.
	if got := heldLandingDispatches(t, e, id); len(got) != 1 {
		t.Fatalf("landing dispatches = %q, want one", got)
	}
	if len(e.git.removedBranches) != 1 || e.git.removedBranches[0] != branch {
		t.Fatalf("removedBranches = %v, want the task branch only", e.git.removedBranches)
	}
	wantNoApplyHeld(t, e, id)
}

// TestHeldContinueToBranchCrashBeforeBranch: a crash between the landing
// dispatch and the branch resume goes back through the landing itself (never
// an ordinary stage): the plan line says land, no run starts, and the branch
// lands on the retry.
func TestHeldContinueToBranchCrashBeforeBranch(t *testing.T) {
	e, id, _ := crashedHeld(t, "")
	branch := heldBranch(t, e, id)
	toBranchDispatch(t, e, id, "main", "feature/x")
	// The verified tip is one commit past the base: the plan gate lands.
	// The verified checkpoint is one commit past the base head.
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-2", Harness: "fake"})
	e.git.headByBranch = map[string]string{branch: "sha-2"}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-1", nil }
	runs := e.herdr.runs
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if !strings.Contains(line, "land after a client crash") {
		t.Fatalf("line = %q, want the plan gate landing the dispatch", line)
	}
	if e.herdr.runs != runs {
		t.Fatalf("herdr runs = %d, want %d: a recorded dispatch resumes no ordinary stage", e.herdr.runs, runs)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.createdBranches) != 1 || e.git.createdBranches[0] != [2]string{"feature/x", "sha-2"} {
		t.Fatalf("createdBranches = %v, want feature/x at sha-2", e.git.createdBranches)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 {
		t.Fatalf("landing dispatches = %q, want the recorded one reused", got)
	}
}

// TestHeldContinueToBranchBaseMovedAfterDispatch: the post-dispatch path
// compares the merge base to the base head too: a base that moved after the
// dispatch stops outside and creates no branch.
func TestHeldContinueToBranchBaseMovedAfterDispatch(t *testing.T) {
	e, id, _ := crashedHeld(t, "")
	branch := heldBranch(t, e, id)
	toBranchDispatch(t, e, id, "main", "feature/x")
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-2", Harness: "fake"})
	e.git.headByBranch = map[string]string{branch: "sha-2"}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "fork-old", nil }
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "the base main moved to sha-1 after the landing dispatch, past the commit the task forked at: nothing was written, run anjir2 close T-1, or re-run the ticket with anjir2 run \"...\" --supersedes T-1") {
		t.Fatalf("ContinueWith = %v, want the post-dispatch moved stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.createdBranches) != 0 || len(heldLandedLines(t, e, id)) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("created %v landed %q removed %v, want nothing written and no cleanup", e.git.createdBranches, heldLandedLines(t, e, id), e.git.removed)
	}
}

// TestHeldContinueToBranchRetrySameTask: a stopped branch landing retries with
// the same continue line the stop text prescribes: the status gate admits
// stopped, and once the named branch is gone the retry lands.
func TestHeldContinueToBranchRetrySameTask(t *testing.T) {
	e, id, _ := crashedHeld(t, "")
	branch := heldBranch(t, e, id)
	toBranchDispatch(t, e, id, "main", "feature/x")
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-2", Harness: "fake"})
	e.git.headByBranch = map[string]string{branch: "sha-2", "feature/x": "sha-9"}
	e.git.branchFn = func(name string) (bool, error) { return name == "feature/x", nil }
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-1", nil }
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "run anjir2 continue T-1 --to-branch feature/x again, or close it") {
		t.Fatalf("first continue = %v, want the wrong-tip stop naming the retry", err)
	}
	wantStatus(t, e.led, id, "stopped")
	// The user removes the branch: the same line now lands.
	e.git.branchFn = func(string) (bool, error) { return false, nil }
	if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"}); err != nil {
		t.Fatalf("retry ContinueWith: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.createdBranches) != 1 || e.git.createdBranches[0] != [2]string{"feature/x", "sha-2"} {
		t.Fatalf("createdBranches = %v, want the retry to land", e.git.createdBranches)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 {
		t.Fatalf("landing dispatches = %q, want one", got)
	}
	landed := heldLandedLines(t, e, id)
	if len(landed) != 1 || landed[0] != fmt.Sprintf("landed %s onto branch feature/x as sha-2; verified sha-2", branch) {
		t.Fatalf("landed lines = %q, want one proof", landed)
	}
}

// longBranchHeldReady seeds a ready held task whose branch is long, for the
// landing-proof bound of a fresh --to-branch continue.
func longBranchHeldReady(t *testing.T, branch, sha string) (env, string, string) {
	t.Helper()
	e := newEnv(t)
	deadClient(&e)
	e.herdr.paneGone = true
	e.deps.Herdr = noCloseHerdr{fakeHerdr: e.herdr, t: t}
	req := applyReq()
	req.Hold = true
	id, err := e.led.NewTask(req.Title, req.tier(), branch)
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	dir := filepath.Join(e.project.WorktreesDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, req), dir); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: sha, Harness: "fake"})
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(id, "merge", heldReadyLine(sha)); err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetStatus(id, "ready"); err != nil {
		t.Fatal(err)
	}
	return e, id, dir
}

// proofBoundBranch is the task-branch length that makes
// landedToBranchLine(branch, "feature/x", shaFiller, shaFiller) exactly
// maxEventRunes runes: the bound is measured with real-length ids, the same
// filler the production formula uses, so the accepted line sits on the cut.
const proofBoundBranch = 1000 - len("landed ") - len(" onto branch feature/x as ") - len("; verified ") - 2*len(shaFiller)

// TestHeldContinueToBranchProofFitsBoundary: a task branch whose landed proof
// is EXACTLY maxEventRunes runes (1000) lands: the ledger keeps a line whose
// length equals the cut, and the proof sha stays whole for the readers.
func TestHeldContinueToBranchProofFitsBoundary(t *testing.T) {
	branch := strings.Repeat("b", proofBoundBranch)
	e, id, _ := longBranchHeldReady(t, branch, shaFiller)
	e.git.headByBranch = map[string]string{"main": "sha-0", branch: shaFiller}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-0", nil }
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task to branch feature/x", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	landed := heldLandedLines(t, e, id)
	if len(landed) != 1 {
		t.Fatalf("landed lines = %q, want one", landed)
	}
	if got := len([]rune(landed[0])); got != maxEventRunes {
		t.Fatalf("landed line runs = %d, want exactly %d", got, maxEventRunes)
	}
	if landed[0] != landedToBranchLine(branch, "feature/x", shaFiller, shaFiller) {
		t.Fatalf("landed line = %q, want the exact-boundary proof", landed[0])
	}
}

// TestHeldContinueToBranchProofTooLong: the very next branch length (one rune
// past the bound: 1001) is refused before the dispatch and the claim: the
// ledger cuts every non-report line at maxEventRunes, and
// internal/board/landed.go plus the hand-seat reader take the commit back from
// the first " as " of the line - a cut line proves nothing.
func TestHeldContinueToBranchProofTooLong(t *testing.T) {
	branch := strings.Repeat("b", proofBoundBranch+1)
	e, id, dir := longBranchHeldReady(t, branch, shaFiller)
	before := eventRecords(t, e, id)
	pid := clientPIDOf(t, e, id)
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || err.Error() != continueRefused+"branch name too long for the landing proof line" {
		t.Fatalf("ContinueWith = %v, want the proof-bound refusal", err)
	}
	if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("events changed: %q", got)
	}
	wantStatus(t, e.led, id, "ready")
	if got := clientPIDOf(t, e, id); got != pid {
		t.Fatalf("client pid = %d, want the unchanged %d", got, pid)
	}
	if len(e.git.createdBranches) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("created %v removed %v, want nothing written", e.git.createdBranches, e.git.removed)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
} // TestHeldContinueToBranchCrashWrongTip: a branch that does not hold the
// verified tip stops the task: its name is never moved or deleted, and no
// landing is recorded.
func TestHeldContinueToBranchCrashWrongTip(t *testing.T) {
	e, id, dir := crashedHeld(t, "")
	toBranchDispatch(t, e, id, "main", "feature/x")
	e.git.branchFn = func(name string) (bool, error) { return name == "feature/x", nil }
	// The task branch still holds the verified tip; the recorded branch sits
	// elsewhere.
	e.git.headByBranch = map[string]string{"feature/x": "sha-9"}
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	want := "branch feature/x is at sha-9, not the verified sha sha-1: nothing was moved; remove the branch and run anjir2 continue T-1 --to-branch feature/x again, or close it"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("ContinueWith = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.createdBranches) != 0 || len(heldLandedLines(t, e, id)) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("created %v landed %q removed %v, want nothing landed and nothing cleaned", e.git.createdBranches, heldLandedLines(t, e, id), e.git.removed)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
}

// TestContinueToBranchMixedDispatch: a task whose base landing dispatch and
// branch landing dispatch both stand cannot branch-land: the crashed base
// landing may already have committed without its proof. The plain continue
// recovers it.
func TestContinueToBranchMixedDispatch(t *testing.T) {
	e, id, _ := crashedHeld(t, "")
	if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	toBranchDispatch(t, e, id, "main", "feature/x")
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "name both a landing onto main and a landing to branch feature/x: run anjir2 continue T-1 without --to-branch to finish the landing on the base, or close it") {
		t.Fatalf("ContinueWith = %v, want the mixed-record stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.createdBranches) != 0 || len(e.git.landed) != 0 {
		t.Fatalf("created %v landed %v, want nothing written", e.git.createdBranches, e.git.landed)
	}
	t.Run("plain continue recovers the base landing", func(t *testing.T) {
		e, id, _ := crashedHeld(t, "")
		if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
			t.Fatalf("AddEvent: %v", err)
		}
		toBranchDispatch(t, e, id, "main", "feature/x")
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.git.createdBranches) != 0 {
			t.Fatalf("createdBranches = %v, want no branch landing", e.git.createdBranches)
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one base landing", e.git.landed)
		}
	})
}

// TestHeldContinueToBranchNoCommitStops: a branch with no commit past the base
// has nothing to carry onto a new branch: the continue stops outside and
// creates no branch.
func TestHeldContinueToBranchNoCommitStops(t *testing.T) {
	e, id := runHoldSquash(t, false)
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "holds no commit past main: nothing to land onto a new branch; run anjir2 close T-1, or re-run the ticket with anjir2 run \"...\" --supersedes T-1") {
		t.Fatalf("ContinueWith = %v, want the nothing-to-land stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.createdBranches) != 0 || len(e.git.landed) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("created %v landed %v removed %v, want no branch and no cleanup", e.git.createdBranches, e.git.landed, e.git.removed)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
		t.Fatalf("causes = %q, want the last outside", got)
	}
}

// TestHeldContinueToBranchCreateFails: a git refusal of the branch creation
// stops the task outside; the dispatch stands for a rerun.
func TestHeldContinueToBranchCreateFails(t *testing.T) {
	e, id := runHoldSquash(t, false)
	e.git.headByBranch = map[string]string{"main": "sha-0"}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-0", nil }
	e.git.createBranchErr = errors.New("branch boom")
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{ToBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "create branch feature/x: branch boom") {
		t.Fatalf("ContinueWith = %v, want the create stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(heldLandedLines(t, e, id)) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("landed %q removed %v, want nothing landed and nothing cleaned", heldLandedLines(t, e, id), e.git.removed)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 || !strings.Contains(got[0], " to branch feature/x") {
		t.Fatalf("landing dispatches = %q, want the named branch", got)
	}
}
