package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// verifiedSHA1 is a verified commit of a merge task under the squash style.
const verifiedSHA1 = "3333333333333333333333333333333333333333"

// landRecordGit is a fakeGit that also keeps the verified sha of every
// LandVerified call, which the plain fake drops.
type landRecordGit struct {
	*fakeGit
	verified []string
}

// LandVerified records the verified sha and lands through the fake as before.
func (g *landRecordGit) LandVerified(_, branch, base, message, verified string) error {
	g.verified = append(g.verified, verified)
	return g.fakeGit.LandVerified("", branch, base, message, verified)
}

// squashStyle makes a merge task land in the project's squash style and returns
// the fake that keeps the verified argument of LandVerified.
func squashStyle(t *testing.T, e *env) (*taskState, *landRecordGit) {
	t.Helper()
	st := mergeTaskState(t, *e, storedMergeRequest())
	st.p.Land.MergeStyle = config.MergeStyleSquash
	g := &landRecordGit{fakeGit: e.git}
	e.deps.Git = g
	return st, g
}

// landLockHeld reports whether the land lock of main is held by the task.
func landLockHeld(t *testing.T, e env, id string) bool {
	t.Helper()
	value, ok, err := e.led.Setting("land.main")
	if err != nil {
		t.Fatalf("read the land lock: %v", err)
	}
	return ok && strings.HasSuffix(value, ":"+id)
}

// callIndex is the position of the named git call, or -1.
func callIndex(g *fakeGit, name string) int { return slices.Index(g.order, name) }

// TestMergeLandSquashStyle: in the squash style a merge lands its usual squash
// commit and then one record commit whose parents are that squash commit and
// the merged sha; a moved base is re-read before the squash, and a base that
// already holds the tested tree takes the record commit alone.
func TestMergeLandSquashStyle(t *testing.T) {
	t.Run("an unchanged base lands a squash commit and its record", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		m := mergeLandProof(&e, verifiedSHA1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return verifiedSHA1
			case 2:
				return mergeBase1
			case 3:
				return "sha-squash"
			default:
				return "sha-record"
			}
		}
		e.git.treeFn = func(rev string) (string, error) {
			if rev == mergeBase1 {
				return "tree-base", nil
			}
			return "tree-verified", nil
		}
		m.commitSHA = "sha-record"
		var lockAtSquash, lockAtRecord bool
		e.git.onLand = func() { lockAtSquash = landLockHeld(t, e, st.id) }
		m.onCommit = func() { lockAtRecord = landLockHeld(t, e, st.id) }

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}

		if !slices.Equal(g.verified, []string{verifiedSHA1}) {
			t.Fatalf("verified shas = %v, want one landing of %s", g.verified, verifiedSHA1)
		}
		if want := [][3]string{{"t/1-merge", "main", "Fix x (T-1)"}}; !slices.Equal(e.git.landed, want) {
			t.Fatalf("squash commits = %v, want %v", e.git.landed, want)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "record merge of 1111111 (T-1)",
			tree: "tree-verified", first: "sha-squash", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("record commits = %v, want exactly %v", m.commits, wantCommit)
		}
		landAt, commitAt := callIndex(e.git, "land"), callIndex(e.git, "landMergeCommit")
		if landAt < 0 || commitAt < 0 || landAt > commitAt {
			t.Fatalf("git calls = %v, want the squash commit before the record commit", e.git.order)
		}
		wantTrees := []string{verifiedSHA1, mergeBase1, "sha-squash", "sha-record"}
		if !slices.Equal(e.git.treeCalls, wantTrees) {
			t.Fatalf("TreeOf calls = %v, want the verified, base, squash and landed trees in %v", e.git.treeCalls, wantTrees)
		}
		if len(e.git.landAdds) != 0 || len(e.git.squashes) != 0 {
			t.Fatalf("land worktrees %v, squashes %v; want no merge test on an unchanged base", e.git.landAdds, e.git.squashes)
		}
		if !lockAtSquash || !lockAtRecord {
			t.Fatalf("land lock held at the squash %v and at the record %v; want both", lockAtSquash, lockAtRecord)
		}
		if _, ok, err := e.led.Setting("land.main"); err != nil || ok {
			t.Fatalf("land lock after the land = %v, %v; want it released", ok, err)
		}
		lines := eventLines(t, e.led, st.id, "merge")
		want := fmt.Sprintf("landed %s into %s as %s; verified %s", st.branch, "main", "sha-record", verifiedSHA1)
		if !containsLine(lines, want) {
			t.Fatalf("merge events = %v, want %q", lines, want)
		}
	})

	t.Run("a moved base is re-read before the squash commits", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		mergeLandProof(&e, verifiedSHA1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return verifiedSHA1
			case 2, 3:
				return "sha-new-base"
			case 4:
				return "sha-squash"
			default:
				return "sha-record"
			}
		}
		e.git.treeFn = func(rev string) (string, error) {
			if rev == "sha-new-base" {
				return "tree-new-base", nil
			}
			return "tree-merge", nil
		}
		m := e.git.mergeSeams()
		m.commitSHA = "sha-record"
		var testRunAt, reReadAt, landAt, heads int
		e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
			if !strings.HasSuffix(dir, ".land") {
				t.Errorf("test run in %s, want the land worktree", dir)
			}
			testRunAt = len(e.git.order)
			return "ok", nil
		}
		e.git.onCall = func(name string) {
			switch {
			case name == "head":
				heads++
				if heads == 3 {
					reReadAt = len(e.git.order)
				}
			case name == "land":
				landAt = len(e.git.order)
			}
		}

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}

		if !(testRunAt < reReadAt && reReadAt < landAt) {
			t.Fatalf("test run at %d, base re-read at %d, squash commit at %d; want the test first, then the re-read, then the commit",
				testRunAt, reReadAt, landAt)
		}
		if !slices.Equal(g.verified, []string{verifiedSHA1}) {
			t.Fatalf("verified shas = %v, want one landing of %s", g.verified, verifiedSHA1)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "record merge of 1111111 (T-1)",
			tree: "tree-merge", first: "sha-squash", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("record commits = %v, want exactly %v", m.commits, wantCommit)
		}
		if want := []string{"sha-new-base", "sha-squash", "sha-record"}; !slices.Equal(e.git.treeCalls, want) {
			t.Fatalf("TreeOf calls = %v, want the base, squash and landed trees in %v", e.git.treeCalls, want)
		}
		note := "land: main moved to sha-new; the tests passed on the merge"
		notes := 0
		for _, line := range eventLines(t, e.led, st.id, "test") {
			if line == note {
				notes++
			}
		}
		if notes != 1 {
			t.Fatalf("test notes = %v, want %q once", eventLines(t, e.led, st.id, "test"), note)
		}
		lines := eventLines(t, e.led, st.id, "merge")
		want := fmt.Sprintf("landed %s into %s as %s; verified %s", st.branch, "main", "sha-record", verifiedSHA1)
		if !containsLine(lines, want) {
			t.Fatalf("merge events = %v, want %q", lines, want)
		}
	})

	t.Run("a base that already holds the tested tree takes the record commit alone", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		mergeLandProof(&e, verifiedSHA1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return verifiedSHA1
			case 2:
				return "sha-new-base"
			default:
				return "sha-record"
			}
		}
		e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
		m := e.git.mergeSeams()
		m.commitSHA = "sha-record"

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}

		if len(g.verified) != 0 || callIndex(e.git, "land") >= 0 {
			t.Fatalf("squash commits = %v (order %v), want none when the base already holds the tested tree", g.verified, e.git.order)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "record merge of 1111111 (T-1)",
			tree: "tree-merge", first: "sha-new-base", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("record commits = %v, want exactly %v", m.commits, wantCommit)
		}
		if want := []string{"sha-new-base", "sha-record"}; !slices.Equal(e.git.treeCalls, want) {
			t.Fatalf("TreeOf calls = %v, want the base and landed trees in %v", e.git.treeCalls, want)
		}
		lines := eventLines(t, e.led, st.id, "merge")
		want := fmt.Sprintf("landed %s into %s as %s; verified %s", st.branch, "main", "sha-record", verifiedSHA1)
		if !containsLine(lines, want) {
			t.Fatalf("merge events = %v, want %q", lines, want)
		}
	})
}

