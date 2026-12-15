package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// mergeSHA1 and mergeBase1 are the two shas of a merge test: the commit merged
// and the worktree HEAD the merge started from.
const (
	mergeSHA1  = "1111111111111111111111111111111111111111"
	mergeBase1 = "2222222222222222222222222222222222222222"
)

// mergeRequest is a one-shot request that asks flow to merge mergeSHA1 into its
// worktree. MergeBase stays empty: the flow fills it from the worktree HEAD.
func mergeRequest() Request {
	r := sizeOneShot()
	r.MergeSHA = mergeSHA1
	return r
}

// storedMergeRequest is a merge request as the flow stores it, with the
// worktree HEAD the merge started from filled in.
func storedMergeRequest() Request {
	r := mergeRequest()
	r.MergeBase = mergeBase1
	return r
}

// mergeEnv is newEnv with the worktree HEAD of a merge; its MergeInto commits a
// clean --no-ff merge at once.
func mergeEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	e.git.headAnswer = mergeBase1
	return e
}

// mergeConflict makes MergeInto leave the conflict state: MERGE_HEAD holds the
// requested sha and one path is unmerged.
func mergeConflict(g *fakeGit) func(string) error {
	return func(string) error {
		g.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		g.unmergedFn = func() ([]string, error) { return []string{"a.go"}, nil }
		return nil
	}
}

// mergeConcludedThenReports is an onRun for a merge writer: it concludes the
// merge as the prompt asks and files the report.
func mergeConcludedThenReports(e env, text string) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		e.git.mergeHeadFn, e.git.unmergedFn = nil, nil
		e.workerReports(text)(dir, argv)
	}
}

// wantGitOrder fails unless the named git calls happened in the given order.
func wantGitOrder(t *testing.T, g *fakeGit, names ...string) {
	t.Helper()
	i := 0
	for _, name := range g.order {
		if i < len(names) && name == names[i] {
			i++
		}
	}
	if i != len(names) {
		t.Fatalf("git calls = %v, want %v in that order", g.order, names)
	}
}

// storedAtMerge captures the stored request JSON as it stands when the merge is
// replayed, and fails the test unless exactly one task exists by then.
func storedAtMerge(t *testing.T, e env) *string {
	t.Helper()
	at := new(string)
	e.git.onCall = func(name string) {
		if name != "mergeInto" {
			return
		}
		tasks, err := e.led.Tasks()
		if err != nil || len(tasks) != 1 {
			t.Errorf("tasks when the merge ran = %v, %v; want one stored task", tasks, err)
			return
		}
		request, _, ok, err := e.led.TaskRequest(tasks[0].ID)
		if err != nil || !ok {
			t.Errorf("stored request when the merge ran = %q, %v", request, err)
			return
		}
		*at = request
	}
	return at
}

// mergeTaskState is a taskState of r with a real task row, a stored request and
// a worktree, so a size or land check can stop and finalize it.
func mergeTaskState(t *testing.T, e env, r Request) *taskState {
	t.Helper()
	id, err := e.led.NewTask(r.Title, r.tier(), "t/1-merge")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.project.WorktreesDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, r), dir); err != nil {
		t.Fatal(err)
	}
	return &taskState{id: id, repo: e.repo, base: "main", branch: "t/1-merge", dir: dir, req: r, p: e.project, runs: newRunBook(e.led)}
}

// seedOpenMerge leaves an open task whose stored request holds the merge, as
// the crash between the request store and the replay leaves it.
func seedOpenMerge(t *testing.T, e env) (string, string) {
	t.Helper()
	id, err := e.led.NewTask("Merge me", TierOneShot, "t/1-merge-me")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.project.WorktreesDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, storedMergeRequest()), dir); err != nil {
		t.Fatal(err)
	}
	return id, dir
}

