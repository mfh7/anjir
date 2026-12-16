package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// adoptRequest is a merge request that also asks the flow to adopt the main
// checkout's half-finished merge of mergeSHA1.
func adoptRequest() Request {
	r := mergeRequest()
	r.AdoptMerge = true
	return r
}

// storedAdoptRequest is adoptRequest as the flow stores it, with the worktree
// HEAD the merge started from filled in.
func storedAdoptRequest() Request {
	r := adoptRequest()
	r.MergeBase = mergeBase1
	return r
}

// adoptEnv is the run of TestRunAdoptMerge: the merge conflicts in the
// worktree, the main checkout is dirty for the whole run and holds the same
// merge with one unmerged and one changed path, and the writer concludes it
// and lands the merge commit.
func adoptEnv(t *testing.T) env {
	t.Helper()
	e := mergeEnv(t)
	e.git.mergeIntoFn = mergeConflict(e.git)
	mergeLands(&e)
	e.herdr.onRun = mergeConcludedThenReports(e, "resolved")
	e.git.dirty = map[string]bool{e.repo: true}
	e.git.mergeSeams().stateFn = func(string) (unmerged, changed, refused []string, err error) {
		return []string{"conf.txt"}, []string{"res.txt"}, nil, nil
	}
	return e
}

// TestRunAdoptMerge: an adopt request skips the main checkout's clean check,
// replays the merge, carries the main checkout's state into the worktree, and
// aborts the merge in the main checkout before the brief and the writer; the
// two dispatch lines bracket the abort. An adopt request without a merge sha
// is refused before a task exists.
func TestRunAdoptMerge(t *testing.T) {
	ctx := context.Background()

	t.Run("the merge is carried and aborted before the writer", func(t *testing.T) {
		e := adoptEnv(t)
		carriedAtAbort, abortedAtAbort := false, false
		e.git.mergeSeams().onAbort = func() {
			events, err := e.led.Events("T-1")
			if err != nil {
				t.Errorf("events at the abort: %v", err)
				return
			}
			for _, ev := range events {
				if ev.Kind != "dispatch" {
					continue
				}
				if strings.HasPrefix(ev.Line, adoptCarriedPrefix) {
					carriedAtAbort = true
				}
				if strings.HasPrefix(ev.Line, adoptAbortedPrefix) {
					abortedAtAbort = true
				}
			}
		}

		id, err := Run(ctx, e.deps, e.repo, e.project, adoptRequest())
		if err != nil {
			t.Fatalf("Run error = %v, want the adopted merge to land after the writer", err)
		}
		wantStatus(t, e.led, id, "done")
		wantGitOrder(t, e.git, "addWorktree", "head", "mergeInto", "mergeHead", "head", "mergeState", "carryMergePaths", "sameFiles", "mergeState", "abortMerge")

		m := e.git.mergeSeams()
		if !slices.Equal(m.stateRepos, []string{e.repo, e.repo}) {
			t.Fatalf("MergeState repos = %v, want the main checkout read before the carry and again before the abort", m.stateRepos)
		}
		wantSame(t, m, e.repo, e.git.worktrees[0], []string{"conf.txt", "res.txt"})
		if len(m.carries) != 1 {
			t.Fatalf("carries = %v, want one", m.carries)
		}
		c := m.carries[0]
		if c.repo != e.repo || c.dir != e.git.worktrees[0] || c.base != mergeBase1 ||
			!slices.Equal(c.unmerged, []string{"conf.txt"}) || !slices.Equal(c.changed, []string{"res.txt"}) {
			t.Fatalf("carry = %+v, want repo %s, dir %s, base %s, conf.txt unmerged and res.txt changed",
				c, e.repo, e.git.worktrees[0], mergeBase1)
		}
		if !slices.Equal(m.aborts, []string{e.repo}) {
			t.Fatalf("aborts = %v, want the main checkout once", m.aborts)
		}
		if !carriedAtAbort || abortedAtAbort {
			t.Fatalf("at the abort: carried %v, aborted %v; want the carried line and no abort line yet", carriedAtAbort, abortedAtAbort)
		}
		if slices.Contains(e.git.cleanDirs, e.repo) {
			t.Fatalf("Clean calls = %v, want none on the main checkout", e.git.cleanDirs)
		}

		lines := eventLines(t, e.led, id, "dispatch")
		carriedIdx, abortedIdx := -1, -1
		for i, line := range lines {
			if line == fmt.Sprintf("adopt: carried from %s: 1 unmerged, 1 changed: conf.txt, res.txt", e.repo) {
				carriedIdx = i
			}
			if line == fmt.Sprintf("adopt: aborted the merge in %s; the main checkout is clean", e.repo) {
				abortedIdx = i
			}
		}
		if carriedIdx < 0 || abortedIdx < 0 || abortedIdx <= carriedIdx {
			t.Fatalf("dispatch lines = %v, want the carried line before the abort line", lines)
		}

		request, _, ok, err := e.led.TaskRequest(id)
		if err != nil || !ok {
			t.Fatalf("stored request = %q, %v, %v; want one", request, ok, err)
		}
		if request != mustJSON(t, storedAdoptRequest()) {
			t.Fatalf("stored request = %q, want AdoptMerge true beside the two shas", request)
		}
		if value, ok, err := e.led.Setting(adoptLockKey); ok || err != nil {
			t.Fatalf("adopt lock setting = %q, %v, %v; want it released", value, ok, err)
		}
	})

	t.Run("adopt without a merge sha", func(t *testing.T) {
		e := mergeEnv(t)
		r := sizeOneShot()
		r.AdoptMerge = true
		id, err := Run(ctx, e.deps, e.repo, e.project, r)
		if err == nil || !strings.Contains(err.Error(), "flow: adopt needs a merge sha; AdoptMerge is set only beside MergeSHA") {
			t.Fatalf("Run error = %v, want the validateMerge refusal", err)
		}
		if id != "" {
			t.Fatalf("Run id = %q, want no task", id)
		}
		if tasks, err := e.led.Tasks(); err != nil || len(tasks) != 0 {
			t.Fatalf("tasks = %v, %v; want none before the refusal", tasks, err)
		}
		if len(e.git.worktrees) != 0 {
			t.Fatalf("worktrees = %v, want none", e.git.worktrees)
		}
	})
}

