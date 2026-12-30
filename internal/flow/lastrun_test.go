package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/remotetest"
)

// enableLastRun turns tests.host on with fake remote and local runners, so no
// test starts ssh.
func enableLastRun(e env) (env, *fakeRemote, *fakeLocal) {
	remote := &fakeRemote{answer: func(in remotetest.Input, _ int) remotetest.Result { return passingRemote(in) }}
	local := &fakeLocal{answer: passingLocal}
	e.deps.RunRemote = remote.run
	e.deps.TestRunner = local.run
	e.deps.TestHosts = func() ([]string, error) { return []string{"a"}, nil }
	return e, remote, local
}

func lastRunEnv(t *testing.T) (env, *fakeRemote, *fakeLocal) {
	t.Helper()
	return enableLastRun(newEnv(t))
}

func lastRunMergeEnv(t *testing.T) (env, *fakeRemote, *fakeLocal) {
	t.Helper()
	return enableLastRun(mergeEnv(t))
}

// lastRunApplyEnv leaves a ready apply task with tests.host on and a fake local
// runner, and returns its worktree.
func lastRunApplyEnv(t *testing.T) (env, string, string, *fakeLocal) {
	t.Helper()
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	e, _, local := enableLastRun(e)
	id := seedReady(t, &e)
	_, worktree, _, err := e.led.TaskRequest(id)
	if err != nil {
		t.Fatal(err)
	}
	return e, id, worktree, local
}

func TestLastRunLand(t *testing.T) {
	t.Run("green runs every gate command in the land worktree before landing", func(t *testing.T) {
		e, _, local := lastRunEnv(t)
		e.project.RequiredTests = requiredProject()
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		if len(local.calls) != len(wantCmds) {
			t.Fatalf("local calls = %v, want the last run's %d gate commands", local.calls, len(wantCmds))
		}
		for i, c := range local.calls {
			if c.dir != landDir || c.cmd != wantCmds[i] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, landDir, wantCmds[i])
			}
		}
		wantLine := "land: last run on this computer at main sha-1; the tests passed on the merge"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantLine) {
			t.Fatalf("test events = %q, want %q", got, wantLine)
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
		if len(e.git.landAdds) != 1 || e.git.landAdds[0] != landDir {
			t.Fatalf("land worktrees = %v, want %s", e.git.landAdds, landDir)
		}
		if !slices.Equal(e.git.treeCalls, []string{"sha-1"}) {
			t.Fatalf("TreeOf calls = %v, want the landed tree checked once", e.git.treeCalls)
		}
	})

	t.Run("red stops outside with nothing landed and the worktree kept", func(t *testing.T) {
		e, _, local := lastRunEnv(t)
		e.project.RequiredTests = requiredProject()
		e.herdr.onRun = e.workerReports("did it")
		out := "--- FAIL: TestSlow (1s)\nFAIL\n"
		local.answer = func(context.Context, string, string) (string, error) {
			return out, errors.New("exit status 1")
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		wantStop := "last run on this computer failed: tests fail on main at sha-1"
		if err == nil || !strings.Contains(err.Error(), wantStop) {
			t.Fatalf("Run error = %v, want %q", err, wantStop)
		}
		wantStatus(t, e.led, id, "stopped")
		wantCause(t, e.led, id, causeOutside)
		if len(e.git.landed) != 0 {
			t.Fatalf("landed = %v, want nothing landed", e.git.landed)
		}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		if len(e.git.removed) != 0 {
			t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
		}
		if _, statErr := os.Stat(worktree); statErr != nil {
			t.Fatalf("worktree %s: %v", worktree, statErr)
		}
		logs := gateLogs(t, e.reportDir, id)
		if len(logs) != 1 {
			t.Fatalf("gate logs = %v, want the failed last run saved once", logs)
		}
		data, readErr := os.ReadFile(logs[0])
		if readErr != nil || string(data) != out {
			t.Fatalf("gate log = %q, %v; want %q", data, readErr, out)
		}
		line := "land: last run on this computer failed, main sha-1: true; failed: TestSlow; output: " + logs[0]
		if len([]rune(line)) > maxGateLine {
			line = "land: last run on this computer failed, main sha-1: true; failed: TestSlow; output: " + filepath.Join("inbox", id, filepath.Base(logs[0]))
		}
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, line) {
			t.Fatalf("test events = %q, want %q", got, line)
		}
	})

	t.Run("a held squash task landed by continue gets the same run", func(t *testing.T) {
		e, _, local := lastRunEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		req := applyReq()
		req.Hold = true
		id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "ready")
		if len(local.calls) != 0 {
			t.Fatalf("local calls before the landing = %v, want none", local.calls)
		}

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		landDir := filepath.Join(e.project.WorktreesDir, id) + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run of true in %s", local.calls, landDir)
		}
		wantLine := "land: last run on this computer at main sha-1; the tests passed on the merge"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantLine) {
			t.Fatalf("test events = %q, want %q", got, wantLine)
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})
}