// TestMergePrepareRefusals: every request the flow cannot merge as recorded is
// refused before a task row, a worktree or a pane exists, each with its own
// reason; an empty MergeSHA stays the ordinary request.
func TestMergePrepareRefusals(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*env, *Request)
		want   string
	}{
		{name: "short hex", mutate: func(_ *env, r *Request) { r.MergeSHA = "abc1234" }, want: "flow: merge sha"},
		{name: "ref name", mutate: func(_ *env, r *Request) { r.MergeSHA = "main" }, want: "flow: merge sha"},
		{name: "option shaped", mutate: func(_ *env, r *Request) { r.MergeSHA = "--help" }, want: "flow: merge sha"},
		{name: "uppercase", mutate: func(_ *env, r *Request) {
			r.MergeSHA = strings.ToUpper("abcdef0123456789abcdef0123456789abcdef01")
		}, want: "flow: merge sha"},
		{name: "non hex", mutate: func(_ *env, r *Request) { r.MergeSHA = strings.Repeat("g", 40) }, want: "flow: merge sha"},
		{name: "spec tier", mutate: func(_ *env, r *Request) { r.Tier = TierSpec }, want: "flow: merge runs on the one-shot tier"},
		{name: "reviewed tier", mutate: func(_ *env, r *Request) { r.Tier = TierReviewed }, want: "flow: merge runs on the one-shot tier"},
		{name: "brief only", mutate: func(_ *env, r *Request) { r.BriefOnly = true }, want: "flow: merge cannot end with the brief round only"},
		{name: "apply mode", mutate: func(e *env, _ *Request) { e.project.Land.Mode = config.LandApply }, want: "flow: merge cannot run in apply mode"},
		{name: "caller merge base", mutate: func(_ *env, r *Request) { r.MergeBase = mergeBase1 }, want: "flow: merge base is filled by the flow"},
		{name: "caller merge base without a merge", mutate: func(_ *env, r *Request) {
			r.MergeSHA, r.MergeBase = "", mergeBase1
		}, want: "flow: merge base is filled by the flow"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := mergeEnv(t)
			// A case that wrongly passes prepare would wait for a report that
			// never comes; answering one makes that a plain assertion failure.
			e.herdr.onRun = e.workerReports("did it")
			r := mergeRequest()
			tc.mutate(&e, &r)
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want one containing %q", err, tc.want)
			}
			if id != "" {
				t.Fatalf("Run id = %q, want no task", id)
			}
			tasks, err := e.led.Tasks()
			if err != nil || len(tasks) != 0 {
				t.Fatalf("tasks = %v, %v; want none before the refusal", tasks, err)
			}
			if e.herdr.panes != 0 || len(e.git.worktrees) != 0 || len(e.git.mergeIntos) != 0 {
				t.Fatalf("panes %d, worktrees %v, merges %v; want nothing launched", e.herdr.panes, e.git.worktrees, e.git.mergeIntos)
			}
		})
	}

	t.Run("empty merge sha is the ordinary request", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did it")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.git.mergeIntos) != 0 || e.git.mergeHeadCalls != 0 || len(e.git.resolutionArgs) != 0 {
			t.Fatalf("an ordinary run read the merge surface: %v", e.git.order)
		}
	})
}

