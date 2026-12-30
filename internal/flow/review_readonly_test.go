package flow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// ReadWorktreeState answers the zero state, which is clean: every existing test
// keeps the Clean check of a clean start.
func (g *fakeGit) ReadWorktreeState(string) (gitx.WorktreeState, error) {
	return gitx.WorktreeState{}, nil
}

// stateGit answers ReadWorktreeState from a list: its n-th call answers
// states[n-1], the last state after that, or err, and counts the calls.
type stateGit struct {
	*fakeGit
	states []gitx.WorktreeState
	err    error
	calls  int
}

func (g *stateGit) ReadWorktreeState(string) (gitx.WorktreeState, error) {
	g.calls++
	if g.err != nil {
		return gitx.WorktreeState{}, g.err
	}
	if len(g.states) == 0 {
		return gitx.WorktreeState{}, nil
	}
	if g.calls < len(g.states) {
		return g.states[g.calls-1], nil
	}
	return g.states[len(g.states)-1], nil
}

// carried is the worktree of a merge task before its review round: the staged
// merge paths and the unmerged conflict path CarryMergePaths writes, and the
// MERGE_HEAD MergeInto leaves.
func carried() gitx.WorktreeState {
	return gitx.WorktreeState{
		Paths: map[string]gitx.PathState{
			"a.txt": {XY: "M ", Disk: "file aa"},
			"c.txt": {XY: "UU", Disk: "file cc"},
		},
		MergeHead:    "abc\n",
		HasMergeHead: true,
	}
}

// edited copies a state with one path replaced, or added when it was not
// listed; the two states share no map.
func edited(s gitx.WorktreeState, path string, st gitx.PathState) gitx.WorktreeState {
	paths := make(map[string]gitx.PathState, len(s.Paths)+1)
	for k, v := range s.Paths {
		paths[k] = v
	}
	paths[path] = st
	return gitx.WorktreeState{Paths: paths, MergeHead: s.MergeHead, HasMergeHead: s.HasMergeHead}
}

// runBriefFromState runs a brief round on a dirty worktree: ReadWorktreeState
// answers states in order, and the reviewer says VERDICT: OK without writing.
func runBriefFromState(t *testing.T, states ...gitx.WorktreeState) (string, error, env, *stateGit) {
	t.Helper()
	// The flow must not touch the real home or Claude config: temp dirs only.
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	withOther(&e)
	sg := &stateGit{fakeGit: e.git, states: states}
	e.deps.Git = sg
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	return id, err, e, sg
}

// wantChangedStop checks the changed-after-the-report stop, naming exactly
// wantPaths as what changed, and that the task stopped with no verdict.
func wantChangedStop(t *testing.T, e env, id string, err error, wantPaths ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("err = nil, want the worktree stop")
	}
	want := "the worktree changed after the report (" + strings.Join(wantPaths, ", ") + ")" + changedRest
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 0 {
		t.Fatalf("verdict events = %q, want none", got)
	}
}

// A merge task's worktree is dirty when its round starts; a reviewer that
// writes nothing leaves it as it found it, so the round passes.
func TestReviewReadOnlyDirtyStartUnchangedPasses(t *testing.T) {
	start := carried()
	id, err, e, sg := runBriefFromState(t, start, start)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: OK" {
		t.Fatalf("verdict events = %q, want one brief: OK", got)
	}
	if sg.calls != 2 {
		t.Fatalf("ReadWorktreeState calls = %d, want the round start and the check", sg.calls)
	}
	if len(e.git.worktrees) != 1 {
		t.Fatalf("worktrees = %v, want one task worktree", e.git.worktrees)
	}
	if slices.Contains(e.git.cleanDirs, e.git.worktrees[0]) {
		t.Fatalf("Clean called on the dirty task worktree %s, want the state compare", e.git.worktrees[0])
	}
}

