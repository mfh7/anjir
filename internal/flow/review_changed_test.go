package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// dirtyAfterReview answers DirtyFiles for the worktree only. The main-checkout
// guard asks about the repository and stays clean, so the paths reach only the
// review's own question.
type dirtyAfterReview struct {
	*fakeGit
	repo  string
	files []string
	err   error
}

func (g *dirtyAfterReview) DirtyFiles(dir string) ([]string, error) {
	if dir == g.repo {
		return g.fakeGit.DirtyFiles(dir)
	}
	if g.err != nil {
		return nil, g.err
	}
	return g.files, nil
}

// runReviewDirtyAfterOK runs a reviewed task whose reviewer says VERDICT: OK
// and leaves the worktree dirty, with DirtyFiles answering files (or listErr).
func runReviewDirtyAfterOK(t *testing.T, files []string, listErr error) (string, error, env) {
	t.Helper()
	// The flow must not touch the real home or Claude config: temp dirs only.
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	withOther(&e)
	e.git.dirty = map[string]bool{}
	e.deps.Git = &dirtyAfterReview{fakeGit: e.git, repo: e.repo, files: files, err: listErr}
	worker := e.workerReports("did the thing")
	reviewer := routeRuns(e, worker, okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			e.git.dirty[dir] = true // the reviewer's run, or the writer's, left a file
		}
		reviewer(dir, argv)
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	return id, err, e
}

// After an OK verdict a dirty worktree stops the task, and the reason names the
// dirty paths without blaming the reviewer: the flow cannot tell who wrote them.
func TestReviewDirtyAfterOKNamesPathsNotTheReviewer(t *testing.T) {
	id, err, e := runReviewDirtyAfterOK(t, []string{"a.go", "b.go"}, nil)
	if err == nil {
		t.Fatal("err = nil, want the worktree stop")
	}
	for _, want := range []string{"changed after the report", "a.go", "b.go", "cannot tell the writer from the reviewer", "read-only"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "the reviewer changed") {
		t.Fatalf("err = %q, blames the reviewer", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || len(e.herdr.prompts) != 0 {
		t.Fatalf("landed %v, prompts %d; want nothing landed and no fix", e.git.landed, len(e.herdr.prompts))
	}
}

// Seven dirty paths: the reason lists the first checkoutNamedFiles (5) and
// counts the rest.
func TestReviewDirtyAfterOKListsFiveAndCountsTheRest(t *testing.T) {
	files := []string{"f1.go", "f2.go", "f3.go", "f4.go", "f5.go", "f6.go", "f7.go"}
	_, err, _ := runReviewDirtyAfterOK(t, files, nil)
	if err == nil {
		t.Fatal("err = nil, want the worktree stop")
	}
	if !strings.Contains(err.Error(), "f1.go, f2.go, f3.go, f4.go, f5.go, and 2 more") {
		t.Fatalf("err = %q, want the first five paths and \"and 2 more\"", err)
	}
	if strings.Contains(err.Error(), "f6.go") {
		t.Fatalf("err = %q, names more than %d paths", err, checkoutNamedFiles)
	}
}

// When the paths cannot be listed the task still stops, with the neutral text
// and the error of the listing.
func TestReviewDirtyAfterOKListErrorStillStops(t *testing.T) {
	listErr := errors.New("git status failed")
	id, err, e := runReviewDirtyAfterOK(t, nil, listErr)
	if err == nil {
		t.Fatal("err = nil, want the worktree stop")
	}
	for _, want := range []string{"changed after the report", "cannot tell the writer from the reviewer", "read-only", "git status failed"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "the reviewer changed") {
		t.Fatalf("err = %q, blames the reviewer", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed %v, want nothing", e.git.landed)
	}
}