// TestMergeReplayOrderAndOutcomes: the merge request is stored with both shas
// before MergeInto runs once, a conflict and a clean merge both go on to the
// writer, and every other MergeInto answer or a failed HEAD read stops the task
// outside with the worktree kept.
func TestMergeReplayOrderAndOutcomes(t *testing.T) {
	t.Run("a conflict is stored, replayed once and goes to the writer", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.mergeIntoFn = mergeConflict(e.git)
		mergeLands(&e)
		e.herdr.onRun = mergeConcludedThenReports(e, "resolved")
		stored := storedAtMerge(t, e)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
		if err != nil {
			t.Fatalf("Run error = %v, want the merge to land after the writer", err)
		}
		if *stored != mustJSON(t, storedMergeRequest()) {
			t.Fatalf("stored request at the merge = %q, want both shas", *stored)
		}
		wantGitOrder(t, e.git, "addWorktree", "head", "mergeInto")
		if len(e.git.mergeIntos) != 1 || e.git.mergeIntos[0] != mergeSHA1 {
			t.Fatalf("merges = %v, want one merge of %s", e.git.mergeIntos, mergeSHA1)
		}
		if e.herdr.panes != 1 {
			t.Fatalf("panes = %d, want the one writer", e.herdr.panes)
		}
		// The land is one merge commit, never a squash: the ordinary landing
		// stays empty for a merge.
		if len(e.git.landed) != 0 {
			t.Fatalf("ordinary landings = %v, want the merge commit only", e.git.landed)
		}
		commits := e.git.mergeSeams().commits
		if len(commits) != 1 || commits[0].first != mergeBase1 || commits[0].merged != mergeSHA1 {
			t.Fatalf("merge commits = %v, want one with first %s and second %s", commits, mergeBase1, mergeSHA1)
		}
		wantStatus(t, e.led, id, "done")
	})

	t.Run("a clean merge goes to the writer with the resolution set", func(t *testing.T) {
		e := mergeEnv(t)
		mergeLands(&e)
		e.herdr.onRun = e.workerReports("done")

		if _, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest()); err != nil {
			t.Fatalf("Run error = %v, want the merge to land", err)
		}
		if e.herdr.panes != 1 || len(e.git.mergeIntos) != 1 {
			t.Fatalf("panes %d, merges %v; want one writer after one merge", e.herdr.panes, e.git.mergeIntos)
		}
		if len(e.git.resolutionArgs) == 0 || e.git.resolutionArgs[0] != [2]string{mergeBase1, mergeSHA1} {
			t.Fatalf("resolution reads = %v, want the stored pair", e.git.resolutionArgs)
		}
	})

	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{name: "already merged", err: fmt.Errorf("merge: %s is already merged into HEAD", mergeSHA1), want: "already merged into HEAD"},
		{name: "other git error", err: errors.New("git merge --no-ff: bad revision"), want: "bad revision"},
	} {
		t.Run(tc.name+" stops outside", func(t *testing.T) {
			e := mergeEnv(t)
			e.git.mergeIntoFn = func(string) error { return tc.err }
			_, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want one containing %q", err, tc.want)
			}
			if e.herdr.panes != 0 || len(e.git.removed) != 0 {
				t.Fatalf("panes %d, removed %v; want no writer and a kept worktree", e.herdr.panes, e.git.removed)
			}
			if esc := eventLines(t, e.led, "T-1", "escalate"); len(esc) != 1 || !strings.Contains(esc[0], "worktree kept at") {
				t.Fatalf("escalate = %v, want the kept worktree", esc)
			}
		})
	}

	t.Run("a failed HEAD read stops before the merge", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.headErr = errors.New("git rev-parse HEAD: timed out after 2m0s")
		_, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
		if err == nil || !strings.Contains(err.Error(), "read the worktree head") {
			t.Fatalf("Run error = %v, want the HEAD read failure", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 {
			t.Fatalf("merges %v, panes %d; want nothing merged or launched", e.git.mergeIntos, e.herdr.panes)
		}
	})

	t.Run("a failed request store stops before the merge", func(t *testing.T) {
		e := mergeEnv(t)
		e.deps.storeRequest = func(_, _, _ string) error { return errors.New("ledger is locked") }
		_, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
		if err == nil || !strings.Contains(err.Error(), "store request") {
			t.Fatalf("Run error = %v, want the store failure", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 {
			t.Fatalf("merges %v, panes %d; want nothing merged or launched", e.git.mergeIntos, e.herdr.panes)
		}
	})
}

// TestMergeRecoveryAndNoReplay: the stored merge is never replayed by a
// continue, a resume or a writer start. The two crash windows are refused by
// the existing status and clean rules, the relaunch reuses its argv with no
// second state read, and the writer start reads the worktree state it needs.
func TestMergeRecoveryAndNoReplay(t *testing.T) {
	ctx := context.Background()

	t.Run("a crash before the replay cannot resume without a live writer", func(t *testing.T) {
		e := mergeEnv(t)
		deadClient(&e)
		id, _ := seedOpenMerge(t, e)
		if err := e.led.SetClientPID(id, 100); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		_, err := Resume(ctx, e.deps, e.repo, e.project, id)
		if err == nil || !strings.HasPrefix(err.Error(), resumeRefused) {
			t.Fatalf("Resume error = %v, want a resume refusal", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 || e.git.mergeHeadCalls != 0 {
			t.Fatalf("merges %v, panes %d, MERGE_HEAD reads %d; want no replay and no pane", e.git.mergeIntos, e.herdr.panes, e.git.mergeHeadCalls)
		}
	})

	t.Run("the open-status window is refused and stays open", func(t *testing.T) {
		e := mergeEnv(t)
		id, _ := seedOpenMerge(t, e)
		_, err := Continue(ctx, e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), `task status "open" is not stopped`) {
			t.Fatalf("Continue error = %v, want the open-status refusal", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 {
			t.Fatalf("merges %v, panes %d; want no replay and no writer", e.git.mergeIntos, e.herdr.panes)
		}
		wantStatus(t, e.led, id, "open")
	})

	t.Run("the conflicted window is refused on the dirty worktree", func(t *testing.T) {
		e := mergeEnv(t)
		id, dir := seedStopped(t, e, storedMergeRequest())
		e.git.dirty = map[string]bool{dir: true}
		e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		_, err := Continue(ctx, e.deps, e.repo, e.project, id, false)
		want := fmt.Sprintf("the worktree %s is not clean; commit or discard its changes first", dir)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Continue error = %v, want the dirty-worktree refusal", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 {
			t.Fatalf("merges %v, panes %d; want no replay and no writer", e.git.mergeIntos, e.herdr.panes)
		}
		wantStatus(t, e.led, id, "stopped")
	})

	t.Run("the relaunch reuses argv and reads no state again", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.mergeIntoFn = mergeConflict(e.git)
		var reads []int
		e.herdr.onRun = func(dir string, argv []string) {
			reads = append(reads, e.git.mergeHeadCalls)
			mergeConcludedThenReports(e, "resolved")(dir, argv)
		}
		e.herdr.waitFails = func(n int) error {
			if n == 1 {
				return errors.New("agent not found")
			}
			return nil
		}
		_, _ = Run(ctx, e.deps, e.repo, e.project, mergeRequest())
		if len(e.herdr.argvs) != 2 || !slices.Equal(e.herdr.argvs[0], e.herdr.argvs[1]) {
			t.Fatalf("launch argvs = %d, want two equal launches", len(e.herdr.argvs))
		}
		if !slices.Equal(reads, []int{2, 2}) {
			t.Fatalf("MERGE_HEAD reads at each launch = %v, want the note and one check, then none", reads)
		}
		if len(e.git.mergeIntos) != 1 {
			t.Fatalf("merges = %v, want one replay", e.git.mergeIntos)
		}
	})

	t.Run("the writer start reads the state it needs", func(t *testing.T) {
		e := mergeEnv(t)
		d, m := e.deps, mergeIdentity{sha: mergeSHA1, base: mergeBase1}
		if err := d.mergeState("/wt", m); err != nil {
			t.Fatalf("a committed clean merge refused: %v", err)
		}
		e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		if err := d.mergeState("/wt", m); err != nil {
			t.Fatalf("an open merge on the requested sha refused: %v", err)
		}
	})

	for _, tc := range []struct {
		name  string
		given func(*fakeGit)
		want  string
	}{
		{name: "wrong MERGE_HEAD", given: func(g *fakeGit) {
			g.mergeHeadFn = func() (string, bool, error) { return strings.Repeat("3", 40), true, nil }
		}, want: "not the requested merge"},
		{name: "invalid MERGE_HEAD", given: func(g *fakeGit) {
			g.mergeHeadFn = func() (string, bool, error) { return "", true, nil }
		}, want: "not the requested merge"},
		{name: "never replayed", given: func(g *fakeGit) {
			g.resolutionFn = func(string, string) ([]string, error) {
				return nil, fmt.Errorf("gitx: no merge found: %w", gitx.ErrNoMergeFound)
			}
		}, want: "was never replayed; start a fresh run"},
		{name: "read timeout", given: func(g *fakeGit) {
			g.resolutionFn = func(string, string) ([]string, error) {
				return nil, errors.New("git rev-list: timed out after 2m0s")
			}
		}, want: "timed out"},
		{name: "MERGE_HEAD read error", given: func(g *fakeGit) {
			g.mergeHeadFn = func() (string, bool, error) { return "", false, errors.New("git rev-parse --git-path: disk error") }
		}, want: "read MERGE_HEAD"},
	} {
		t.Run(tc.name+" stops the start", func(t *testing.T) {
			e := mergeEnv(t)
			tc.given(e.git)
			st := &taskState{id: "T-1", repo: e.repo, branch: "t/1-merge", dir: t.TempDir(), req: storedMergeRequest(), p: e.project, runs: newRunBook(e.led)}
			if _, err := st.startWriter(ctx, e.deps, workerSession{prompt: "work", label: "worker"}); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("startWriter error = %v, want one containing %q", err, tc.want)
			}
			if e.herdr.panes != 0 || len(e.git.mergeIntos) != 0 {
				t.Fatalf("panes %d, merges %v; want no pane and no replay", e.herdr.panes, e.git.mergeIntos)
			}
		})
	}

	t.Run("a resume with a live writer does not replay", func(t *testing.T) {
		e := resumeEnv(t)
		deadClient(&e)
		e.git.headAnswer = mergeBase1
		id, err := e.led.NewTask("Merge me", TierOneShot, "t/1-merge-me")
		if err != nil {
			t.Fatal(err)
		}
		dir := resumeDir(e)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetTaskRequest(id, mustJSON(t, storedMergeRequest()), dir); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetClientPID(id, 100); err != nil {
			t.Fatal(err)
		}
		if _, err := e.led.StartRun(id, seatWriter, "fake", "model-a", "pane-1", "Sule"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		// The adopted writer files no report, so the wait runs out; the point is
		// that the resume reattached without replaying the merge.
		e.deps.WorkerTimeout = 50 * time.Millisecond
		if _, err := Resume(ctx, e.deps, e.repo, e.project, id); err == nil || !strings.Contains(err.Error(), "worker timeout") {
			t.Fatalf("Resume error = %v, want the worker timeout after the reattach", err)
		}
		if len(e.git.mergeIntos) != 0 || e.herdr.panes != 0 || e.herdr.runs != 0 {
			t.Fatalf("merges %v, panes %d, runs %d; a resume must launch and replay nothing", e.git.mergeIntos, e.herdr.panes, e.herdr.runs)
		}
		if runs, err := e.led.Runs(id); err != nil || len(runs) != 1 {
			t.Fatalf("runs = %v, %v; want the one adopted run", runs, err)
		}
	})

	t.Run("apply mode refuses a stored merge before any worktree read", func(t *testing.T) {
		e := mergeEnv(t)
		id, _ := seedStopped(t, e, storedMergeRequest())
		e.project.Land.Mode = config.LandApply
		for _, dry := range []bool{false, true} {
			_, err := Continue(ctx, e.deps, e.repo, e.project, id, dry)
			if err == nil || !strings.HasPrefix(err.Error(), continueRefused) || !strings.Contains(err.Error(), "apply mode") {
				t.Fatalf("Continue(dry=%v) error = %v, want the apply-mode refusal", dry, err)
			}
		}
		wantStatus(t, e.led, id, "stopped")
		if len(e.git.order) != 0 {
			t.Fatalf("git calls = %v, want the refusal before any worktree read", e.git.order)
		}

		opened, err := e.led.NewTask("Merge me", TierOneShot, "t/2-merge-me")
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(e.project.WorktreesDir, opened)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetTaskRequest(opened, mustJSON(t, storedMergeRequest()), dir); err != nil {
			t.Fatal(err)
		}
		if _, err := e.led.StartRun(opened, seatWriter, "fake", "model-a", "pane-1", ""); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(opened, "working"); err != nil {
			t.Fatal(err)
		}
		if _, err := Resume(ctx, e.deps, e.repo, e.project, opened); err == nil || !strings.HasPrefix(err.Error(), resumeRefused) || !strings.Contains(err.Error(), "apply mode") {
			t.Fatalf("Resume error = %v, want the apply-mode refusal", err)
		}
		if len(e.git.order) != 0 || e.herdr.panes != 0 {
			t.Fatalf("git calls = %v, panes = %d; want the refusal before any worktree read or pane", e.git.order, e.herdr.panes)
		}
	})
}

// TestMergePromptAndConclude: the merge prompt names both shas, the test
// command, the conflict work and the clean-merge case, its path list is capped
// for display only, and every commit the flow makes is refused while the merge
// is still open.
func TestMergePromptAndConclude(t *testing.T) {
	ctx := context.Background()

	conflictPrompt := func(t *testing.T) (env, string) {
		t.Helper()
		e := mergeEnv(t)
		mergeLands(&e)
		paths := make([]string, 25)
		for i := range paths {
			paths[i] = fmt.Sprintf("f%02d.go", i)
		}
		e.git.mergeIntoFn = func(string) error {
			e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
			e.git.unmergedFn = func() ([]string, error) { return paths, nil }
			return nil
		}
		e.herdr.onRun = mergeConcludedThenReports(e, "resolved")
		if _, err := Run(ctx, e.deps, e.repo, e.project, mergeRequest()); err != nil {
			t.Fatalf("Run error = %v, want the merge to land after the writer", err)
		}
		if len(e.herdr.argvs) == 0 {
			t.Fatal("no writer was launched")
		}
		return e, e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
	}

	t.Run("the conflict prompt names the merge, the test command and the commit", func(t *testing.T) {
		e, prompt := conflictPrompt(t)
		for _, part := range []string{
			mergeSHA1, mergeBase1, e.project.TestCmd, "resolve every conflict",
			"run the project's test command", "conclude this already-started merge with git commit",
			"start no NEW merge, rebase or push", "do not push; do not merge",
			"f19.go", "and 5 more",
		} {
			if !strings.Contains(prompt, part) {
				t.Fatalf("prompt lacks %q: %q", part, prompt)
			}
		}
		if strings.Contains(prompt, "f20.go") || strings.Contains(prompt, "f24.go") {
			t.Fatalf("prompt shows a path past the 20-path display: %q", prompt)
		}
		if e.git.commits != 1 {
			t.Fatalf("commits = %d, want the concluded merge committed once", e.git.commits)
		}
	})

	t.Run("the clean-merge prompt asks for nothing and names no commit", func(t *testing.T) {
		e := mergeEnv(t)
		mergeLands(&e)
		e.herdr.onRun = e.workerReports("done")
		if _, err := Run(ctx, e.deps, e.repo, e.project, mergeRequest()); err != nil {
			t.Fatalf("Run error = %v, want the merge to land", err)
		}
		prompt := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
		for _, part := range []string{mergeSHA1, mergeBase1, "nothing needs resolving", "start no NEW merge, rebase or push", "do not push; do not merge"} {
			if !strings.Contains(prompt, part) {
				t.Fatalf("prompt lacks %q: %q", part, prompt)
			}
		}
		if strings.Contains(prompt, "git commit") {
			t.Fatalf("the clean-merge prompt asks for a commit: %q", prompt)
		}
		if e.git.commits != 1 {
			t.Fatalf("commits = %d, want the flow's own commit once", e.git.commits)
		}
	})

	t.Run("a continued writer reads the current conflict state and both notes", func(t *testing.T) {
		e := mergeEnv(t)
		mergeLands(&e)
		id, dir := seedStopped(t, e, storedMergeRequest())
		e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		e.git.unmergedFn = func() ([]string, error) { return []string{"a.go"}, nil }
		// The continued writer is the plan's NextWriter: a brief and a writer run
		// with no checkpoint, and the worktree dirty with the open merge.
		seedWriterStopRuns(t, e, id)
		e.git.dirty = map[string]bool{dir: true}
		e.herdr.onRun = mergeConcludedThenReports(e, "resolved")
		if _, err := Continue(ctx, e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue error = %v, want the merge to land after the writer", err)
		}
		prompt := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
		for _, part := range []string{"an earlier writer run", "merge note:", "a.go", mergeSHA1} {
			if !strings.Contains(prompt, part) {
				t.Fatalf("prompt lacks %q: %q", part, prompt)
			}
		}
	})

	t.Run("an unmerged path list that cannot be read stops before the pane", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.unmergedFn = func() ([]string, error) { return nil, errors.New("git diff --name-only: timed out after 2m0s") }
		_, err := Run(ctx, e.deps, e.repo, e.project, mergeRequest())
		if err == nil || !strings.Contains(err.Error(), "read the unmerged paths") {
			t.Fatalf("Run error = %v, want the unmerged-path read failure", err)
		}
		if e.herdr.panes != 0 {
			t.Fatalf("panes = %d, want none before the read succeeded", e.herdr.panes)
		}
	})

	for _, tc := range []struct {
		name  string
		given func(*fakeGit)
		want  string
	}{
		{name: "a held MERGE_HEAD stops before the commit", given: func(g *fakeGit) {
			g.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		}, want: "is still open"},
		{name: "an open unmerged path stops before the commit", given: func(g *fakeGit) {
			g.unmergedFn = func() ([]string, error) { return []string{"a.go"}, nil }
		}, want: "unmerged paths a.go"},
		{name: "a failed read stops before the commit", given: func(g *fakeGit) {
			calls := 0
			g.unmergedFn = func() ([]string, error) {
				calls++
				if calls == 2 {
					return nil, errors.New("git diff --name-only: timed out after 2m0s")
				}
				return nil, nil
			}
		}, want: "read the unmerged paths"},
		{name: "a failed MERGE_HEAD read stops before the commit", given: func(g *fakeGit) {
			// the note reads MERGE_HEAD first and the writer start checks it
			// next, so the third read is the conclude guard's.
			calls := 0
			g.mergeHeadFn = func() (string, bool, error) {
				calls++
				if calls == 3 {
					return "", false, errors.New("git rev-parse --git-path MERGE_HEAD: timed out after 2m0s")
				}
				return "", false, nil
			}
		}, want: "read MERGE_HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := mergeEnv(t)
			e.herdr.onRun = e.workerReports("did it")
			tc.given(e.git)
			if _, err := Run(ctx, e.deps, e.repo, e.project, mergeRequest()); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want one containing %q", err, tc.want)
			}
			if e.git.commits != 0 || len(e.git.removed) != 0 {
				t.Fatalf("commits %d, removed %v; want no commit and a kept worktree", e.git.commits, e.git.removed)
			}
		})
	}

	t.Run("the gate fix round is guarded too", func(t *testing.T) {
		e := mergeEnv(t)
		e.herdr.onRun = e.workerReports("tried")
		rounds := 0
		e.deps.TestRunner = func(context.Context, string, string) (string, error) {
			rounds++
			if rounds == 1 {
				return "FAIL: boom", errors.New("exit status 1")
			}
			return "ok", nil
		}
		e.herdr.onPrompt = func(string) {
			e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
			e.workerReportsAgain("fixed")("")
		}
		_, err := Run(ctx, e.deps, e.repo, e.project, mergeRequest())
		if err == nil || !strings.Contains(err.Error(), "is still open") {
			t.Fatalf("Run error = %v, want the open-merge stop after the fix", err)
		}
		if e.git.commits != 1 {
			t.Fatalf("commits = %d, want only the writer report's commit, never the open merge's", e.git.commits)
		}
	})

	t.Run("the hand-commit route is guarded too", func(t *testing.T) {
		e := newEnv(t)
		r := storedMergeRequest()
		r.Seat = "code-writer"
		id, dir := seedHandWriter(t, e, r)
		handReport(t, e, id)
		e.git.dirty = map[string]bool{dir: true}
		e.git.mergeHeadFn = func() (string, bool, error) { return mergeSHA1, true, nil }
		if _, err := Continue(ctx, e.deps, e.repo, e.project, id, false); err == nil || !strings.Contains(err.Error(), "is still open") {
			t.Fatalf("Continue error = %v, want the open-merge stop before CommitAll", err)
		}
		if e.git.commits != 0 || len(e.git.removed) != 0 {
			t.Fatalf("commits %d, removed %v; want no commit and a kept worktree", e.git.commits, e.git.removed)
		}
		wantStatus(t, e.led, id, "stopped")
	})
}

