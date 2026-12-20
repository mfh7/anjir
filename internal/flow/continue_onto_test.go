package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

const ontoMissingRefusal = "branch feature/x does not exist: --onto-branch lands onto an existing local branch; run anjir2 continue T-1 --to-branch feature/x to create it from the base, or pick another name; the base, the task and its worktree are untouched"

// ontoLandFixture is a held ready task whose --onto-branch target exists on a
// diverged tip, with the task's own commits past its base fork.
func ontoLandFixture(t *testing.T) (env, string) {
	t.Helper()
	e, id := runHoldSquash(t, false)
	e.git.branchFn = func(name string) (bool, error) { return name == "feature/x", nil }
	e.git.headByBranch = map[string]string{"main": "sha-0", "feature/x": "sha-9"}
	e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-0", nil }
	return e, id
}

// ontoDispatch writes the landing dispatch of a continue --onto-branch.
func ontoDispatch(t *testing.T, e env, id, base, branch string) {
	t.Helper()
	if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+base+heldOntoBranchCut+branch); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
}

// TestHeldContinueOntoBranchLands: the join runs through LandOntoBranch, so
// the proof's "as <tip>" names the joined tip rather than the verified sha.
func TestHeldContinueOntoBranchLands(t *testing.T) {
	e, id := ontoLandFixture(t)
	branch := heldBranch(t, e, id)
	e.git.ontoSHA = "sha-merge"
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{OntoBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task onto branch feature/x", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.createdBranches) != 0 || len(e.git.ontoCalls) != 1 || e.git.ontoCalls[0] != [2]string{"feature/x", "sha-1"} {
		t.Fatalf("created %v onto %v, want one join of feature/x at sha-1", e.git.createdBranches, e.git.ontoCalls)
	}
	landed := heldLandedLines(t, e, id)
	wantLine := fmt.Sprintf("landed %s onto branch feature/x as sha-merge; verified sha-1", branch)
	if len(landed) != 1 || landed[0] != wantLine {
		t.Fatalf("landed merge lines = %q, want [%q]", landed, wantLine)
	}
	if got := heldLandingDispatches(t, e, id); len(got) != 1 || got[0] != "land: held task onto main onto branch feature/x" {
		t.Fatalf("landing dispatches = %q, want the onto cut", got)
	}
	if len(e.git.removedBranches) != 1 || e.git.removedBranches[0] != branch {
		t.Fatalf("removedBranches = %v, want the task branch only", e.git.removedBranches)
	}
}

