package flow

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// runBriefChanged runs a brief round whose reviewer answers text. With
// dirtyStart the round starts from the carried merge and the reviewer changes
// a.txt; otherwise the start is clean and the worktree is dirty once the
// reviewer has run.
func runBriefChanged(t *testing.T, text string, dirtyStart bool) (string, error, env) {
	t.Helper()
	// The flow must not touch the real home or Claude config: temp dirs only.
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	withOther(&e)
	e.git.dirty = map[string]bool{}
	if dirtyStart {
		start := carried()
		e.deps.Git = &stateGit{fakeGit: e.git, states: []gitx.WorktreeState{start, edited(start, "a.txt", gitx.PathState{XY: "M ", Disk: "file a2"})}}
	}
	worker := e.workerReports("did the thing")
	reviewer := routeRuns(e, worker, text)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			e.git.dirty[dir] = true // the reviewer wrote a file
		}
		reviewer(dir, argv)
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	return id, err, e
}

// A brief round that stops on the read-only check still records its blocking
// verdict, so --brief-fixed can answer the task, and the stop reason stays the
// read-only text.
func TestBriefReadOnlyStopKeepsBlockingVerdict(t *testing.T) {
	for _, tc := range []struct {
		name       string
		dirtyStart bool
	}{
		{"dirty start", true},
		{"clean start", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id, err, e := runBriefChanged(t, blockVerdict, tc.dirtyStart)
			if err == nil {
				t.Fatal("err = nil, want the read-only stop")
			}
			for _, want := range []string{
				"the worktree changed after the report (",
				"; the flow cannot tell the writer from the reviewer, and a review must be read-only",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %q, want it to contain %q", err, want)
				}
			}
			wantStatus(t, e.led, id, "stopped")
			if got := eventLines(t, e.led, id, "verdict"); !slices.Equal(got, []string{"brief: blocking: parse drops the last byte"}) {
				t.Fatalf("verdict events = %q, want the blocking brief line", got)
			}
			escalate := eventLines(t, e.led, id, "escalate")
			if len(escalate) != 1 || !strings.HasPrefix(escalate[0], "the worktree changed after the report (") {
				t.Fatalf("escalate events = %q, want one line of the read-only stop", escalate)
			}
		})
	}
}

// An OK brief verdict on the read-only stop is not recorded: the round must run
// again.
func TestBriefReadOnlyStopOKRecordsNothing(t *testing.T) {
	id, err, e := runBriefChanged(t, okVerdict, true)
	if err == nil {
		t.Fatal("err = nil, want the read-only stop")
	}
	if !strings.Contains(err.Error(), "the worktree changed after the report (a.txt)") {
		t.Fatalf("err = %q, want the changed path named", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 0 {
		t.Fatalf("verdict events = %q, want none for an OK report", got)
	}
}

// A code review that changes the worktree records no verdict on the stop: only
// the brief round keeps its blocking verdict there.
func TestReviewReadOnlyStopNonBriefRecordsNothing(t *testing.T) {
	// The flow must not touch the real home or Claude config: temp dirs only.
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	withOther(&e)
	e.git.dirty = map[string]bool{}
	worker := e.workerReports("did the thing")
	reviewer := routeRuns(e, worker, blockVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			e.git.dirty[dir] = true // the reviewer wrote a file
		}
		reviewer(dir, argv)
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("err = nil, want the read-only stop")
	}
	if !strings.Contains(err.Error(), "the worktree changed after the report") {
		t.Fatalf("err = %q, want the read-only stop text", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 0 {
		t.Fatalf("verdict events = %q, want none for a code review", got)
	}
}