// seedWriterStopRuns adds the done brief and writer runs a NextWriter continue
// reads, with no checkpoint.
func seedWriterStopRuns(t *testing.T, e env, id string) {
	t.Helper()
	addDoneBriefRun(t, e, id)
	if err := e.led.AddEvent(id, "verdict", "brief: gaps of T-1 answered"); err != nil {
		t.Fatal(err)
	}
	runID, err := e.led.StartRun(id, "code-writer", "fake", "model-a", "pane-0", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
}

// TestMergeScopeResolution: a merge task's scope is its resolution set, through
// the gate, the continue gate and the review fix, and a failed resolution read
// stops the task instead of passing an empty set.
func TestMergeScopeResolution(t *testing.T) {
	ctx := context.Background()
	m := mergeIdentity{sha: mergeSHA1, base: mergeBase1}

	t.Run("the resolution set decides the scope, never the changed files", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.changed = func(int) []string { return []string{"docs/upstream.md"} }
		e.git.resolutionFn = func(string, string) ([]string, error) { return []string{"internal/flow/a.go"}, nil }
		g, err := e.deps.verify(ctx, "/wt", "main", "true", "", requiredCheck{}, []string{"internal/flow/"}, nil, m)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		if len(g.off) != 0 || e.git.changes != 0 {
			t.Fatalf("off = %v after %d ChangedFiles calls; want the resolution set only", g.off, e.git.changes)
		}
		if !slices.Equal(e.git.resolutionArgs, [][2]string{{mergeBase1, mergeSHA1}}) {
			t.Fatalf("resolution reads = %v, want the stored pair", e.git.resolutionArgs)
		}
	})

	t.Run("a resolution path outside the scope is caught", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.resolutionFn = func(string, string) ([]string, error) { return []string{"docs/manual.md"}, nil }
		g, err := e.deps.verify(ctx, "/wt", "main", "true", "", requiredCheck{}, []string{"internal/flow/"}, nil, m)
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		if !slices.Equal(g.off, []string{"docs/manual.md"}) {
			t.Fatalf("off = %v, want the out-of-scope resolution path", g.off)
		}
	})

	t.Run("a missing merge or a failed read stops outside", func(t *testing.T) {
		for _, readErr := range []error{
			fmt.Errorf("gitx: no merge found: %w", gitx.ErrNoMergeFound),
			errors.New("git rev-list BASE..MERGE: timed out after 2m0s"),
		} {
			e := mergeEnv(t)
			e.git.resolutionFn = func(string, string) ([]string, error) { return nil, readErr }
			e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "ok", nil }
			w := work{id: "T-1", dir: "/wt", base: "main", testCmd: "true", merge: m}
			_, err := e.deps.gateWork(ctx, w)
			if err == nil || !strings.Contains(err.Error(), "list resolution paths") || !isOutside(err) {
				t.Fatalf("gateWork error = %v, want the outside resolution read failure %v", err, readErr)
			}
		}
	})

	t.Run("an ordinary verify still reads the changed files", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.changed = func(int) []string { return []string{"a.go"} }
		g, err := e.deps.verify(ctx, "/wt", "main", "true", "", requiredCheck{}, []string{"a.go"}, nil, mergeIdentity{})
		if err != nil {
			t.Fatalf("verify: %v", err)
		}
		if e.git.changes != 1 || len(e.git.resolutionArgs) != 0 {
			t.Fatalf("ChangedFiles calls %d, resolution reads %v; want the ordinary read only", e.git.changes, e.git.resolutionArgs)
		}
		if len(g.off) != 0 {
			t.Fatalf("off = %v, want the changed path inside the scope", g.off)
		}
	})

	t.Run("the second gate, the continue gate and the review fix keep the pair", func(t *testing.T) {
		e := mergeEnv(t)
		e.git.resolutionFn = func(string, string) ([]string, error) { return []string{"a.go"}, nil }
		e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "ok", nil }
		st := mergeTaskState(t, e, storedMergeRequest())
		w := work{id: st.id, repo: st.repo, dir: st.dir, base: st.base, branch: st.branch, testCmd: "true", scope: []string{"a.go"}, note: st.noter(e.deps), runs: st.runs, merge: st.req.mergeIdentity()}
		for i := 0; i < 2; i++ {
			if _, err := e.deps.gateWork(ctx, w); err != nil {
				t.Fatalf("gateWork %d: %v", i+1, err)
			}
		}
		if err := st.gateAtContinue(ctx, e.deps, ContinuePlan{Next: NextGate}); err != nil {
			t.Fatalf("gateAtContinue: %v", err)
		}
		s := reviewStep{id: st.id, repo: st.repo, dir: st.dir, base: st.base, branch: st.branch, req: st.req, note: st.noter(e.deps), runs: st.runs}
		if err := e.deps.fixDone(ctx, s, "true", 0, "test failed after the review fix", "out of scope after the review fix"); err != nil {
			t.Fatalf("fixDone: %v", err)
		}
		if len(e.git.resolutionArgs) != 4 {
			t.Fatalf("resolution reads = %v, want four", e.git.resolutionArgs)
		}
		for _, pair := range e.git.resolutionArgs {
			if pair != [2]string{mergeBase1, mergeSHA1} {
				t.Fatalf("resolution pair = %v, want the stored pair", pair)
			}
		}
	})
}