func TestLastRunMergeLand(t *testing.T) {
	t.Run("green merge style lands the merge commit after the run", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.headFn = func(n int) string {
			if n <= 2 {
				return mergeBase1
			}
			return "sha-merge-commit"
		}
		e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
		m.commitSHA = "sha-merge-commit"

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}
		landDir := st.dir + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run of true in %s", local.calls, landDir)
		}
		wantLine := "land: last run on this computer at main 2222222; the tests passed on the merge"
		if got := eventLines(t, e.led, st.id, "test"); !containsLine(got, wantLine) {
			t.Fatalf("test events = %q, want %q", got, wantLine)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "Fix x (T-1)", tree: "tree-merge", first: mergeBase1, merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("merge commits = %v, want exactly %v", m.commits, wantCommit)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want none for a merge task", e.git.landed)
		}
		if !slices.Equal(e.git.treeCalls, []string{"sha-merge-commit"}) {
			t.Fatalf("TreeOf calls = %v, want the landed tree checked", e.git.treeCalls)
		}
	})

	t.Run("green squash style lands the squash and record commits after the run", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st, g := squashStyle(t, &e)
		m := mergeLandProof(&e, mergeBase1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1, 2, 3:
				return mergeBase1
			case 4:
				return "sha-squash"
			default:
				return "sha-merge-commit"
			}
		}
		e.git.treeFn = func(rev string) (string, error) {
			if rev == mergeBase1 {
				return "tree-base", nil
			}
			return "tree-merge", nil
		}
		m.commitSHA = "sha-merge-commit"

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}
		landDir := st.dir + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run of true in %s", local.calls, landDir)
		}
		wantLine := "land: last run on this computer at main 2222222; the tests passed on the merge"
		if got := eventLines(t, e.led, st.id, "test"); !containsLine(got, wantLine) {
			t.Fatalf("test events = %q, want %q", got, wantLine)
		}
		if !slices.Equal(g.verified, []string{mergeBase1}) {
			t.Fatalf("verified shas = %v, want one squash landing of %s", g.verified, mergeBase1)
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "record merge of 1111111 (T-1)",
			tree: "tree-merge", first: "sha-squash", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("record commits = %v, want exactly %v", m.commits, wantCommit)
		}
		wantTrees := []string{mergeBase1, "sha-squash", "sha-merge-commit"}
		if !slices.Equal(e.git.treeCalls, wantTrees) {
			t.Fatalf("TreeOf calls = %v, want the base, squash and landed trees in %v", e.git.treeCalls, wantTrees)
		}
	})

	t.Run("red stops outside before any merge commit", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		out := "--- FAIL: TestMerge (1s)\nFAIL\n"
		local.answer = func(context.Context, string, string) (string, error) {
			return out, errors.New("exit status 1")
		}

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		wantStop := "last run on this computer failed: tests fail on main at 2222222"
		if err == nil || !strings.Contains(err.Error(), wantStop) {
			t.Fatalf("land error = %v, want %q", err, wantStop)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(m.commits) != 0 || len(e.git.landed) != 0 {
			t.Fatalf("record commits = %v, ordinary landings = %v; want none", m.commits, e.git.landed)
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
		logs := gateLogs(t, e.reportDir, st.id)
		if len(logs) != 1 {
			t.Fatalf("gate logs = %v, want the failed last run saved once", logs)
		}
		line := "land: last run on this computer failed, main 2222222: true; failed: TestMerge; output: " + logs[0]
		if len([]rune(line)) > maxGateLine {
			line = "land: last run on this computer failed, main 2222222: true; failed: TestMerge; output: " + filepath.Join("inbox", st.id, filepath.Base(logs[0]))
		}
		if got := eventLines(t, e.led, st.id, "test"); !containsLine(got, line) {
			t.Fatalf("test events = %q, want %q", got, line)
		}
	})
}

