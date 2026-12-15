package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// mergeLandProof makes a merge task's proof reachable: the worktree HEAD is the
// verified sha, the tip holds the merge and the base has not moved. The tree the
// fake reads and the sha it commits stay the test's choice.
func mergeLandProof(e *env, verified string) *fakeMergeState {
	e.git.checkoutFn = func() (string, string, error) { return verified, "t/1-merge", nil }
	m := e.git.mergeSeams()
	m.hasMerge = true
	return m
}

// landHeads answers the three Head reads of a land with no checkpoint: the
// branch tip, the base head before the merge commit, and the base head after it.
func landHeads(e *env, tip, base, after string) {
	e.git.headFn = func(n int) string {
		switch n {
		case 1:
			return tip
		case 2:
			return base
		default:
			return after
		}
	}
}

// mergeLands makes a merge run land its commit: the worktree HEAD is the verified
// sha, the tip holds the merge, the base has not moved, and the commit moves the
// fake's base head onto the new commit as git does.
func mergeLands(e *env) {
	e.git.checkoutFn = func() (string, string, error) { return mergeBase1, "t/1-merge", nil }
	e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
	m := e.git.mergeSeams()
	m.hasMerge = true
	m.commitSHA = "sha-merge-commit"
	m.commitFn = func(fakeMergeCommit) (string, error) {
		e.git.headAnswer = "sha-merge-commit"
		return "sha-merge-commit", nil
	}
}

// TestMergeLandUnchangedBase: an unmoved base lands one merge commit built from
// the verified tip's tree, with the base head as first parent and the merged sha
// as second, after the proof reads and the resolution diffstat, under the land
// lock; a base that is not at that commit after the move stops outside.
func TestMergeLandUnchangedBase(t *testing.T) {
	t.Run("the verified tip holds the merge and lands it", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, mergeBase1, "sha-landed")
		e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
		m.commitSHA = "sha-landed"

		var lockAtCommit bool
		m.onCommit = func() {
			value, ok, err := e.led.Setting("land.main")
			lockAtCommit = ok && err == nil && strings.HasSuffix(value, ":"+st.id)
		}
		removedAtFirstProof := -1
		e.git.onCall = func(name string) {
			if name == "head" && removedAtFirstProof < 0 {
				removedAtFirstProof = len(e.git.landRemoved)
			}
		}

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}

		landDir := st.dir + ".land"
		if len(e.git.landRemoved) != 1 || e.git.landRemoved[0] != landDir {
			t.Fatalf("removed land worktrees = %v, want %s once", e.git.landRemoved, landDir)
		}
		if got, want := e.git.landRemoveBranches[0], landBranch(st.id); got != want {
			t.Fatalf("removed land branch = %s, want %s", got, want)
		}
		if removedAtFirstProof != 1 {
			t.Fatalf("land worktrees removed at the first proof read = %d, want the crash residue gone before it", removedAtFirstProof)
		}
		if e.git.checkoutCalls != 1 {
			t.Fatalf("worktree head reads = %d, want one pinned read", e.git.checkoutCalls)
		}
		if !slices.Equal(m.hasMergeArgs, [][3]string{{st.dir, mergeBase1, mergeSHA1}}) {
			t.Fatalf("merge proof reads = %v, want the stored pair at the task worktree", m.hasMergeArgs)
		}
		if !slices.Equal(m.ancestorArgs, [][3]string{{e.repo, mergeSHA1, "main"}}) {
			t.Fatalf("ancestry reads = %v, want the merged sha against the base branch", m.ancestorArgs)
		}
		if !slices.Equal(e.git.resolutionLinesArgs, [][2]string{{mergeBase1, mergeSHA1}}) {
			t.Fatalf("resolution diffstat reads = %v, want the stored pair", e.git.resolutionLinesArgs)
		}
		if !slices.Equal(e.git.treeCalls, []string{mergeBase1, "sha-landed"}) {
			t.Fatalf("TreeOf calls = %v, want the verified tree then the landed tree", e.git.treeCalls)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "Fix x (T-1)", tree: "tree-verified", first: mergeBase1, merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("merge commits = %v, want exactly %v", m.commits, wantCommit)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want none for a merge", e.git.landed)
		}
		if len(e.git.landAdds) != 0 || len(e.git.squashes) != 0 {
			t.Fatalf("land worktrees %v, squashes %v; want no merge test on an unmoved base", e.git.landAdds, e.git.squashes)
		}
		if e.git.diffstats != 0 || len(e.git.pkgKinds) != 0 {
			t.Fatalf("diffstats %d, package-line reads %d; want the resolution diffstat only", e.git.diffstats, len(e.git.pkgKinds))
		}
		if !lockAtCommit {
			t.Fatal("the land lock was not held when the merge commit was made")
		}
		if _, ok, err := e.led.Setting("land.main"); err != nil || ok {
			t.Fatalf("land lock after the land = %v, %v; want it released", ok, err)
		}
		lines := eventLines(t, e.led, st.id, "merge")
		want := fmt.Sprintf("landed %s into %s as %s; verified %s", st.branch, "main", "sha-landed", mergeBase1)
		if !containsLine(lines, want) {
			t.Fatalf("merge events = %v, want %q", lines, want)
		}
	})

	t.Run("a base head past the merge commit stops outside", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, mergeBase1, "sha-other")
		e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
		m.commitSHA = "sha-landed"

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		want := "the base moved to sha-other after the merge commit sha-landed; worktree kept"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(m.commits) != 1 {
			t.Fatalf("merge commits = %v, want the one the base then moved past", m.commits)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want none", e.git.landed)
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
	})
}