// TestMergeSizeResolution: a merge ticket counts only its resolution map, with
// the exclude globs, the cap and the size answer unchanged, and a failed
// resolution read stops the task outside.
func TestMergeSizeResolution(t *testing.T) {
	ctx := context.Background()

	t.Run("the resolution map is the counted set", func(t *testing.T) {
		e := mergeEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.project.Size.Exclude = []string{"*.md"}
		e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
			return map[string]int{"a.go": 8, "a_test.go": 7, "skip.md": 100}, nil
		}
		st := mergeTaskState(t, e, storedMergeRequest())
		err := st.sizeCheck(ctx, e.deps)
		if err == nil || !strings.Contains(err.Error(), "size: 15 changed lines") {
			t.Fatalf("sizeCheck error = %v, want the 15-line size stop", err)
		}
		if e.git.linesByFileCalls != 0 {
			t.Fatalf("ChangedLinesByFile calls = %d, want none", e.git.linesByFileCalls)
		}
		if !slices.Equal(e.git.resolutionLinesArgs, [][2]string{{mergeBase1, mergeSHA1}}) {
			t.Fatalf("resolution line reads = %v, want the stored pair", e.git.resolutionLinesArgs)
		}
	})

	t.Run("the size answer and the cap decide as before", func(t *testing.T) {
		e := mergeEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
			return map[string]int{"a.go": 15}, nil
		}
		r := storedMergeRequest()
		r.SizeOK = "D-7"
		st := mergeTaskState(t, e, r)
		if err := st.sizeCheck(ctx, e.deps); err != nil {
			t.Fatalf("sizeCheck with the answer: %v", err)
		}
		if lines := eventLines(t, e.led, st.id, "dispatch"); len(lines) != 1 || !strings.Contains(lines[0], "kept by D-7") {
			t.Fatalf("dispatch = %v, want the size answer recorded", lines)
		}
	})

	t.Run("a cap of zero reads nothing", func(t *testing.T) {
		e := mergeEnv(t)
		e.project.Size.MaxChangedLines = 0
		st := mergeTaskState(t, e, storedMergeRequest())
		if err := st.sizeCheck(ctx, e.deps); err != nil {
			t.Fatalf("sizeCheck: %v", err)
		}
		if len(e.git.resolutionLinesArgs) != 0 {
			t.Fatalf("resolution line reads = %v, want none with the cap off", e.git.resolutionLinesArgs)
		}
	})

	t.Run("a failed resolution read stops outside", func(t *testing.T) {
		for _, readErr := range []error{
			fmt.Errorf("git rev-list --merges: %w", gitx.ErrNoMergeFound),
			errors.New("git diff --numstat BASE..MERGE: timed out after 2m0s"),
		} {
			e := mergeEnv(t)
			e.project.Size.MaxChangedLines = 10
			e.git.resolutionLinesFn = func(string, string) (map[string]int, error) { return nil, readErr }
			st := mergeTaskState(t, e, storedMergeRequest())
			err := st.sizeCheck(ctx, e.deps)
			if err == nil || !strings.Contains(err.Error(), "changed-line count failed") {
				t.Fatalf("sizeCheck error = %v, want the read failure %v", err, readErr)
			}
			wantCause(t, e.led, st.id, causeOutside)
		}
	})

	t.Run("an ordinary ticket still counts its changed files", func(t *testing.T) {
		e := newEnv(t)
		e.project.Size.MaxChangedLines = 10
		e.git.linesByFile = map[string]int{"a.go": 5}
		st := mergeTaskState(t, e, sizeOneShot())
		if err := st.sizeCheck(ctx, e.deps); err != nil {
			t.Fatalf("sizeCheck: %v", err)
		}
		if e.git.linesByFileCalls != 1 || len(e.git.resolutionLinesArgs) != 0 {
			t.Fatalf("ChangedLinesByFile calls = %d, resolution reads = %v; want the ordinary count only", e.git.linesByFileCalls, e.git.resolutionLinesArgs)
		}
	})
}