func TestLastRunSquashBaseMoved(t *testing.T) {
	t.Run("a differing tested tree is refused before the squash commit", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st, g := squashStyle(t, &e)
		m := mergeLandProof(&e, mergeBase1)
		moved := false
		e.git.headFn = func(int) string {
			if moved {
				return "sha-moved"
			}
			return mergeBase1
		}
		e.git.treeFn = func(rev string) (string, error) {
			if rev == mergeBase1 {
				return "tree-base", nil
			}
			return "tree-merge", nil
		}
		local.answer = func(context.Context, string, string) (string, error) {
			moved = true
			return "ok", nil
		}

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		want := "land refused: main moved during the merge test"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("land error = %v, want %q", err, want)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(g.verified) != 0 || len(e.git.landed) != 0 || len(m.commits) != 0 {
			t.Fatalf("squash commits %v, ordinary landings %v, record commits %v; want none", g.verified, e.git.landed, m.commits)
		}
		if len(local.calls) != 1 {
			t.Fatalf("local calls = %d, want one last run", len(local.calls))
		}
		if _, statErr := os.Stat(st.dir); statErr != nil {
			t.Fatalf("worktree: %v, want it kept", statErr)
		}
	})

	t.Run("a base tree that already holds the tested tree refuses at the record commit with no head re-read", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st, g := squashStyle(t, &e)
		m := mergeLandProof(&e, mergeBase1)
		moved := false
		e.git.headFn = func(int) string {
			if moved {
				return "sha-moved"
			}
			return mergeBase1
		}
		e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
		var runHeads, commitHeads int
		local.answer = func(context.Context, string, string) (string, error) {
			moved = true
			runHeads = e.git.headCalls
			return "ok", nil
		}
		m.commitErr = errors.New("land: main moved to sha-moved")
		m.onCommit = func() { commitHeads = e.git.headCalls }

		err := st.land(context.Background(), e.deps, st.noter(e.deps))
		if err == nil || !strings.Contains(err.Error(), "land failed: land: main moved to sha-moved") {
			t.Fatalf("land error = %v, want the record commit's plain moved-base stop", err)
		}
		if strings.Contains(err.Error(), "already merged") {
			t.Fatalf("land error = %v, want the plain moved-base error, not ErrAlreadyMerged", err)
		}
		wantCause(t, e.led, st.id, causeOutside)
		wantStatus(t, e.led, st.id, "stopped")
		if len(g.verified) != 0 || len(e.git.landed) != 0 {
			t.Fatalf("squash commits %v, ordinary landings %v; want none", g.verified, e.git.landed)
		}
		if len(m.commits) != 1 {
			t.Fatalf("record commits = %d, want the one that refused", len(m.commits))
		}
		if !moved {
			t.Fatal("the base did not move during the last run")
		}
		if runHeads != commitHeads || e.git.headCalls != runHeads {
			t.Fatalf("head reads = %d at the run, %d at the record commit, %d total; want no read between them", runHeads, commitHeads, e.git.headCalls)
		}
		if !slices.Equal(e.git.treeCalls, []string{mergeBase1}) {
			t.Fatalf("TreeOf calls = %v, want the base tree read only", e.git.treeCalls)
		}
		if len(local.calls) != 1 {
			t.Fatalf("local calls = %d, want one last run", len(local.calls))
		}
	})
}