// TestHeldContinueOntoBranchStaged: a recorded onto dispatch resumes the join
// on recovery, reuses the dispatch and records one proof. A swapped --to-branch
// retry names the onto line and writes nothing; a target that vanished since
// the dispatch stops the task rather than creating it.
func TestHeldContinueOntoBranchStaged(t *testing.T) {
	t.Run("resumes with the onto result", func(t *testing.T) {
		e, id, _ := crashedHeld(t, "")
		branch := heldBranch(t, e, id)
		ontoDispatch(t, e, id, "main", "feature/x")
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-2", Harness: "fake"})
		e.git.headByBranch = map[string]string{branch: "sha-2", "feature/x": "sha-merge"}
		e.git.branchFn = func(name string) (bool, error) { return name == "feature/x", nil }
		e.git.ontoSHA = "sha-merge"
		line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{OntoBranch: "feature/x"})
		if err != nil {
			t.Fatalf("ContinueWith: %v", err)
		}
		if want := "continue T-1: landed held task onto branch feature/x"; line != want {
			t.Fatalf("line = %q, want the onto result", want)
		}
		wantStatus(t, e.led, id, "done")
		wantLine := fmt.Sprintf("landed %s onto branch feature/x as sha-merge; verified sha-2", branch)
		if got := heldLandedLines(t, e, id); len(got) != 1 || got[0] != wantLine {
			t.Fatalf("landed lines = %q, want [%q]", got, wantLine)
		}
		if got := heldLandingDispatches(t, e, id); len(got) != 1 {
			t.Fatalf("landing dispatches = %q, want the recorded one reused", got)
		}
	})
	t.Run("swapped flag is refused", func(t *testing.T) {
		e, id, _ := crashedHeld(t, "")
		ontoDispatch(t, e, id, "main", "feature/x")
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{ToBranch: "feature/x"})
		want := "the landing dispatch of T-1 named the existing branch feature/x; run anjir2 continue T-1 --onto-branch feature/x to finish it, or close it"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q", got)
		}
		wantStatus(t, e.led, id, "working")
		if got := clientPIDOf(t, e, id); got != pid {
			t.Fatalf("client pid = %d, want the unchanged %d", got, pid)
		}
		if len(e.git.createdBranches) != 0 || len(e.git.ontoCalls) != 0 {
			t.Fatalf("created %v onto %v, want nothing written", e.git.createdBranches, e.git.ontoCalls)
		}
	})
	t.Run("onto flag on a to-branch record is refused", func(t *testing.T) {
		e, id, _ := crashedHeld(t, "")
		toBranchDispatch(t, e, id, "main", "feature/x")
		before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{OntoBranch: "feature/x"})
		want := "the landing dispatch of T-1 named the new branch feature/x; run anjir2 continue T-1 --to-branch feature/x to finish it, or close it"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ContinueWith = %v, want %q", err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q", got)
		}
		wantStatus(t, e.led, id, "working")
		if got := clientPIDOf(t, e, id); got != pid {
			t.Fatalf("client pid = %d, want the unchanged %d", got, pid)
		}
		if len(e.git.createdBranches) != 0 || len(e.git.ontoCalls) != 0 {
			t.Fatalf("created %v onto %v, want nothing written", e.git.createdBranches, e.git.ontoCalls)
		}
	})
	t.Run("target disappeared", func(t *testing.T) {
		e, id, _ := crashedHeld(t, "")
		ontoDispatch(t, e, id, "main", "feature/x")
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-2", Harness: "fake"})
		e.git.headByBranch = map[string]string{heldBranch(t, e, id): "sha-2"}
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{OntoBranch: "feature/x"})
		want := "branch feature/x does not exist: --onto-branch lands onto an existing local branch; recreate it and run anjir2 continue T-1 --onto-branch feature/x again, or close it"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ContinueWith = %v, want the disappeared-target stop", err)
		}
		wantStatus(t, e.led, id, "stopped")
		if len(e.git.createdBranches) != 0 {
			t.Fatalf("createdBranches = %v, want no create", e.git.createdBranches)
		}
	})
}

// TestHeldContinueOntoBranchRefusals: bad onto lines refuse before any claim or
// write, in the same text and order for dry and real runs: name guards first,
// target second.
func TestHeldContinueOntoBranchRefusals(t *testing.T) {
	rows := []struct {
		name          string
		exists, merge bool
		fork, badName bool
		give          ContinueOptions
		want          string
	}{
		{name: "both flags", give: ContinueOptions{ToBranch: "feature/x", OntoBranch: "feature/y"}, want: "use --to-branch or --onto-branch, not both"},
		{name: "target missing", give: ContinueOptions{OntoBranch: "feature/x"}, want: ontoMissingRefusal},
		{name: "base target", exists: true, give: ContinueOptions{OntoBranch: "main"},
			want: "branch main is the base branch: --onto-branch never lands onto the base; run anjir2 continue T-1 to land the squash commit on it, or pick another name; the base, the task and its worktree are untouched"},
		{name: "merge task", exists: true, merge: true, give: ContinueOptions{OntoBranch: "feature/x"},
			want: "--onto-branch does not land a merge task; plain anjir2 continue T-1 lands it on main"},
		{name: "no own commit", exists: true, fork: true, give: ContinueOptions{OntoBranch: "feature/x"}, want: "ONTOBRANCH"},
		{name: "bad name wins target", exists: true, badName: true, give: ContinueOptions{OntoBranch: "feature/x"},
			want: `--onto-branch: git branch: "bad name" is not a valid branch name`},
		{name: "to-branch exists", exists: true, give: ContinueOptions{ToBranch: "feature/x"},
			want: "branch feature/x already exists: pick another name or remove it; the base, the task and its worktree are untouched"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			e, id := runHoldSquash(t, false)
			e.git.branchFn = func(string) (bool, error) { return row.exists, nil }
			if row.fork {
				e.git.mergeBaseFn = func(string, string) (string, error) { return "sha-1", nil }
			}
			if row.badName {
				e.git.validNameFn = func(string) error { return errors.New(`git branch: "bad name" is not a valid branch name`) }
			}
			if row.merge {
				rewriteHeldRequest(t, e, id, true, "deadbeef")
			}
			want := continueRefused + row.want
			if row.name == "no own commit" {
				want = continueRefused + fmt.Sprintf("--onto-branch lands the task's own commits onto its existing target, and %s holds no commit past main: nothing to land; run anjir2 close T-1, or re-run the ticket with anjir2 run \"...\" --supersedes T-1", heldBranch(t, e, id))
			}
			e.git.checkoutFn = func() (string, string, error) { return "aaaaaa1", "main", nil }
			before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
			_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, row.give)
			if err == nil || err.Error() != want {
				t.Fatalf("ContinueWith = %v, want %q", err, want)
			}
			wantNoHeldWrites(t, e, id, before, pid)
		})
	}
}

