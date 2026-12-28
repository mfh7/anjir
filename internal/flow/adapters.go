package flow

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// Git is the git surface Run needs. Gitx adapts the gitx package to it.
type Git interface {
	CurrentBranch(repo string) (string, error)
	Head(repo, branch string) (string, error)
	Clean(repo string) (bool, error)
	// DirtyFiles lists the paths that make repo dirty, tracked or not.
	DirtyFiles(repo string) ([]string, error)
	// DirtyPaths lists the same paths raw, one entry per path, a rename
	// yielding only the path that exists now.
	DirtyPaths(repo string) ([]string, error)
	// ReadWorktreeState reads the dirty paths with their disk marks and the
	// raw MERGE_HEAD; see gitx.ReadWorktreeState.
	ReadWorktreeState(dir string) (gitx.WorktreeState, error)
	AddWorktree(repo, dir, branch, base string) error
	Land(repo, branch, base, message string) error
	LandVerified(repo, branch, base, message, verified string) error
	RemoveWorktree(repo, dir, branch string) error
	CommitAll(dir, message string) (bool, error)
	DiffStat(repo, base, branch string) (string, error)
	// PackageLines counts the source lines that are not tests of each
	// directory the change touched, before and after.
	PackageLines(repo, base, branch string, kinds gitx.FileKinds) ([]gitx.PackageLines, error)
	ChangedFiles(dir, base string) ([]string, error)
	// ChangedLines counts the added and deleted lines between base and the
	// HEAD of dir, from git diff --numstat; a binary file counts 0.
	ChangedLines(dir, base string) (int, error)
	// ChangedLinesByFile is the changed lines of each file between base and
	// the HEAD of dir; see gitx.ChangedLinesByFile.
	ChangedLinesByFile(dir, base string) (map[string]int, error)
	// ModifiedFiles lists the paths that differ from the merge base of base
	// and HEAD, so an added, deleted or renamed path is never listed.
	ModifiedFiles(dir, base string) ([]string, error)
	// MergeBase is the commit both sides of the diff start from.
	MergeBase(repo, a, b string) (string, error)
	AddLandWorktree(repo, dir, branch, rev string) error
	// SquashInto merges rev into dir without a commit and returns the tree
	// of the staged result.
	SquashInto(dir, rev string) (tree string, err error)
	RemoveLandWorktree(repo, dir, branch string) error
	// TreeOf is the tree hash of a commit; it writes nothing.
	TreeOf(repo, rev string) (string, error)
	// CheckoutHead is the commit and the branch checked out in repo; the
	// branch is "" on a detached HEAD.
	CheckoutHead(repo string) (sha, branch string, err error)
	// ApplyTree writes the change from..tree into the working tree of repo
	// and returns the changed paths; gitx.ErrApplyConflict writes nothing.
	ApplyTree(repo, from, tree string) ([]string, error)
	// WorkTreeTree is the tree of the working tree, untracked files
	// included; the index stays as it is.
	WorkTreeTree(repo string) (string, error)
	// MergeInto merges the commit rev into dir without a commit: a conflict
	// is nil with MERGE_HEAD and the unmerged paths left for the writer, and
	// an already-merged rev is an error.
	MergeInto(dir, rev string) error
	// MergeHead reads MERGE_HEAD of dir: the sha it holds, whether one is
	// there (a false sha with true means several lines or an unreadable one),
	// and a read error.
	MergeHead(dir string) (sha string, present bool, err error)
	// UnmergedPaths lists the paths git left unmerged in dir, raw and in
	// git's order; the list is never capped.
	UnmergedPaths(dir string) ([]string, error)
	// MergeState classifies what a merge in progress left in repo: the
	// unmerged paths, the staged paths whose disk equals their index, and the
	// refused entries, which must all be cleared before an abort.
	MergeState(repo string) (unmerged, changed, refused []string, err error)
	// CarryMergePaths copies the working state main holds of the merge paths
	// into the worktree dir and gives dir's index that state; base is the
	// commit the merge started from and the diff of the replay's own paths
	// runs against it.
	CarryMergePaths(repo, dir, base string, unmerged, changed []string) error
	// AbortMerge runs git merge --abort in repo and errors when MERGE_HEAD or
	// any entry is left afterwards.
	AbortMerge(repo string) error
	// SameFiles compares each path of the main checkout repo with the worktree
	// dir and lists the paths that differ; it writes nothing and runs no git.
	SameFiles(repo, dir string, paths []string) (differ []string, err error)
	// ResolutionPaths lists the paths a merge resolves: the combined-diff
	// conflict paths plus every path a fix commit after the merge changed.
	ResolutionPaths(dir, base, merged string) ([]string, error)
	// ResolutionLinesByFile is the changed lines of each resolution path.
	ResolutionLinesByFile(dir, base, merged string) (map[string]int, error)
	// HasMerge reports whether base..HEAD of dir holds a merge commit whose
	// second parent is merged; an ordinary branch has none.
	HasMerge(dir, base, merged string) (bool, error)
	// IsAncestor reports whether commit is an ancestor of the base branch,
	// the branch itself included.
	IsAncestor(repo, commit, branch string) (bool, error)
	// LandMergeCommit records merged into base as one merge commit with first
	// and merged as parents and tree as its tree, moved onto the base by a
	// fast-forward; it returns the new commit's sha.
	LandMergeCommit(repo, base, message, tree, first, merged string) (string, error)
	// LandedCommit finds the held task's squash commit on base when its content
	// matches verifiedSHA; found is false when no candidate matches.
	LandedCommit(repo, base, fork, verifiedSHA, message string) (sha string, found bool, err error)
	// BranchExists reports whether repo has a local branch named branch.
	BranchExists(repo, branch string) (bool, error)
	// ValidBranchName is nil when git accepts branch as a local branch name.
	ValidBranchName(repo, branch string) error
	// CreateBranch points a new local branch at a commit; an existing branch
	// is gitx.ErrBranchExists.
	CreateBranch(repo, branch, commit string) error
	// LandOntoBranch joins commit to the existing local branch without
	// rewriting it: already carried answers the branch tip, a behind branch
	// fast-forwards, anything else gains one merge commit; it returns the
	// branch's resulting tip. A missing branch is gitx.ErrBranchMissing.
	LandOntoBranch(repo, branch, commit, message string) (string, error)
}