func TestLastRunApply(t *testing.T) {
	t.Run("green on the fork applies the tested tree", func(t *testing.T) {
		e, id, worktree, local := lastRunApplyEnv(t)
		fork := applySHA("a")
		e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }

		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue " + id + ": applied onto main at " + shortSHA(fork) + ": 1 files, not committed"
		if line != want {
			t.Fatalf("line = %q, want %q", line, want)
		}
		wantStatus(t, e.led, id, "done")
		landDir := worktree + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run of true in %s", local.calls, landDir)
		}
		wantTest := "apply: last run on this computer at main " + shortSHA(fork) + "; the tests passed on the merge"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantTest) {
			t.Fatalf("test events = %q, want %q", got, wantTest)
		}
		if len(e.git.applies) != 1 || e.git.applies[0] != [2]string{fork, "tree-merge"} {
			t.Fatalf("applies = %v, want the tested tree onto the fork", e.git.applies)
		}
		if len(e.git.landAddRevs) != 1 || e.git.landAddRevs[0] != fork {
			t.Fatalf("land worktree revs = %v, want one at the fork", e.git.landAddRevs)
		}
	})

	t.Run("red on the fork applies nothing and stops", func(t *testing.T) {
		e, id, worktree, local := lastRunApplyEnv(t)
		fork := applySHA("a")
		e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
		local.answer = func(context.Context, string, string) (string, error) {
			return "--- FAIL: TestApply (1s)\nFAIL\n", errors.New("exit status 1")
		}

		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		wantStop := "last run on this computer failed: tests fail on main at " + shortSHA(fork)
		if err == nil || !strings.Contains(err.Error(), wantStop) {
			t.Fatalf("Continue error = %v, want %q", err, wantStop)
		}
		wantStatus(t, e.led, id, "stopped")
		if got := lastCauseLine(t, e, id); got != causeOutside {
			t.Fatalf("cause = %q, want %q", got, causeOutside)
		}
		if len(e.git.applies) != 0 {
			t.Fatalf("applies = %v, want nothing applied", e.git.applies)
		}
		if len(e.git.removed) != 0 {
			t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
		}
		if _, statErr := os.Stat(worktree); statErr != nil {
			t.Fatalf("worktree %s: %v", worktree, statErr)
		}
		logs := gateLogs(t, e.reportDir, id)
		if len(logs) != 1 {
			t.Fatalf("gate logs = %v, want the failed last run saved once", logs)
		}
		wantTest := "apply: last run on this computer failed on main at " + shortSHA(fork) + ": true"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantTest) {
			t.Fatalf("test events = %q, want %q", got, wantTest)
		}
	})

	t.Run("green with a head that moves during the run leaves the task ready", func(t *testing.T) {
		e, id, worktree, local := lastRunApplyEnv(t)
		fork, moved := applySHA("a"), applySHA("b")
		n := 0
		e.git.checkoutFn = func() (string, string, error) {
			n++
			if n <= 2 {
				return fork, "main", nil
			}
			return moved, "main", nil
		}

		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue " + id + ": main moved during the test; " + id + " stays ready"
		if line != want {
			t.Fatalf("line = %q, want %q", line, want)
		}
		wantStatus(t, e.led, id, "ready")
		if len(e.git.applies) != 0 || e.git.workTreeCalls != 0 {
			t.Fatalf("applies = %v, worktree reads = %d; want nothing written", e.git.applies, e.git.workTreeCalls)
		}
		if len(e.git.removed) != 0 {
			t.Fatalf("removed = %v, want the worktree kept", e.git.removed)
		}
		if len(local.calls) != 1 || local.calls[0].dir != worktree+".land" {
			t.Fatalf("local calls = %v, want one run in the land worktree", local.calls)
		}
		wantTest := "apply: last run on this computer at main " + shortSHA(fork) + "; the tests passed on the merge"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantTest) {
			t.Fatalf("test events = %q, want %q", got, wantTest)
		}
		wantNoApplyLock(t, e)
	})

	t.Run("red with a head that moves during the run stops as red", func(t *testing.T) {
		e, id, worktree, local := lastRunApplyEnv(t)
		fork, moved := applySHA("a"), applySHA("b")
		n := 0
		e.git.checkoutFn = func() (string, string, error) {
			n++
			if n <= 2 {
				return fork, "main", nil
			}
			return moved, "main", nil
		}
		local.answer = func(context.Context, string, string) (string, error) {
			return "--- FAIL: TestApply (1s)\nFAIL\n", errors.New("exit status 1")
		}

		_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		wantStop := "last run on this computer failed: tests fail on main at " + shortSHA(fork)
		if err == nil || !strings.Contains(err.Error(), wantStop) {
			t.Fatalf("Continue error = %v, want %q", err, wantStop)
		}
		wantStatus(t, e.led, id, "stopped")
		if got := lastCauseLine(t, e, id); got != causeOutside {
			t.Fatalf("cause = %q, want %q", got, causeOutside)
		}
		if len(e.git.applies) != 0 {
			t.Fatalf("applies = %v, want nothing applied", e.git.applies)
		}
		if e.git.checkoutCalls != 2 {
			t.Fatalf("CheckoutHead calls = %d, want no second read after the red run", e.git.checkoutCalls)
		}
		if len(local.calls) != 1 || local.calls[0].dir != worktree+".land" {
			t.Fatalf("local calls = %v, want one run in the land worktree", local.calls)
		}
	})
}

