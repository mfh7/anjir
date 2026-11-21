package flow

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestMergeTestAtReturnsTheGate: mergeTestAt adds the land worktree at the
// given base, squashes the verified sha into it, runs the tests there and
// returns the tree with the gate, while it writes no test line, no cause and
// no escalate, and its cleanup removes the land worktree.
func TestMergeTestAtReturnsTheGate(t *testing.T) {
	cases := map[string]struct {
		red bool
	}{
		"green": {},
		"red":   {red: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			r := &landRunner{onCall: func(dir string) error {
				if tc.red && strings.HasSuffix(dir, ".land") {
					return errors.New("exit 1")
				}
				return nil
			}}
			e.deps.TestRunner = r.run

			id, err := e.led.NewTask("Fix x", TierOneShot, "")
			if err != nil {
				t.Fatal(err)
			}
			st := &taskState{
				id:     id,
				repo:   e.repo,
				base:   "main",
				branch: "t/1-fix-x",
				dir:    filepath.Join(t.TempDir(), "wt"),
				req:    Request{Title: "Fix x", Harness: "fake"},
				p:      e.project,
				runs:   newRunBook(e.led),
			}

			tree, g, cleanup, err := st.mergeTestAt(context.Background(), e.deps, st.noter(e.deps), "sha-verified", "sha-base")
			if err != nil {
				t.Fatalf("mergeTestAt: %v", err)
			}
			if cleanup == nil {
				t.Fatal("cleanup is nil")
			}
			landDir := st.dir + ".land"
			if tree != "tree-merge" {
				t.Fatalf("tree = %q, want tree-merge", tree)
			}
			if got := e.git.landAdds; !slices.Equal(got, []string{landDir}) {
				t.Fatalf("land worktrees = %v, want %s", got, landDir)
			}
			if got := e.git.landAddRevs; !slices.Equal(got, []string{"sha-base"}) {
				t.Fatalf("land worktree revs = %v, want sha-base", got)
			}
			if got := e.git.squashes; !slices.Equal(got, []string{landDir}) {
				t.Fatalf("squashes = %v, want %s", got, landDir)
			}
			if got := e.git.squashRevs; !slices.Equal(got, []string{"sha-verified"}) {
				t.Fatalf("squash revs = %v, want sha-verified", got)
			}
			if !slices.Contains(r.dirs, landDir) {
				t.Fatalf("test runs = %v, want one in %s", r.dirs, landDir)
			}
			if tc.red != (g.testErr != nil) {
				t.Fatalf("gate testErr = %v, want red = %v", g.testErr, tc.red)
			}
			for _, kind := range []string{"test", "cause", "escalate"} {
				if lines := eventLines(t, e.led, id, kind); len(lines) != 0 {
					t.Fatalf("%s events = %v, want none", kind, lines)
				}
			}
			wantStatus(t, e.led, id, "open")
			if got := e.git.landRemoved; !slices.Equal(got, []string{landDir}) {
				t.Fatalf("removed land worktrees = %v before cleanup, want only the leftover %s", got, landDir)
			}
			cleanup()
			if got := e.git.landRemoved; !slices.Equal(got, []string{landDir, landDir}) {
				t.Fatalf("removed land worktrees = %v after cleanup, want the leftover and the removal", got)
			}
		})
	}
}

// TestLandAddWorktreeFailureStops: a land worktree that cannot be added stops
// outside with today's reason, removes no land worktree and lands nothing.
func TestLandAddWorktreeFailureStops(t *testing.T) {
	e := newEnv(t)
	movedBase(&e)
	e.git.landAddErr = errors.New("worktree add failed")
	r := &landRunner{}
	e.deps.TestRunner = r.run

	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "add the land worktree: worktree add failed") {
		t.Fatalf("Run error = %v, want the land worktree stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)
	lines := eventLines(t, e.led, id, "escalate")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "add the land worktree: ") {
		t.Fatalf("escalate events = %v, want the land worktree reason", lines)
	}
	landDir := e.git.worktrees[0] + ".land"
	if got := e.git.landRemoved; !slices.Equal(got, []string{landDir}) {
		t.Fatalf("removed land worktrees = %v, want only the leftover %s", got, landDir)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(r.dirs) != 1 {
		t.Fatalf("test runs = %v, want only the gate", r.dirs)
	}
}