// A carried file whose content changed stops the round, and the stop names that
// one path only.
func TestReviewReadOnlyChangedCarriedFileStops(t *testing.T) {
	start := carried()
	after := edited(start, "a.txt", gitx.PathState{XY: "M ", Disk: "file a2"})
	id, err, e, _ := runBriefFromState(t, start, after)
	wantChangedStop(t, e, id, err, "a.txt")
}

// A new untracked file stops the round and is the only path named.
func TestReviewReadOnlyNewFileStops(t *testing.T) {
	start := carried()
	after := edited(start, "new.txt", gitx.PathState{XY: "??", Disk: "file nn"})
	id, err, e, _ := runBriefFromState(t, start, after)
	wantChangedStop(t, e, id, err, "new.txt")
}

// A conflict resolved without a byte changing on disk still moves a status
// column, which is enough to stop the round.
func TestReviewReadOnlyResolvedConflictStops(t *testing.T) {
	start := carried()
	after := edited(start, "c.txt", gitx.PathState{XY: "M ", Disk: "file cc"})
	id, err, e, _ := runBriefFromState(t, start, after)
	wantChangedStop(t, e, id, err, "c.txt")
}

// A clean start keeps today's check and today's stop text, byte for byte.
func TestReviewReadOnlyCleanStartKeepsText(t *testing.T) {
	_, err, _ := runReviewDirtyAfterOK(t, []string{"a.go", "b.go"}, nil)
	if err == nil {
		t.Fatal("err = nil, want the worktree stop")
	}
	want := "the worktree changed after the report (a.go, b.go)" + changedRest
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
}

// A start state that cannot be read stops the round before any pane opens.
func TestReviewReadOnlyStartReadErrorStops(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	withOther(&e)
	e.deps.Git = &stateGit{fakeGit: e.git, err: errors.New("git status failed")}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err == nil {
		t.Fatal("err = nil, want the start-read stop")
	}
	if !strings.Contains(err.Error(), "check the worktree before the review: git status failed") {
		t.Fatalf("err = %q, want it to contain the start-read prefix and the read's error", err)
	}
	if !isOutside(err) {
		t.Fatalf("err = %v, want an outside cause", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 0 {
		t.Fatalf("panes = %d, want no reviewer pane before the start read", e.herdr.panes)
	}
}

// The round's start is one snapshot for every lane: a lane that blocks leaves
// no writes behind as the next lane's baseline, so a file the blocked lane
// wrote is still named.
func TestReviewReadOnlyBaselineSpansLanes(t *testing.T) {
	e := blockEnv(t, &blockLanes{blocked: map[string]bool{"alpha": true}})
	start := carried()
	sg := &stateGit{fakeGit: e.git, states: []gitx.WorktreeState{start, edited(start, "left.txt", gitx.PathState{XY: "??", Disk: "file ll"})}}
	e.deps.Git = sg
	r := briefReq()
	r.BriefReviewer = laneA
	r.BriefAlts = []Lane{laneB}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	wantChangedStop(t, e, id, err, "left.txt")
	if sg.calls != 2 {
		t.Fatalf("ReadWorktreeState calls = %d, want the round start and beta's check", sg.calls)
	}
}

// changedPaths names what differs between two states, MERGE_HEAD last, and
// names nothing for a state against itself.
func TestReviewReadOnlyChangedPaths(t *testing.T) {
	start := edited(carried(), "r.txt", gitx.PathState{XY: "R ", From: "o.txt", Disk: "file rr"})
	after := gitx.WorktreeState{Paths: map[string]gitx.PathState{
		"a.txt": {XY: "M ", Disk: "file aa"},
		"r.txt": {XY: "R ", From: "other.txt", Disk: "file rr"},
		"b.txt": {XY: " D", Disk: "missing"},
	}}
	want := []string{"b.txt", "c.txt", "r.txt", "MERGE_HEAD"}
	if got := changedPaths(start, after); !slices.Equal(got, want) {
		t.Fatalf("changedPaths = %v, want %v", got, want)
	}
	if got := changedPaths(start, start); len(got) != 0 {
		t.Fatalf("changedPaths of a state against itself = %v, want none", got)
	}
}
