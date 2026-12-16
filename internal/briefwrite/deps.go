package briefwrite

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// DefaultWorkerTimeout bounds the report wait of a brief-writing call when the
// caller leaves Deps.WorkerTimeout unset.
const DefaultWorkerTimeout = 30 * time.Minute

// Deps is the seam of one brief-writing call: every real thing a call touches
// is injected, so a test replaces each one.
//
// This package deliberately imports no internal/flow. The flow's own start,
// guard and finalize are not reused, and the files of the MERGE work stay
// untouched.
//
// ReportDir, Poll, WorkerTimeout and KeepPanes are not read yet; they are what
// the report wait and the stops will need, so the seam keeps its shape.
type Deps struct {
	// Ledger records the task, its runs and its events.
	Ledger *ledger.Ledger
	// Git creates the worktree the seat reads and removes it on success.
	Git Git
	// Herdr starts, names and closes the pane of the brief-writer seat.
	Herdr Herdr
	// Harnesses is the table a lane's harness name resolves against.
	Harnesses map[string]harness.Harness
	// ReportDir is the inbox folder the report wait reads.
	ReportDir string
	// Exe is the raw path of the anjir2 binary the prompt tells the seat to
	// call; the prompt quotes it.
	Exe string
	// Poll is the interval between two reads of the report inbox.
	Poll time.Duration
	// WorkerTimeout bounds the report wait. Zero means DefaultWorkerTimeout.
	WorkerTimeout time.Duration
	// KeepPanes leaves the pane open when the call stops.
	KeepPanes bool
	// BaseBranch is the branch a task's worktree starts from. Empty means the
	// repository's current branch.
	BaseBranch string
	// WorktreesDir is the folder a task's worktree is created under, from the
	// project.
	WorktreesDir string
}

// Git is the git work of one brief-writing call: it creates the worktree the
// seat reads, and removes that worktree and its branch again on success. A test
// implements it in place of *Gitx.
type Git interface {
	CurrentBranch(repo string) (string, error)
	AddWorktree(repo, dir, branch, base string) error
	RemoveWorktree(repo, dir, branch string) error
}

// Herdr is the pane work of one brief-writing call. *herdr.Client satisfies it;
// a test implements a fake.
type Herdr interface {
	NewPane(ctx context.Context, cwd string) (string, error)
	RunCommand(ctx context.Context, pane string, argv []string) error
	Rename(ctx context.Context, pane, label string) error
	ClosePane(ctx context.Context, pane string) error
}

// Gitx adapts the gitx package functions to Git; every method forwards to the
// same-named gitx function. internal/flow wraps the same functions for its own
// Git; this package does not import flow, so the few lines are kept here.
type Gitx struct{}

func (Gitx) CurrentBranch(repo string) (string, error) { return gitx.CurrentBranch(repo) }

func (Gitx) AddWorktree(repo, dir, branch, base string) error {
	return gitx.AddWorktree(repo, dir, branch, base)
}

func (Gitx) RemoveWorktree(repo, dir, branch string) error {
	return gitx.RemoveWorktree(repo, dir, branch)
}

// Compile-time checks that the production implementations fit.
var (
	_ Git   = Gitx{}
	_ Herdr = (*herdr.Client)(nil)
)