// TestMergeLandMovedBase: a base that moved since the verify is tested in the
// land worktree, and its tested tree lands with the new base as first parent;
// a red test and a squash conflict both stop before the merge commit.
func TestMergeLandMovedBase(t *testing.T) {
	t.Run("the tested tree lands with the new base first", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, "sha-new-base", "sha-landed")
		m.commitSHA = "sha-landed"
		var ran []string
		e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
			ran = append(ran, dir)
			return "ok", nil
		}
		var addedAtAncestry, squashedAtAncestry = -1, -1
		e.git.onCall = func(name string) {
			if name != "isAncestor" {
				return
			}
			addedAtAncestry, squashedAtAncestry = len(e.git.landAdds), len(e.git.squashes)
		}

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}

		landDir := st.dir + ".land"
		if addedAtAncestry != 0 || squashedAtAncestry != 0 {
			t.Fatalf("land worktrees %d, squashes %d at the ancestry read; want the ancestry check first", addedAtAncestry, squashedAtAncestry)
		}
		if len(e.git.landAdds) != 1 || e.git.landAdds[0] != landDir {
			t.Fatalf("land worktrees = %v, want %s", e.git.landAdds, landDir)
		}
		if !slices.Equal(e.git.landAddRevs, []string{"sha-new-base"}) {
			t.Fatalf("land worktree revs = %v, want the new base", e.git.landAddRevs)
		}
		if !slices.Equal(e.git.squashRevs, []string{mergeBase1}) {
			t.Fatalf("squash revs = %v, want the verified sha", e.git.squashRevs)
		}
		if len(ran) != 1 || ran[0] != landDir {
			t.Fatalf("test runs = %v, want one in %s", ran, landDir)
		}
		if !slices.Equal(e.git.treeCalls, []string{"sha-landed"}) {
			t.Fatalf("TreeOf calls = %v, want the landed tree only", e.git.treeCalls)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "Fix x (T-1)", tree: "tree-merge", first: "sha-new-base", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("merge commits = %v, want exactly %v", m.commits, wantCommit)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want none for a merge", e.git.landed)
		}
		lines := eventLines(t, e.led, st.id, "merge")
		want := fmt.Sprintf("landed %s into %s as %s; verified %s", st.branch, "main", "sha-landed", mergeBase1)
		if !containsLine(lines, want) {
			t.Fatalf("merge events = %v, want %q", lines, want)
		}
	})

	t.Run("a red merge test stops before the commit", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, "sha-new-base", "sha-landed")
		m.commitSHA = "sha-landed"
		e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
			if strings.HasSuffix(dir, ".land") {
				return "FAIL: boom", errors.New("exit status 1")
			}
			return "ok", nil
		}

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		want := "tests fail on the merge with main at sha-new"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(m.commits) != 0 {
			t.Fatalf("merge commits = %v, want none after a red test", m.commits)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want none", e.git.landed)
		}
		found := false
		for _, line := range eventLines(t, e.led, st.id, "test") {
			if strings.HasPrefix(line, "land: tests fail on the merge with main sha-new") {
				found = true
			}
		}
		if !found {
			t.Fatalf("test events = %v, want the existing red merge line", eventLines(t, e.led, st.id, "test"))
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
	})

	t.Run("a squash conflict keeps its own cause", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, "sha-new-base", "sha-landed")
		m.commitSHA = "sha-landed"
		e.git.squashErr = fmt.Errorf("%w: squash merge conflict or failure (CONFLICT)", gitx.ErrMergeConflict)

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		if err == nil || !errors.Is(err, gitx.ErrMergeConflict) {
			t.Fatalf("land error = %v, want the squash-conflict cause", err)
		}
		wantCause(t, e.led, st.id, causeUnset)
		wantStatus(t, e.led, st.id, "stopped")
		if len(m.commits) != 0 {
			t.Fatalf("merge commits = %v, want none after a squash conflict", m.commits)
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
	})
}