// cleanupOrderGit removes the land worktree through the fake and calls
// onRemove before each removal, so a test can see what the landing does next.
type cleanupOrderGit struct {
	*fakeGit
	onRemove func()
}

func (g *cleanupOrderGit) RemoveLandWorktree(repo, dir, branch string) error {
	g.onRemove()
	return g.fakeGit.RemoveLandWorktree(repo, dir, branch)
}

// TestLandMovedBaseCleanupAfterLanding: an ordinary moved-base land keeps the
// land worktree until LandVerified is done, even with tests.host off; a base
// that moves during the cleanup comes after the landing and leaves it landed.
func TestLandMovedBaseCleanupAfterLanding(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	removes := 0
	removed := false
	g := &cleanupOrderGit{fakeGit: e.git, onRemove: func() {
		removes++
		if removes > 1 {
			removed = true
		}
	}}
	e.deps.Git = g
	e.git.headFn = func(int) string {
		if removed {
			return "sha-new"
		}
		return "sha-1"
	}
	e.deps.TestRunner = (&fakeLocal{answer: passingLocal}).run

	id, err := runOneShot(t, e)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing before the cleanup", e.git.landed)
	}
	if removes != 2 {
		t.Fatalf("land worktree removals = %d, want the pre-add and post-land removals", removes)
	}
}