// recheckState answers conf.txt unmerged and res.txt changed on the first
// MergeState call of e, runs first there when set, and answers either the same
// lists or second on every later call. It lets a case tell the step 4 read from
// the fence's re-check.
func recheckState(e *env, first func(), second func() (unmerged, changed, refused []string, err error)) {
	calls := 0
	e.git.mergeSeams().stateFn = func(string) (unmerged, changed, refused []string, err error) {
		calls++
		if calls == 1 {
			if first != nil {
				first()
			}
			return []string{"conf.txt"}, []string{"res.txt"}, nil, nil
		}
		if second == nil {
			return []string{"conf.txt"}, []string{"res.txt"}, nil, nil
		}
		return second()
	}
}

// wantSame fails the test unless the fake saw exactly one SameFiles call with
// these arguments.
func wantSame(t *testing.T, m *fakeMergeState, repo, dir string, paths []string) {
	t.Helper()
	if len(m.sameCalls) != 1 {
		t.Fatalf("SameFiles calls = %v, want one", m.sameCalls)
	}
	s := m.sameCalls[0]
	if s.repo != repo || s.dir != dir || !slices.Equal(s.paths, paths) {
		t.Fatalf("SameFiles call = %+v, want repo %s, dir %s and paths %v", s, repo, dir, paths)
	}
}

// TestChangedSinceCarry pins the set comparison of the fence's re-check: the
// same entries in another order do not differ, a path that moved from unmerged
// to changed is named once, and a refused entry comes first.
func TestChangedSinceCarry(t *testing.T) {
	if got := changedSinceCarry([]string{"b", "a"}, []string{"c"}, []string{"a", "b"}, []string{"c"}, nil); got != nil {
		t.Fatalf("changedSinceCarry of another order = %q, want nil", got)
	}
	got := changedSinceCarry([]string{"conf.txt"}, []string{"res.txt"}, nil, []string{"res.txt", "conf.txt"}, []string{" M extra.txt"})
	if want := []string{" M extra.txt", "conf.txt"}; !slices.Equal(got, want) {
		t.Fatalf("changedSinceCarry of a moved path = %q, want %q", got, want)
	}
}