// TestMergeLandProofRefusals: a worktree HEAD that is not the verified sha, a
// tip that holds no merge and a failed merge read each stop outside, before the
// merge commit, with the worktree kept; an off tip reads no merge at all.
func TestMergeLandProofRefusals(t *testing.T) {
	cases := []struct {
		name  string
		given func(*env, *fakeMergeState)
		want  string
	}{
		{name: "a worktree head off the verified sha", given: func(e *env, _ *fakeMergeState) {
			e.git.checkoutFn = func() (string, string, error) { return "sha-other", "t/1-merge", nil }
		}, want: "the worktree head sha-other differs from the verified sha " + mergeBase1},
		{name: "no merge in the tip", given: func(_ *env, m *fakeMergeState) { m.hasMerge = false },
			want: "the verified tip holds no merge of " + mergeSHA1 + "; worktree kept"},
		{name: "the merge proof fails", given: func(_ *env, m *fakeMergeState) {
			m.hasMergeErr = errors.New("git rev-list --merges: timed out after 2m0s")
		}, want: "read the merge of " + mergeSHA1},
	}
	for _, tc := range cases {
		t.Run(tc.name+" stops outside", func(t *testing.T) {
			e := mergeEnv(t)
			st := mergeTaskState(t, e, storedMergeRequest())
			m := mergeLandProof(&e, mergeBase1)
			landHeads(&e, mergeBase1, mergeBase1, "sha-landed")
			tc.given(&e, m)

			err := st.land(context.Background(), e.deps, st.noter(e.deps))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("land error = %v, want one containing %q", err, tc.want)
			}
			wantCause(t, e.led, st.id, causeOutside)
			wantStatus(t, e.led, st.id, "stopped")
			if len(m.commits) != 0 || len(e.git.landed) != 0 {
				t.Fatalf("merge commits %v, ordinary landings %v; want no land", m.commits, e.git.landed)
			}
			if _, statErr := os.Stat(st.dir); statErr != nil {
				t.Fatalf("worktree: %v, want it kept", statErr)
			}
		})
	}

	t.Run("a worktree head off the verified sha reads no merge", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.checkoutFn = func() (string, string, error) { return "sha-other", "t/1-merge", nil }
		landHeads(&e, mergeBase1, mergeBase1, "sha-landed")

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err == nil {
			t.Fatal("land accepted a worktree head that is not the verified sha")
		}
		if len(m.hasMergeArgs) != 0 || len(m.ancestorArgs) != 0 || len(e.git.resolutionLinesArgs) != 0 {
			t.Fatalf("proof reads after the divergence: merges %v, ancestry %v, resolution %v; want none",
				m.hasMergeArgs, m.ancestorArgs, e.git.resolutionLinesArgs)
		}
	})
}