// Gitx adapts the gitx package functions to Git; every method forwards to
// the same-named gitx function.
type Gitx struct{}

func (Gitx) CurrentBranch(repo string) (string, error) { return gitx.CurrentBranch(repo) }
func (Gitx) Head(repo, branch string) (string, error)  { return gitx.Head(repo, branch) }
func (Gitx) Clean(repo string) (bool, error)           { return gitx.Clean(repo) }
func (Gitx) DirtyFiles(repo string) ([]string, error)  { return gitx.DirtyFiles(repo) }
func (Gitx) DirtyPaths(repo string) ([]string, error)  { return gitx.DirtyPaths(repo) }
func (Gitx) ReadWorktreeState(dir string) (gitx.WorktreeState, error) {
	return gitx.ReadWorktreeState(dir)
}
func (Gitx) AddWorktree(repo, dir, branch, base string) error {
	return gitx.AddWorktree(repo, dir, branch, base)
}
func (Gitx) Land(repo, branch, base, message string) error {
	return gitx.Land(repo, branch, base, message)
}
func (Gitx) LandVerified(repo, branch, base, message, verified string) error {
	return gitx.LandVerified(repo, branch, base, message, verified)
}
func (Gitx) RemoveWorktree(repo, dir, branch string) error {
	return gitx.RemoveWorktree(repo, dir, branch)
}
func (Gitx) CommitAll(dir, message string) (bool, error) { return gitx.CommitAll(dir, message) }
func (Gitx) DiffStat(repo, base, branch string) (string, error) {
	return gitx.DiffStat(repo, base, branch)
}
func (Gitx) PackageLines(repo, base, branch string, kinds gitx.FileKinds) ([]gitx.PackageLines, error) {
	return gitx.PackageLineCounts(repo, base, branch, kinds)
}
func (Gitx) ChangedFiles(dir, base string) ([]string, error) {
	return gitx.ChangedFiles(dir, base)
}
func (Gitx) ChangedLines(dir, base string) (int, error) { return gitx.ChangedLines(dir, base) }
func (Gitx) ChangedLinesByFile(dir, base string) (map[string]int, error) {
	return gitx.ChangedLinesByFile(dir, base)
}
func (Gitx) ModifiedFiles(dir, base string) ([]string, error) {
	return gitx.ModifiedFiles(dir, base)
}
func (Gitx) MergeBase(repo, a, b string) (string, error) {
	return gitx.MergeBase(repo, a, b)
}
func (Gitx) AddLandWorktree(repo, dir, branch, rev string) error {
	return gitx.AddLandWorktree(repo, dir, branch, rev)
}
func (Gitx) SquashInto(dir, rev string) (string, error) {
	return gitx.SquashInto(dir, rev)
}
func (Gitx) RemoveLandWorktree(repo, dir, branch string) error {
	return gitx.RemoveLandWorktree(repo, dir, branch)
}
func (Gitx) TreeOf(repo, rev string) (string, error) { return gitx.TreeOf(repo, rev) }
func (Gitx) CheckoutHead(repo string) (sha, branch string, err error) {
	return gitx.CheckoutHead(repo)
}
func (Gitx) ApplyTree(repo, from, tree string) ([]string, error) {
	return gitx.ApplyTree(repo, from, tree)
}
func (Gitx) WorkTreeTree(repo string) (string, error) { return gitx.WorkTreeTree(repo) }
func (Gitx) MergeInto(dir, rev string) error          { return gitx.MergeInto(dir, rev) }
func (Gitx) MergeHead(dir string) (string, bool, error) {
	return gitx.MergeHead(dir)
}
func (Gitx) UnmergedPaths(dir string) ([]string, error) { return gitx.UnmergedPaths(dir) }
func (Gitx) MergeState(repo string) (unmerged, changed, refused []string, err error) {
	return gitx.MergeState(repo)
}
func (Gitx) CarryMergePaths(repo, dir, base string, unmerged, changed []string) error {
	return gitx.CarryMergePaths(repo, dir, base, unmerged, changed)
}
func (Gitx) AbortMerge(repo string) error { return gitx.AbortMerge(repo) }
func (Gitx) SameFiles(repo, dir string, paths []string) ([]string, error) {
	return gitx.SameFiles(repo, dir, paths)
}
func (Gitx) ResolutionPaths(dir, base, merged string) ([]string, error) {
	return gitx.ResolutionPaths(dir, base, merged)
}
func (Gitx) ResolutionLinesByFile(dir, base, merged string) (map[string]int, error) {
	return gitx.ResolutionLinesByFile(dir, base, merged)
}
func (Gitx) HasMerge(dir, base, merged string) (bool, error) {
	return gitx.HasMerge(dir, base, merged)
}
func (Gitx) IsAncestor(repo, commit, branch string) (bool, error) {
	return gitx.IsAncestor(repo, commit, branch)
}
func (Gitx) LandMergeCommit(repo, base, message, tree, first, merged string) (string, error) {
	return gitx.LandMergeCommit(repo, base, message, tree, first, merged)
}
func (Gitx) LandedCommit(repo, base, fork, verifiedSHA, message string) (string, bool, error) {
	return gitx.LandedCommit(repo, base, fork, verifiedSHA, message)
}
func (Gitx) BranchExists(repo, branch string) (bool, error) {
	return gitx.BranchExists(repo, branch)
}
func (Gitx) ValidBranchName(repo, branch string) error {
	return gitx.ValidBranchName(repo, branch)
}
func (Gitx) CreateBranch(repo, branch, commit string) error {
	return gitx.CreateBranch(repo, branch, commit)
}
func (Gitx) LandOntoBranch(repo, branch, commit, message string) (string, error) {
	return gitx.LandOntoBranch(repo, branch, commit, message)
}