func TestLastRunMovedOnce(t *testing.T) {
	t.Run("ordinary land on a moved base keeps the moved text and runs once", func(t *testing.T) {
		e, _, local := lastRunEnv(t)
		movedBase(&e)
		id, err := runOneShot(t, e)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		worktree := filepath.Join(e.project.WorktreesDir, id)
		if len(local.calls) != 1 || local.calls[0].dir != worktree+".land" || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run in the land worktree", local.calls)
		}
		tests := eventLines(t, e.led, id, "test")
		if !containsLine(tests, "land: main moved to sha-1; the tests passed on the merge") {
			t.Fatalf("test events = %v, want the moved-base pass line", tests)
		}
		for _, line := range tests {
			if strings.HasPrefix(line, "land: last run on this computer") {
				t.Fatalf("test events = %v, want no last-run line on a moved base", tests)
			}
		}
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})

	t.Run("merge land on a moved base keeps the moved text and runs once", func(t *testing.T) {
		e, _, local := lastRunMergeEnv(t)
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.headFn = func(n int) string {
			switch n {
			case 1:
				return mergeBase1
			case 2:
				return "sha-new-base"
			default:
				return "sha-merge-commit"
			}
		}
		e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
		m.commitSHA = "sha-merge-commit"

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}
		landDir := st.dir + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run in %s", local.calls, landDir)
		}
		tests := eventLines(t, e.led, st.id, "test")
		if !containsLine(tests, "land: main moved to sha-new; the tests passed on the merge") {
			t.Fatalf("test events = %v, want the moved-base pass line", tests)
		}
		for _, line := range tests {
			if strings.HasPrefix(line, "land: last run on this computer") {
				t.Fatalf("test events = %v, want no last-run line on a moved base", tests)
			}
		}
		wantCommit := fakeMergeCommit{repo: e.repo, base: "main", message: "Fix x (T-1)", tree: "tree-merge", first: "sha-new-base", merged: mergeSHA1}
		if len(m.commits) != 1 || m.commits[0] != wantCommit {
			t.Fatalf("merge commits = %v, want exactly %v", m.commits, wantCommit)
		}
	})

	t.Run("apply on a moved head keeps the moved text and runs once", func(t *testing.T) {
		e, id, worktree, local := lastRunApplyEnv(t)
		b := applySHA("b")
		e.git.checkoutFn = func() (string, string, error) { return b, "main", nil }

		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(local.calls) != 1 || local.calls[0].dir != worktree+".land" || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run in the land worktree", local.calls)
		}
		wantTest := "apply: main at " + shortSHA(b) + " is not the fork; the tests passed on the merge"
		if got := eventLines(t, e.led, id, "test"); !containsLine(got, wantTest) {
			t.Fatalf("test events = %q, want %q", got, wantTest)
		}
		for _, line := range eventLines(t, e.led, id, "test") {
			if strings.HasPrefix(line, "apply: last run on this computer") {
				t.Fatalf("test events = %v, want no last-run line on a moved head", eventLines(t, e.led, id, "test"))
			}
		}
		if len(e.git.applies) != 1 || e.git.applies[0] != [2]string{b, "tree-merge"} {
			t.Fatalf("applies = %v, want the merge tree onto the moved head", e.git.applies)
		}
	})
}

func TestLastRunDryRun(t *testing.T) {
	t.Run("head is the fork", func(t *testing.T) {
		e, id, _, local := lastRunApplyEnv(t)
		fork := applySHA("a")
		e.git.checkoutFn = func() (string, string, error) { return fork, "main", nil }
		reads := 0
		e.deps.TestHosts = func() ([]string, error) {
			reads++
			return []string{"a"}, nil
		}
		eventsBefore := len(mustEvents(t, e, id))
		pidBefore := clientPIDOf(t, e, id)

		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
		if err != nil {
			t.Fatalf("Continue(dry): %v", err)
		}
		want := "continue " + id + ": apply onto main at " + shortSHA(fork) + "; the head is the fork, one run on this computer before the write"
		if line != want {
			t.Fatalf("line = %q, want %q", line, want)
		}
		if reads != 1 {
			t.Errorf("tests.host reads = %d, want the read at the start of the dry run", reads)
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want no run in a dry run", local.calls)
		}
		wantUnchanged(t, e, id, eventsBefore, pidBefore)
	})

	t.Run("moved head keeps the re-test line", func(t *testing.T) {
		e, id, _, local := lastRunApplyEnv(t)
		other := applySHA("b")
		e.git.checkoutFn = func() (string, string, error) { return other, "main", nil }
		reads := 0
		e.deps.TestHosts = func() ([]string, error) {
			reads++
			return []string{"a"}, nil
		}
		eventsBefore := len(mustEvents(t, e, id))
		pidBefore := clientPIDOf(t, e, id)

		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true)
		if err != nil {
			t.Fatalf("Continue(dry): %v", err)
		}
		want := "continue " + id + ": apply onto main at " + shortSHA(other) + "; re-test on main at " + shortSHA(other)
		if line != want {
			t.Fatalf("line = %q, want %q", line, want)
		}
		if reads != 1 {
			t.Errorf("tests.host reads = %d, want the read at the start of the dry run", reads)
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want no run in a dry run", local.calls)
		}
		wantUnchanged(t, e, id, eventsBefore, pidBefore)
	})
}