// TestMergeLandAncestryRefusals: a merged sha already on the base, and a failed
// ancestry read, both stop outside before a merge test or a merge commit, on an
// unchanged and on a moved base, after the crash-residue cleanup, under the
// land lock.
func TestMergeLandAncestryRefusals(t *testing.T) {
	bases := []struct{ name, head string }{
		{name: "unchanged base", head: mergeBase1},
		{name: "moved base", head: "sha-new-base"},
	}
	proofs := []struct {
		name  string
		given func(*fakeMergeState)
		want  string
	}{
		{name: "already merged", given: func(m *fakeMergeState) { m.ancestor = true },
			want: mergeSHA1 + " is already merged into main"},
		{name: "ancestry read fails", given: func(m *fakeMergeState) {
			m.ancestorErr = errors.New("git merge-base --is-ancestor: bad object")
		}, want: "read whether " + mergeSHA1 + " is already merged into main"},
	}
	for _, base := range bases {
		for _, proof := range proofs {
			t.Run(base.name+" and "+proof.name+" stops outside", func(t *testing.T) {
				e := mergeEnv(t)
				st := mergeTaskState(t, e, storedMergeRequest())
				landDir := st.dir + ".land"
				if err := os.MkdirAll(landDir, 0o755); err != nil {
					t.Fatal(err)
				}
				m := mergeLandProof(&e, mergeBase1)
				landHeads(&e, mergeBase1, base.head, "sha-landed")
				proof.given(m)
				removedAtAncestry := -1
				lockAtAncestry := false
				e.git.onCall = func(name string) {
					if name != "isAncestor" {
						return
					}
					removedAtAncestry = len(e.git.landRemoved)
					value, ok, err := e.led.Setting("land.main")
					lockAtAncestry = ok && err == nil && strings.HasSuffix(value, ":"+st.id)
				}

				err := st.land(context.Background(), e.deps, st.noter(e.deps))
				if err == nil || !strings.Contains(err.Error(), proof.want) {
					t.Fatalf("land error = %v, want one containing %q", err, proof.want)
				}
				if removedAtAncestry != 1 {
					t.Fatalf("land worktrees removed at the ancestry read = %d, want the residue gone before it", removedAtAncestry)
				}
				if !lockAtAncestry {
					t.Fatal("the ancestry read ran without the land lock")
				}
				wantCause(t, e.led, st.id, causeOutside)
				wantStatus(t, e.led, st.id, "stopped")
				if len(m.commits) != 0 || len(e.git.landAdds) != 0 || len(e.git.squashes) != 0 {
					t.Fatalf("merge commits %v, land worktrees %v, squashes %v; want nothing after the refusal", m.commits, e.git.landAdds, e.git.squashes)
				}
				if len(e.git.landed) != 0 {
					t.Fatalf("ordinary landings = %v, want none", e.git.landed)
				}
				if _, statErr := os.Stat(st.dir); statErr != nil {
					t.Fatalf("worktree: %v, want it kept", statErr)
				}
			})
		}
	}
}