// TestMergeLandSquashRefusals: every refusal of the squash style stops before
// the commit it guards, keeps the worktree and writes no landed event.
func TestMergeLandSquashRefusals(t *testing.T) {
	// refuse runs st.land and fails the test unless it stops.
	refuse := func(t *testing.T, st *taskState, e env) error {
		t.Helper()
		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		if err == nil {
			t.Fatal("land accepted a land that must stop")
		}
		if lines := eventLines(t, e.led, st.id, "merge"); len(lines) != 0 {
			t.Fatalf("merge events = %v, want no landed event", lines)
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
		return err
	}

	t.Run("a worktree head off the verified sha makes no commit", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		m := mergeLandProof(&e, mergeBase1)
		e.git.checkoutFn = func() (string, string, error) { return "sha-other", "t/1-merge", nil }
		m.ancestor = true
		landHeads(&e, mergeBase1, mergeBase1, "sha-record")

		err := refuse(t, st, e)
		want := "the worktree head sha-other differs from the verified sha " + mergeBase1
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want one containing %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(g.verified) != 0 || len(m.commits) != 0 {
			t.Fatalf("squash commits %v, record commits %v; want the proof order kept and no commit", g.verified, m.commits)
		}
	})

	t.Run("a base that moves again stops before the squash", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		mergeLandProof(&e, mergeBase1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return mergeBase1
			case 2:
				return "sha-new-base"
			case 3:
				return "sha-moved"
			default:
				return "sha-record"
			}
		}
		e.git.treeFn = func(rev string) (string, error) {
			if rev == "sha-new-base" {
				return "tree-new-base", nil
			}
			return "tree-merge", nil
		}
		e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "ok", nil }

		err := refuse(t, st, e)
		want := "land refused: main moved during the merge test"
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want one containing %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(g.verified) != 0 || len(e.git.mergeSeams().commits) != 0 {
			t.Fatalf("squash commits %v, record commits %v; want none after the move", g.verified, e.git.mergeSeams().commits)
		}
	})

	failures := []struct {
		name  string
		land  error
		want  string
		cause string
	}{
		{name: "a plain land failure", land: errors.New("git merge --squash: refused"),
			want: "land failed: git merge --squash: refused", cause: causeOutside},
		{name: "a squash conflict keeps its own cause",
			land: fmt.Errorf("%w: squash merge conflict or failure (CONFLICT)", gitx.ErrMergeConflict),
			want: "land failed: ", cause: causeUnset},
	}
	for _, tc := range failures {
		t.Run(tc.name+" stops before the record commit", func(t *testing.T) {
			e := mergeEnv(t)
			st, g := squashStyle(t, &e)
			mergeLandProof(&e, verifiedSHA1)
			landHeads(&e, verifiedSHA1, mergeBase1, "sha-record")
			e.git.treeFn = func(rev string) (string, error) {
				if rev == mergeBase1 {
					return "tree-base", nil
				}
				return "tree-verified", nil
			}
			g.landErr = tc.land

			err := refuse(t, st, e)
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("land error = %v, want one containing %q", err, tc.want)
			}
			wantCause(t, e.led, st.id, tc.cause)
			wantStatus(t, e.led, st.id, "stopped")
			if len(e.git.mergeSeams().commits) != 0 {
				t.Fatalf("record commits = %v, want none after a failed squash", e.git.mergeSeams().commits)
			}
		})
	}

	t.Run("a squash tree that differs from the tested tree makes no record", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		mergeLandProof(&e, verifiedSHA1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return verifiedSHA1
			case 2:
				return mergeBase1
			case 3:
				return "sha-squash"
			default:
				return "sha-record"
			}
		}
		e.git.treeFn = func(rev string) (string, error) {
			switch rev {
			case mergeBase1:
				return "tree-base", nil
			case "sha-squash":
				return "tree-other", nil
			default:
				return "tree-verified", nil
			}
		}

		err := refuse(t, st, e)
		if want := errLandTreeMismatch.Error(); !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want one containing %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(e.git.mergeSeams().commits) != 0 {
			t.Fatalf("record commits = %v, want none after the tree mismatch", e.git.mergeSeams().commits)
		}
		if !slices.Equal(g.verified, []string{verifiedSHA1}) {
			t.Fatalf("verified shas = %v, want the one squash commit", g.verified)
		}
	})

	t.Run("an already merged record names the sha and keeps the worktree", func(t *testing.T) {
		e := mergeEnv(t)
		st, _ := squashStyle(t, &e)
		m := mergeLandProof(&e, verifiedSHA1)
		landHeads(&e, verifiedSHA1, mergeBase1, "sha-squash")
		e.git.treeFn = func(rev string) (string, error) {
			if rev == mergeBase1 {
				return "tree-base", nil
			}
			return "tree-verified", nil
		}
		m.commitErr = fmt.Errorf("land: %s is already merged into main: %w", mergeSHA1, gitx.ErrAlreadyMerged)

		err := refuse(t, st, e)
		for _, want := range []string{"land refused: ", mergeSHA1, "is already merged into main", "; worktree kept"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("land error = %v, want one containing %q", err, want)
			}
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(m.commits) != 1 {
			t.Fatalf("record commits = %v, want the one that refused", m.commits)
		}
	})

	t.Run("a staged squash left by a crash stops at the checkout guard", func(t *testing.T) {
		e := mergeEnv(t)
		st, g := squashStyle(t, &e)
		mergeLandProof(&e, mergeBase1)
		landHeads(&e, mergeBase1, mergeBase1, "sha-record")
		e.git.dirtyFiles = func(int) []string { return []string{"staged.go"} }

		err := refuse(t, st, e)
		var moved checkoutMoved
		if !errors.As(err, &moved) {
			t.Fatalf("land error = %v, want the checkout guard's stop", err)
		}
		for _, want := range []string{
			"the main checkout changed during the run: staged.go",
			"nothing landed, the work is safe in the worktree",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("land error = %v, want one containing %q", err, want)
			}
		}
		if e.git.dirtyCalls != checkoutRetries {
			t.Fatalf("DirtyFiles calls = %d, want %d (the guard's own retry)", e.git.dirtyCalls, checkoutRetries)
		}
		esc := eventLines(t, e.led, st.id, "escalate")
		if len(esc) != 1 || !strings.HasPrefix(esc[0], "the main checkout changed during the run: staged.go") {
			t.Fatalf("escalate events = %v, want the checkout guard's line once", esc)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(g.verified) != 0 || len(e.git.mergeSeams().commits) != 0 {
			t.Fatalf("squash commits %v, record commits %v; want the guard before any commit", g.verified, e.git.mergeSeams().commits)
		}
	})
}