func TestLastRunSettingRead(t *testing.T) {
	t.Run("a failed read runs the last run", func(t *testing.T) {
		e := newEnv(t)
		e.project.RequiredTests = requiredProject()
		remote := &fakeRemote{}
		local := &fakeLocal{answer: passingLocal}
		e.deps.RunRemote = remote.run
		e.deps.TestRunner = local.run
		e.deps.TestHosts = func() ([]string, error) {
			return nil, errors.New("read tests.host: disk error")
		}
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(remote.calls) != 0 {
			t.Fatalf("remote calls = %v, want none when the read failed", remote.calls)
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		if len(local.calls) != 6 {
			t.Fatalf("local calls = %d, want the gate and the last run on this computer", len(local.calls))
		}
		for i, c := range local.calls {
			wantDir := worktree
			if i >= 3 {
				wantDir = landDir
			}
			if c.dir != wantDir || c.cmd != wantCmds[i%3] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, wantDir, wantCmds[i%3])
			}
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})

	t.Run("a change during the landing does not change it", func(t *testing.T) {
		e, _, _ := lastRunMergeEnv(t)
		reads := 0
		hosts := []string{"a"}
		e.deps.TestHosts = func() ([]string, error) {
			reads++
			return hosts, nil
		}
		local := &fakeLocal{answer: func(_ context.Context, _, _ string) (string, error) {
			hosts = nil
			return "ok", nil
		}}
		e.deps.TestRunner = local.run
		st := mergeTaskState(t, e, storedMergeRequest())
		m := mergeLandProof(&e, mergeBase1)
		e.git.headFn = func(n int) string {
			if n <= 2 {
				return mergeBase1
			}
			return "sha-merge-commit"
		}
		e.git.treeFn = func(string) (string, error) { return "tree-merge", nil }
		m.commitSHA = "sha-merge-commit"

		if err := st.land(context.Background(), e.deps, st.noter(e.deps)); err != nil {
			t.Fatalf("land: %v", err)
		}
		if reads != 1 {
			t.Fatalf("tests.host reads = %d, want the single read at the start of the landing", reads)
		}
		landDir := st.dir + ".land"
		if len(local.calls) != 1 || local.calls[0].dir != landDir || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %v, want one run in %s", local.calls, landDir)
		}
		wantLine := "land: last run on this computer at main 2222222; the tests passed on the merge"
		if got := eventLines(t, e.led, st.id, "test"); !containsLine(got, wantLine) {
			t.Fatalf("test events = %q, want %q", got, wantLine)
		}
		if len(m.commits) != 1 {
			t.Fatalf("merge commits = %d, want one", len(m.commits))
		}
	})

	t.Run("the run also happens when the gate fell back to this computer", func(t *testing.T) {
		e, remote, local := lastRunEnv(t)
		e.project.RequiredTests = requiredProject()
		e.herdr.onRun = e.workerReports("did it")
		remote.answer = func(remotetest.Input, int) remotetest.Result {
			return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New("host unreachable: ssh failed"), Unreachable: true}}
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		if len(local.calls) != 6 {
			t.Fatalf("local calls = %d, want the gate fallback and the last run, three commands each", len(local.calls))
		}
		for i, c := range local.calls {
			wantDir := worktree
			if i >= 3 {
				wantDir = landDir
			}
			if c.dir != wantDir || c.cmd != wantCmds[i%3] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, wantDir, wantCmds[i%3])
			}
		}
		wantGateHost := "tests ran on this computer (a: unreachable)"
		if got := eventLines(t, e.led, id, "gate-host"); len(got) != 1 || got[0] != wantGateHost {
			t.Fatalf("gate-host events = %q, want [%s]", got, wantGateHost)
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})
}