// UnmergedPathsText renders unmerged paths for a prompt: at most 20 paths, then
// "and N more". It caps the display only; the list it reads is never capped.
func UnmergedPathsText(paths []string) string { return gitx.UnmergedPathsText(paths) }

// noMergeFound reports whether err is the merge library's "no merge of that
// commit in base..HEAD": a merge task whose worktree was never merged, which
// is a state to name, not an empty answer.
func noMergeFound(err error) bool { return errors.Is(err, gitx.ErrNoMergeFound) }

// Herdr is the pane surface Run needs; *herdr.Client satisfies it. flow
// waits on agent states once, right after the launch, to confirm the agent
// is alive; after that the worker's report is the signal.
type Herdr interface {
	NewPane(ctx context.Context, cwd string) (string, error)
	RunCommand(ctx context.Context, pane string, argv []string) error
	// Rename labels a pane so the user can tell panes apart; a failure is a
	// warning, never a failed launch.
	Rename(ctx context.Context, pane, label string) error
	Wait(ctx context.Context, pane string, states []string, timeout time.Duration) (string, error)
	Prompt(ctx context.Context, pane, text string) error
	Interrupt(ctx context.Context, pane string) error
	ClosePane(ctx context.Context, pane string) error
	// PaneState reads whether a pane still exists and holds an agent; a resume
	// waits on that agent's report and must not wait on a dead or empty pane.
	PaneState(ctx context.Context, pane string) (herdr.PaneState, error)
}

// Compile-time checks that the production implementations fit.
var (
	_ Git            = Gitx{}
	_ Herdr          = (*herdr.Client)(nil)
	_ gitx.FileKinds = config.Project{}
)

// ShellTestRunner runs cmd with the POSIX shell in dir and returns the
// combined output; a non-nil error means the command failed. It is the
// default for Deps.TestRunner.
func ShellTestRunner(ctx context.Context, dir, cmd string) (string, error) {
	c := exec.CommandContext(ctx, "sh", "-c", cmd)
	c.Dir = dir
	out, err := c.CombinedOutput()
	return string(out), err
}

// ProjectTestRunner returns the Deps.TestRunner of a project: nil when its
// [env] table is empty, so Deps.runTests keeps ShellTestRunner, and otherwise
// a runner that runs sh -c in dir with the project's environment.
func ProjectTestRunner(p config.Project) func(ctx context.Context, dir, cmd string) (string, error) {
	if len(p.Env) == 0 {
		return nil
	}
	return func(ctx context.Context, dir, cmd string) (string, error) {
		c := exec.CommandContext(ctx, "sh", "-c", cmd)
		c.Dir = dir
		c.Env = p.Environ(c.Environ())
		out, err := c.CombinedOutput()
		return string(out), err
	}
}