// TestAdoptMergeStops: each stop of the adopt stops the task outside with its
// own error, launches no writer, keeps the carried state in the worktree and
// touches the main checkout only from AbortMerge on. Every case but another
// adopter and a lost lock releases the adopt lock.
func TestAdoptMergeStops(t *testing.T) {
	const other = "3333333333333333333333333333333333333333"
	refused25 := make([]string, 25)
	for i := range refused25 {
		refused25[i] = fmt.Sprintf(" M f%02d.txt", i)
	}
	cases := []struct {
		name string
		// mutate changes the run of TestRunAdoptMerge and returns the context
		// the run uses.
		mutate func(t *testing.T, e *env) context.Context
		// want are the substrings the returned error must hold; absent are
		// the ones it must not hold.
		want   []string
		absent []string
		// status is the task status after the stop; empty skips the check.
		status string
		// stateReads, carries and aborts are the wanted call counts; sameCalls is
		// the wanted number of SameFiles calls of the fence.
		stateReads int
		carries    int
		aborts     int
		sameCalls  int
		// lockHeld is the holder of the adopt lock after the stop; empty means
		// the lock is released.
		lockHeld string
		// noCarriedEvent wants no carried dispatch line, and noAbortedEvent no
		// abort dispatch line.
		noCarriedEvent bool
		noAbortedEvent bool
	}{
		{
			name: "another adopter",
			mutate: func(t *testing.T, e *env) context.Context {
				ok, err := e.led.Claim(adoptLockKey, "T-9", time.Hour)
				if err != nil || !ok {
					t.Fatalf("seed the adopt lock = %v, %v; want held", ok, err)
				}
				return context.Background()
			},
			want:     []string{"another adopt of the main checkout runs (T-9)", "this run wrote nothing in the main checkout"},
			status:   "stopped",
			lockHeld: "T-9",
		},
		{
			name: "MERGE_HEAD moved",
			mutate: func(t *testing.T, e *env) context.Context {
				inner := e.git.mergeIntoFn
				e.git.mergeIntoFn = func(rev string) error {
					if err := inner(rev); err != nil {
						return err
					}
					e.git.mergeHeadFn = func() (string, bool, error) { return strings.Repeat("4", 40), true, nil }
					return nil
				}
				return context.Background()
			},
			want:           []string{"no longer holds MERGE_HEAD", "this run wrote nothing in the main checkout"},
			status:         "stopped",
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "not on the base branch",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.branch = "dev"
				return context.Background()
			},
			want:           []string{"is not on main at " + mergeBase1, "wrote nothing in the main checkout"},
			status:         "stopped",
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "base moved",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.headFn = func(n int) string {
					if n == 1 {
						return mergeBase1
					}
					return other
				}
				return context.Background()
			},
			want:           []string{"is not on main at " + mergeBase1, "wrote nothing in the main checkout"},
			status:         "stopped",
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "refused entries",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().stateFn = func(string) (unmerged, changed, refused []string, err error) {
					return nil, nil, []string{" M a.txt"}, nil
				}
				return context.Background()
			},
			want:           []string{" M a.txt", "stage or revert", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     1,
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "refused list uncapped",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().stateFn = func(string) (unmerged, changed, refused []string, err error) {
					return nil, nil, refused25, nil
				}
				return context.Background()
			},
			want:           []string{" M f24.txt", "stage or revert", "wrote nothing in the main checkout"},
			absent:         []string{"and 5 more"},
			status:         "stopped",
			stateReads:     1,
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "state read error",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().stateFn = func(string) (unmerged, changed, refused []string, err error) {
					return nil, nil, nil, errors.New("git status: timed out after 2m0s")
				}
				return context.Background()
			},
			want:           []string{"read the merge state of", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     1,
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "carry error",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().carryErr = errors.New("carry conf.txt: disk full")
				return context.Background()
			},
			want:           []string{"carry the merge paths into", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     1,
			carries:        1,
			noCarriedEvent: true,
			noAbortedEvent: true,
		},
		{
			name: "changed since the carry: new staged path",
			mutate: func(t *testing.T, e *env) context.Context {
				recheckState(e, nil, func() (unmerged, changed, refused []string, err error) {
					return []string{"conf.txt"}, []string{"res.txt", "new.txt"}, nil, nil
				})
				return context.Background()
			},
			want:           []string{"changed since the carry: new.txt", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     2,
			carries:        1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
		{
			name: "changed since the carry: refused entry",
			mutate: func(t *testing.T, e *env) context.Context {
				recheckState(e, nil, func() (unmerged, changed, refused []string, err error) {
					return []string{"conf.txt"}, []string{"res.txt"}, []string{" M extra.txt"}, nil
				})
				return context.Background()
			},
			want:           []string{"changed since the carry:  M extra.txt", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     2,
			carries:        1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
		{
			name: "changed since the carry: bytes differ",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().sameFn = func(repo, dir string, paths []string) ([]string, error) {
					return []string{"res.txt"}, nil
				}
				return context.Background()
			},
			want:           []string{"changed since the carry: res.txt", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     1,
			carries:        1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
		{
			name: "recheck read error",
			mutate: func(t *testing.T, e *env) context.Context {
				recheckState(e, nil, func() (unmerged, changed, refused []string, err error) {
					return nil, nil, nil, errors.New("recheck failed")
				})
				return context.Background()
			},
			want:           []string{"read the merge state of", "before the abort: recheck failed", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     2,
			carries:        1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
		{
			name: "recheck compare error",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().sameFn = func(repo, dir string, paths []string) ([]string, error) {
					return nil, errors.New("compare failed")
				}
				return context.Background()
			},
			want:           []string{"compare the carried paths with", "before the abort: compare failed", "wrote nothing in the main checkout"},
			status:         "stopped",
			stateReads:     1,
			carries:        1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
		{
			name: "lock lost",
			mutate: func(t *testing.T, e *env) context.Context {
				recheckState(e, func() {
					if _, err := e.led.ReleaseClaim(adoptLockKey, "T-1"); err != nil {
						t.Errorf("release the adopt lock: %v", err)
					}
					if ok, err := e.led.Claim(adoptLockKey, "T-9", time.Hour); err != nil || !ok {
						t.Errorf("claim the adopt lock for T-9 = %v, %v", ok, err)
					}
				}, nil)
				return context.Background()
			},
			want:       []string{"the adopt lock is no longer held by T-1 (now T-9)", "wrote nothing in the main checkout"},
			status:     "stopped",
			stateReads: 2,
			carries:    1,
			sameCalls:  1,
			lockHeld:   "T-9",
		},
		{
			name: "deadline passed",
			mutate: func(t *testing.T, e *env) context.Context {
				fixed := time.Now()
				ttl := e.deps.landLockTTL()
				var passed atomic.Bool
				e.deps.Now = func() time.Time {
					if passed.Load() {
						return fixed.Add(ttl + time.Second)
					}
					return fixed
				}
				recheckState(e, func() { passed.Store(true) }, nil)
				return context.Background()
			},
			want:       []string{"deadline passed before the abort", "wrote nothing in the main checkout"},
			status:     "stopped",
			stateReads: 2,
			carries:    1,
			sameCalls:  1,
		},
		{
			name: "cancelled",
			mutate: func(t *testing.T, e *env) context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				t.Cleanup(cancel)
				recheckState(e, cancel, nil)
				return ctx
			},
			want:       []string{"cancelled before the abort", "wrote nothing in the main checkout"},
			status:     "stopped",
			stateReads: 2,
			carries:    1,
			sameCalls:  1,
		},
		{
			name: "abort error",
			mutate: func(t *testing.T, e *env) context.Context {
				e.git.mergeSeams().abortErr = errors.New("abort the merge: exit status 128: not uptodate")
				return context.Background()
			},
			want:           []string{"holds the merge and the carried paths", "anjir2 run --merge " + mergeSHA1, "not uptodate"},
			status:         "stopped",
			stateReads:     2,
			carries:        1,
			aborts:         1,
			sameCalls:      1,
			noAbortedEvent: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := adoptEnv(t)
			ctx := tc.mutate(t, &e)
			_, err := Run(ctx, e.deps, e.repo, e.project, adoptRequest())
			if err == nil {
				t.Fatal("Run error = nil, want the adopt stop")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("Run error = %v, want one containing %q", err, want)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(err.Error(), absent) {
					t.Fatalf("Run error = %v, want none containing %q", err, absent)
				}
			}
			if tc.name == "not on the base branch" || tc.name == "base moved" {
				if !strings.Contains(err.Error(), "the main checkout "+e.repo+" is not on main at "+mergeBase1) {
					t.Fatalf("Run error = %v, want the base-check line naming %s, main and %s", err, e.repo, mergeBase1)
				}
			}
			if tc.name == "abort error" {
				if !strings.Contains(err.Error(), e.git.worktrees[0]) {
					t.Fatalf("Run error = %v, want the worktree %s named", err, e.git.worktrees[0])
				}
			}
			if strings.HasPrefix(tc.name, "changed since the carry") {
				if !strings.Contains(err.Error(), "the main checkout "+e.repo+" changed since the carry:") {
					t.Fatalf("Run error = %v, want the changed-since-carry line naming %s", err, e.repo)
				}
			}
			if e.herdr.panes != 0 {
				t.Fatalf("panes = %d, want no writer", e.herdr.panes)
			}
			if tc.status != "" {
				wantStatus(t, e.led, "T-1", tc.status)
			}
			m := e.git.mergeSeams()
			if len(m.stateRepos) != tc.stateReads {
				t.Fatalf("MergeState calls = %d, want %d", len(m.stateRepos), tc.stateReads)
			}
			if len(m.sameCalls) != tc.sameCalls {
				t.Fatalf("SameFiles calls = %d, want %d", len(m.sameCalls), tc.sameCalls)
			}
			if tc.sameCalls > 0 {
				wantSame(t, m, e.repo, e.git.worktrees[0], []string{"conf.txt", "res.txt"})
			}
			if len(m.carries) != tc.carries {
				t.Fatalf("CarryMergePaths calls = %d, want %d", len(m.carries), tc.carries)
			}
			if len(m.aborts) != tc.aborts {
				t.Fatalf("AbortMerge calls = %d, want %d", len(m.aborts), tc.aborts)
			}
			lines := eventLines(t, e.led, "T-1", "dispatch")
			hasCarried, hasAborted := false, false
			for _, line := range lines {
				if strings.HasPrefix(line, adoptCarriedPrefix) {
					hasCarried = true
				}
				if strings.HasPrefix(line, adoptAbortedPrefix) {
					hasAborted = true
				}
			}
			if tc.noCarriedEvent && hasCarried {
				t.Fatalf("dispatch lines = %v, want no carried line", lines)
			}
			if tc.noAbortedEvent && hasAborted {
				t.Fatalf("dispatch lines = %v, want no abort line", lines)
			}
			value, ok, err := e.led.Setting(adoptLockKey)
			if tc.lockHeld == "" {
				if ok || err != nil {
					t.Fatalf("adopt lock setting = %q, %v, %v; want it released", value, ok, err)
				}
				return
			}
			if !ok || err != nil || e.deps.landHolder(adoptLockKey) != tc.lockHeld {
				t.Fatalf("adopt lock setting = %q, %v, %v; want it held by %s", value, ok, err, tc.lockHeld)
			}
		})
	}
}

// TestAdoptMergeRecovery: an adopted task whose ledger holds no abort line is
// refused by resume and continue with the rerun line before any plan, claim or
// pane, because the main checkout may still be mid-merge; with the abort line
// the task resumes or continues as an ordinary merge task.
func TestAdoptMergeRecovery(t *testing.T) {
	ctx := context.Background()

	t.Run("resume before the abort", func(t *testing.T) {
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
		if err := e.led.SetTaskRequest(id, mustJSON(t, storedAdoptRequest()), dir); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetClientPID(id, 100); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		_, err = Resume(ctx, e.deps, e.repo, e.project, id)
		if err == nil || !strings.HasPrefix(err.Error(), resumeRefused) ||
			!strings.Contains(err.Error(), "records no abort") ||
			!strings.Contains(err.Error(), "anjir2 run --merge "+mergeSHA1) {
			t.Fatalf("Resume error = %v, want the adopt pending refusal with the rerun line", err)
		}
		if strings.Contains(err.Error(), "no running run") {
			t.Fatalf("Resume error = %v, want the adopt refusal before the plan", err)
		}
		if pid, _, err := e.led.ClientPID(id); err != nil || pid != 100 {
			t.Fatalf("client pid = %d, %v; want it unchanged at 100", pid, err)
		}
		m := e.git.mergeSeams()
		if e.herdr.panes != 0 || len(e.git.mergeIntos) != 0 || len(m.carries) != 0 || len(m.aborts) != 0 {
			t.Fatalf("panes %d, merges %v, carries %v, aborts %v; want nothing launched or adopted",
				e.herdr.panes, e.git.mergeIntos, m.carries, m.aborts)
		}
	})

	t.Run("resume after the abort", func(t *testing.T) {
		e := resumeEnv(t)
		deadClient(&e)
		e.git.headAnswer = mergeBase1
		e.deps.PID = func() int { return 4242 }
		id, err := e.led.NewTask("Merge me", TierOneShot, "t/1-merge-me")
		if err != nil {
			t.Fatal(err)
		}
		dir := resumeDir(e)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetTaskRequest(id, mustJSON(t, storedAdoptRequest()), dir); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetClientPID(id, 100); err != nil {
			t.Fatal(err)
		}
		if err := e.led.AddEvent(id, "dispatch", fmt.Sprintf("adopt: aborted the merge in %s; the main checkout is clean", e.repo)); err != nil {
			t.Fatal(err)
		}
		if _, err := e.led.StartRun(id, seatWriter, "fake", "model-a", "pane-1", "Sule"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		// The adopted writer files no report, so the wait runs out; the point is
		// that the resume reattached without replaying or aborting anything.
		e.deps.WorkerTimeout = 50 * time.Millisecond
		if _, err := Resume(ctx, e.deps, e.repo, e.project, id); err == nil || !strings.Contains(err.Error(), "worker timeout") {
			t.Fatalf("Resume error = %v, want the worker timeout after the reattach", err)
		}
		lines := eventLines(t, e.led, id, "dispatch")
		reattached := false
		for _, line := range lines {
			if strings.HasPrefix(line, "resume: reattached to the writer") {
				reattached = true
			}
		}
		if !reattached {
			t.Fatalf("dispatch lines = %v, want the reattach line", lines)
		}
		if pid, _, err := e.led.ClientPID(id); err != nil || pid != 4242 {
			t.Fatalf("client pid = %d, %v; want the resumed 4242", pid, err)
		}
		m := e.git.mergeSeams()
		if len(e.git.mergeIntos) != 0 || len(m.aborts) != 0 || len(m.carries) != 0 {
			t.Fatalf("merges %v, aborts %v, carries %v; want no replay and no abort", e.git.mergeIntos, m.aborts, m.carries)
		}
	})

	t.Run("continue before the abort", func(t *testing.T) {
		e := mergeEnv(t)
		id, dir := seedStopped(t, e, storedAdoptRequest())
		e.git.dirty = map[string]bool{dir: true}
		before, _, err := e.led.ClientPID(id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Continue(ctx, e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.HasPrefix(err.Error(), continueRefused) ||
			!strings.Contains(err.Error(), "records no abort") {
			t.Fatalf("Continue error = %v, want the adopt pending refusal", err)
		}
		if strings.Contains(err.Error(), "is not clean") {
			t.Fatalf("Continue error = %v, want the adopt refusal before the clean check", err)
		}
		if after, _, err := e.led.ClientPID(id); err != nil || after != before {
			t.Fatalf("client pid = %d, %v; want it unchanged at %d", after, err, before)
		}
		m := e.git.mergeSeams()
		if e.herdr.panes != 0 || len(e.git.mergeIntos) != 0 || len(m.carries) != 0 || len(m.aborts) != 0 {
			t.Fatalf("panes %d, merges %v, carries %v, aborts %v; want nothing launched or adopted",
				e.herdr.panes, e.git.mergeIntos, m.carries, m.aborts)
		}
	})
}