// TestMergeLandCommitErrors: a failed merge commit and the already-merged answer
// of a retry after the fast-forward both stop outside with the worktree kept and
// no success event; the retry names the sha and the merged state.
func TestMergeLandCommitErrors(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		wants []string
	}{
		{name: "the merge commit fails", err: errors.New("git merge --ff-only: refused"),
			wants: []string{"land failed: git merge --ff-only: refused"}},
		{name: "a retry after the fast-forward", err: fmt.Errorf("land: %s is already merged into main: %w", mergeSHA1, gitx.ErrAlreadyMerged),
			wants: []string{"land refused: ", mergeSHA1, "is already merged into main", "; worktree kept"}},
	}
	for _, tc := range cases {
		t.Run(tc.name+" stops outside", func(t *testing.T) {
			e := mergeEnv(t)
			st := mergeTaskState(t, e, storedMergeRequest())
			m := mergeLandProof(&e, mergeBase1)
			landHeads(&e, mergeBase1, mergeBase1, "sha-landed")
			e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
			m.commitSHA = "sha-landed"
			m.commitErr = tc.err

			err := st.land(context.Background(), e.deps, st.noter(e.deps))
			if err == nil {
				t.Fatalf("land accepted a failed merge commit: %v", tc.err)
			}
			for _, want := range tc.wants {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("land error = %v, want one containing %q", err, want)
				}
			}
			wantCause(t, e.led, st.id, causeOutside)
			wantStatus(t, e.led, st.id, "stopped")
			if len(m.commits) != 1 {
				t.Fatalf("merge commits = %v, want the one that failed", m.commits)
			}
			if len(e.git.landed) != 0 {
				t.Fatalf("ordinary landings = %v, want none", e.git.landed)
			}
			if lines := eventLines(t, e.led, st.id, "merge"); len(lines) != 0 {
				t.Fatalf("merge events = %v, want no success event", lines)
			}
			if _, statErr := os.Stat(st.dir); statErr != nil {
				t.Fatalf("worktree: %v, want it kept", statErr)
			}
		})
	}
}

// TestMergeLandResolutionDiffstat: the land stores the sorted resolution lines
// with their counts and a total, a quoted path staying one line; a failed read
// stores nothing and lands, a failed ledger write stops outside. No whole-branch
// stat and no package lines are read for a merge.
func TestMergeLandResolutionDiffstat(t *testing.T) {
	land := func(t *testing.T, e env, st *taskState, m *fakeMergeState) error {
		t.Helper()
		m.commitSHA = "sha-landed"
		landHeads(&e, mergeBase1, mergeBase1, "sha-landed")
		e.git.treeFn = func(string) (string, error) { return "tree-verified", nil }
		return st.land(context.Background(), e.deps, st.noter(e.deps))
	}

	t.Run("sorted path lines and the total are stored", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
			return map[string]int{"b.go": 5, "a.go": 2, "odd\nname.go": 1}, nil
		}
		if err := land(t, e, st, m); err != nil {
			t.Fatalf("land: %v", err)
		}
		want := " a.go | 2\n b.go | 5\n \"odd\\nname.go\" | 1\n 3 paths, 8 lines\n"
		task, err := e.led.Task(st.id)
		if err != nil || task.Diffstat != want {
			t.Fatalf("stored diffstat = %q, %v; want %q", task.Diffstat, err, want)
		}
		if len(m.commits) != 1 {
			t.Fatalf("merge commits = %v, want the land", m.commits)
		}
		if e.git.diffstats != 0 || len(e.git.pkgKinds) != 0 {
			t.Fatalf("diffstats %d, package-line reads %d; want no whole-branch stat for a merge", e.git.diffstats, len(e.git.pkgKinds))
		}
	})

	t.Run("a failed read stores nothing and lands", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
			return nil, errors.New("git diff --numstat: timed out after 2m0s")
		}
		if err := land(t, e, st, m); err != nil {
			t.Fatalf("land: %v, want the land to go on without a diffstat", err)
		}
		task, err := e.led.Task(st.id)
		if err != nil || task.Diffstat != "" {
			t.Fatalf("stored diffstat = %q, %v; want none after a failed read", task.Diffstat, err)
		}
		if len(m.commits) != 1 {
			t.Fatalf("merge commits = %v, want the land", m.commits)
		}
	})

	t.Run("a failed ledger write stops outside", func(t *testing.T) {
		e := mergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
			return map[string]int{"a.go": 2}, nil
		}
		// The ledger is concrete, so a closed database is the only seam for a
		// failed write; the resolution read has already answered.
		e.git.onCall = func(name string) {
			if name == "resolutionLines" {
				_ = e.led.Close()
			}
		}

		err := land(t, e, st, m)
		if err == nil || !strings.Contains(err.Error(), "record diffstat") {
			t.Fatalf("land error = %v, want the diffstat write stop", err)
		}
		if !isOutside(err) {
			t.Fatalf("land error = %v, want an outside stop", err)
		}
		if len(m.commits) != 0 {
			t.Fatalf("merge commits = %v, want none after a failed write", m.commits)
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
	})
}