// TestHeldContinueOntoBranchDryRun: the onto plan line uses the onto cut, and
// a clean dry run answers the same refusals as the real landing, name guard
// before target.
func TestHeldContinueOntoBranchDryRun(t *testing.T) {
	e, id := ontoLandFixture(t)
	e.git.checkoutFn = func() (string, string, error) { return "aaaaaa1", "main", nil }
	before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true,
		ContinueOptions{OntoBranch: "feature/x"})
	if err != nil {
		t.Fatalf("ContinueWith(dry): %v", err)
	}
	if want := "continue T-1: land onto main at aaaaaa1 onto branch feature/x"; line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantNoHeldWrites(t, e, id, before, pid)
	for _, row := range []struct {
		exists, badName bool
		give            ContinueOptions
		want            string
	}{
		{false, false, ContinueOptions{OntoBranch: "feature/x"}, ontoMissingRefusal},
		{true, false, ContinueOptions{ToBranch: "feature/x"}, "branch feature/x already exists: pick another name or remove it; the base, the task and its worktree are untouched"},
		{true, true, ContinueOptions{OntoBranch: "feature/x"}, `--onto-branch: git branch: "bad name" is not a valid branch name`},
	} {
		e, id := ontoLandFixture(t)
		e.git.checkoutFn = func() (string, string, error) { return "aaaaaa1", "main", nil }
		e.git.branchFn = func(string) (bool, error) { return row.exists, nil }
		if row.badName {
			e.git.validNameFn = func(string) error { return errors.New(`git branch: "bad name" is not a valid branch name`) }
		}
		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true, row.give); err == nil || err.Error() != continueRefused+row.want {
			t.Fatalf("ContinueWith(dry) = %v, want %q", err, continueRefused+row.want)
		}
	}
}

// TestHeldContinueOntoBranchLandFails: a refused join stops the task with an
// outside cause after its dispatch, with no proof and no cleanup.
func TestHeldContinueOntoBranchLandFails(t *testing.T) {
	e, id := ontoLandFixture(t)
	e.git.ontoErr = errors.New("the merge conflicts in a.txt: nothing was moved")
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{OntoBranch: "feature/x"})
	if err == nil || !strings.Contains(err.Error(), "land onto branch feature/x: the merge conflicts in a.txt") {
		t.Fatalf("ContinueWith = %v, want the conflict stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) == 0 || got[len(got)-1] != causeOutside {
		t.Fatalf("causes = %q, want the last outside", got)
	}
	if len(heldLandedLines(t, e, id)) != 0 || len(e.git.removed) != 0 {
		t.Fatalf("landed %q removed %v, want nothing landed and nothing cleaned", heldLandedLines(t, e, id), e.git.removed)
	}
}