// TestMergeLandBuilt: a merge task runs to its end and lands one merge commit
// on the base: the resolution diffstat is stored, the merge event names the
// landed sha and the worktree goes.
func TestMergeLandBuilt(t *testing.T) {
	e := mergeEnv(t)
	mergeLands(&e)
	e.git.resolutionLinesFn = func(string, string) (map[string]int, error) {
		return map[string]int{"a.go": 3}, nil
	}
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, mergeRequest())
	if err != nil {
		t.Fatalf("Run error = %v, want the merge to land", err)
	}
	wantStatus(t, e.led, id, "done")
	if commits := e.git.mergeSeams().commits; len(commits) != 1 || commits[0].merged != mergeSHA1 {
		t.Fatalf("merge commits = %v, want the one merge of %s", commits, mergeSHA1)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("ordinary landings = %v, want none for a merge", e.git.landed)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != filepath.Join(e.project.WorktreesDir, id) {
		t.Fatalf("removed worktrees = %v, want the landed task worktree once", e.git.removed)
	}
	lines := eventLines(t, e.led, id, "merge")
	if len(lines) != 1 || !strings.Contains(lines[0], "as sha-merge-commit; verified "+mergeBase1) {
		t.Fatalf("merge events = %v, want the landed merge line", lines)
	}
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != " a.go | 3\n 1 paths, 3 lines\n" {
		t.Fatalf("stored diffstat = %q, %v; want the resolution diffstat", task.Diffstat, err)
	}
	if e.git.diffstats != 0 || len(e.git.pkgKinds) != 0 {
		t.Fatalf("diffstats %d, package-line reads %d; want no whole-branch stat for a merge", e.git.diffstats, len(e.git.pkgKinds))
	}
}

// TestNormalFlowStillSquashes: an ordinary request still reads ChangedFiles and
// ChangedLinesByFile and lands with the squash path, and touches no merge read.
func TestNormalFlowStillSquashes(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.git.changed = func(int) []string { return []string{"a.go"} }
	e.git.linesByFile = map[string]int{"a.go": 5}
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, sizeOneShot())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.changes == 0 || e.git.linesByFileCalls != 1 {
		t.Fatalf("ChangedFiles calls %d, ChangedLinesByFile calls %d; want the ordinary reads", e.git.changes, e.git.linesByFileCalls)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want the squash land", e.git.landed)
	}
	if len(e.git.mergeIntos) != 0 || e.git.mergeHeadCalls != 0 || len(e.git.resolutionArgs) != 0 || len(e.git.resolutionLinesArgs) != 0 {
		t.Fatalf("an ordinary run touched the merge surface: %v", e.git.order)
	}
}
