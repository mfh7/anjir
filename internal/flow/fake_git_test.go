package flow

import (
	"os"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// fakeGit records the git calls and answers from fields.
type fakeGit struct {
	branch  string // answer for CurrentBranch; empty means "main"
	clean   bool   // answer for Clean
	landErr error  // error for Land
	// landErrOnBranch makes Land fail for the named branch only.
	landErrOnBranch map[string]error
	worktrees       []string
	removed         []string
	removedBranches []string
	landed          [][3]string     // branch, base, message
	commits         int             // CommitAll calls
	dirty           map[string]bool // directories Clean reports as dirty
	cleanDirs       []string        // directory of each Clean call, in order
	commitErr       error           // error for CommitAll
	stat            string          // answer for DiffStat
	statErr         error           // error for DiffStat
	diffstats       int             // DiffStat calls
	// pkgs answers PackageLines; pkgErr is its error; pkgCalls counts calls;
	// pkgKinds records the kinds each call received.
	pkgs     []gitx.PackageLines
	pkgErr   error
	pkgCalls int
	pkgKinds []gitx.FileKinds
	// changed answers ChangedFiles on its n-th call (1-based); nil means no
	// changed files. changes counts the calls.
	changed    func(n int) []string
	changes    int
	changedErr error
	// changedLines answers ChangedLines; changedLinesErr is its error;
	// changedLinesCalls counts the calls (the cap pick runs one per review
	// round start, never at a verification).
	changedLines      int
	changedLinesErr   error
	changedLinesCalls int
	// linesByFile answers ChangedLinesByFile, the per-file counts of a split
	// pick; linesByFileErr is its error, linesByFileCalls its call count.
	linesByFile      map[string]int
	linesByFileErr   error
	linesByFileCalls int
	// onLand runs at the start of Land, so a test can see what the ledger
	// holds at that moment.
	onLand func()
	// dirtyFiles answers DirtyFiles on its n-th call (1-based); nil means the
	// main checkout is clean. dirtyCalls counts the calls.
	dirtyFiles func(n int) []string
	dirtyCalls int
	dirtyErr   error
	// dirtyPaths answers DirtyPaths by directory; nil means every checkout is
	// clean. dirtyPathsErr is its error, dirtyPathsCalls its call count.
	dirtyPaths      func(dir string) []string
	dirtyPathsErr   error
	dirtyPathsCalls int
	// headFn answers Head on its n-th call (1-based); nil means "sha-1".
	headFn    func(n int) string
	headCalls int
	// headByBranch answers Head by branch name when it holds one; consulted
	// before headFn.
	headByBranch map[string]string
	// lastHead is the newest Head answer, which MergeBase returns when no
	// test sets mergeBaseFn.
	lastHead string
	// mergeBaseFn answers MergeBase; nil returns lastHead without a Head call.
	mergeBaseFn func(a, b string) (string, error)
	// landAdds and landRemoved are the land worktree directories, with their
	// branches; squashes are the directories SquashInto ran in.
	landAdds           []string
	landAddBranches    []string
	landRemoved        []string
	landRemoveBranches []string
	squashes           []string
	// squashErr makes SquashInto fail; lastSquashTree is its newest answer.
	squashErr      error
	lastSquashTree string
	// landAddRevs is the rev of each AddLandWorktree call, squashRevs the rev
	// of each SquashInto call; landAddErr makes AddLandWorktree fail without
	// creating the directory.
	landAddRevs []string
	landAddErr  error
	squashRevs  []string
	// checkoutFn answers CheckoutHead; nil answers ("sha-1", "main", nil).
	// checkoutCalls counts the calls.
	checkoutFn    func() (sha, branch string, err error)
	checkoutCalls int
	// applies is the from and tree of each ApplyTree call; applyErr is its
	// error, applyFiles its answer (nil answers ["file.txt"]), lastApplyTree
	// the newest tree applied without an error.
	applies       [][2]string
	applyErr      error
	applyFiles    []string
	lastApplyTree string
	// workTreeFn answers WorkTreeTree; nil answers lastApplyTree.
	// workTreeCalls counts the calls.
	workTreeFn    func(repo string) (string, error)
	workTreeCalls int
	// removeWorktreeErr makes RemoveWorktree fail without removing anything.
	removeWorktreeErr error
	// treeFn answers TreeOf; nil returns lastSquashTree. treeCalls records
	// every TreeOf revision.
	treeFn    func(rev string) (string, error)
	treeCalls []string
	// headAnswer answers Head when headFn is nil; headErr is its error.
	headAnswer string
	headErr    error
	// mergeHeadFn answers MergeHead; nil means no MERGE_HEAD. mergeHeadCalls
	// counts the calls.
	mergeHeadFn    func() (string, bool, error)
	mergeHeadCalls int
	// unmergedFn answers UnmergedPaths; nil means no unmerged path.
	// unmergedCalls counts the calls.
	unmergedFn    func() ([]string, error)
	unmergedCalls int
	// mergeIntoFn answers MergeInto; mergeIntos holds the rev of each call, in
	// order.
	mergeIntoFn func(rev string) error
	mergeIntos  []string
	// resolutionFn answers ResolutionPaths, resolutionLinesFn
	// ResolutionLinesByFile; nil answers empty. resolutionArgs and
	// resolutionLinesArgs record the (base, merged) pair of each call.
	resolutionFn        func(base, merged string) ([]string, error)
	resolutionArgs      [][2]string
	resolutionLinesFn   func(base, merged string) (map[string]int, error)
	resolutionLinesArgs [][2]string
	// landedCommit, landedCommitOK and landedCommitErr are the answer of
	// LandedCommit; landedCommitArgs records base, fork, verifiedSHA and
	// message of each call, landedCommitCalls counts the calls.
	landedCommit      string
	landedCommitOK    bool
	landedCommitErr   error
	landedCommitArgs  [][4]string
	landedCommitCalls int
	// branchFn answers BranchExists; nil means every branch is absent.
	// branchChecks records the name of each call.
	branchFn     func(name string) (bool, error)
	branchChecks []string
	// validNameFn answers ValidBranchName; nil accepts every name.
	validNameFn func(name string) error
	// createdBranches records (name, commit) of each CreateBranch call;
	// createBranchErr is its error.
	createdBranches [][2]string
	createBranchErr error
	// ontoCalls records (branch, commit) of each LandOntoBranch call; ontoSHA
	// answers it, ontoErr fails it.
	ontoCalls [][2]string
	ontoSHA   string
	ontoErr   error
	// order names every git call in the order it was made; onCall runs at the
	// start of each one, so a test can read the ledger mid-run.
	order  []string
	onCall func(name string)
}

// call records one git call and runs the order hook.
func (g *fakeGit) call(name string) {
	g.order = append(g.order, name)
	if g.onCall != nil {
		g.onCall(name)
	}
}

func (g *fakeGit) MergeInto(_, rev string) error {
	g.call("mergeInto")
	g.mergeIntos = append(g.mergeIntos, rev)
	if g.mergeIntoFn != nil {
		return g.mergeIntoFn(rev)
	}
	return nil
}

func (g *fakeGit) MergeHead(string) (string, bool, error) {
	g.call("mergeHead")
	g.mergeHeadCalls++
	if g.mergeHeadFn != nil {
		return g.mergeHeadFn()
	}
	return "", false, nil
}

func (g *fakeGit) UnmergedPaths(string) ([]string, error) {
	g.call("unmergedPaths")
	g.unmergedCalls++
	if g.unmergedFn != nil {
		return g.unmergedFn()
	}
	return nil, nil
}

func (g *fakeGit) ResolutionPaths(_, base, merged string) ([]string, error) {
	g.call("resolutionPaths")
	g.resolutionArgs = append(g.resolutionArgs, [2]string{base, merged})
	if g.resolutionFn != nil {
		return g.resolutionFn(base, merged)
	}
	return nil, nil
}

func (g *fakeGit) ResolutionLinesByFile(_, base, merged string) (map[string]int, error) {
	g.call("resolutionLines")
	g.resolutionLinesArgs = append(g.resolutionLinesArgs, [2]string{base, merged})
	if g.resolutionLinesFn != nil {
		return g.resolutionLinesFn(base, merged)
	}
	return nil, nil
}

func (g *fakeGit) CurrentBranch(string) (string, error) {
	if g.branch == "" {
		return "main", nil
	}
	return g.branch, nil
}

func (g *fakeGit) Head(_, branch string) (string, error) {
	g.call("head")
	g.headCalls++
	if g.headErr != nil {
		return "", g.headErr
	}
	if sha, ok := g.headByBranch[branch]; ok {
		g.lastHead = sha
		return g.lastHead, nil
	}
	if g.headFn != nil {
		g.lastHead = g.headFn(g.headCalls)
		return g.lastHead, nil
	}
	if g.headAnswer != "" {
		g.lastHead = g.headAnswer
		return g.lastHead, nil
	}
	g.lastHead = "sha-1"
	return g.lastHead, nil
}

func (g *fakeGit) Clean(dir string) (bool, error) {
	g.cleanDirs = append(g.cleanDirs, dir)
	if g.dirty[dir] {
		return false, nil
	}
	return g.clean, nil
}

// DirtyFiles answers the main-checkout guard; the first call is n = 1.
func (g *fakeGit) DirtyFiles(string) ([]string, error) {
	g.dirtyCalls++
	if g.dirtyErr != nil {
		return nil, g.dirtyErr
	}
	if g.dirtyFiles == nil {
		return nil, nil
	}
	return g.dirtyFiles(g.dirtyCalls), nil
}

// DirtyPaths answers the apply-mode guard by directory: the main checkout and
// the worktree are asked about separately.
func (g *fakeGit) DirtyPaths(dir string) ([]string, error) {
	g.dirtyPathsCalls++
	if g.dirtyPathsErr != nil {
		return nil, g.dirtyPathsErr
	}
	if g.dirtyPaths == nil {
		return nil, nil
	}
	return g.dirtyPaths(dir), nil
}

func (g *fakeGit) AddWorktree(_ string, dir, _, _ string) error {
	g.call("addWorktree")
	g.worktrees = append(g.worktrees, dir)
	return os.MkdirAll(dir, 0o755) // real enough for the shell test runner
}

func (g *fakeGit) DiffStat(string, string, string) (string, error) {
	g.diffstats++
	return g.stat, g.statErr
}

func (g *fakeGit) PackageLines(_, _, _ string, kinds gitx.FileKinds) ([]gitx.PackageLines, error) {
	g.pkgCalls++
	g.pkgKinds = append(g.pkgKinds, kinds)
	return g.pkgs, g.pkgErr
}

func (g *fakeGit) Land(_, branch, base, message string) error {
	return g.LandVerified("", branch, base, message, "")
}

func (g *fakeGit) LandVerified(_, branch, base, message, _ string) error {
	g.call("land")
	if g.onLand != nil {
		g.onLand()
	}
	if g.landErr != nil {
		return g.landErr
	}
	if err := g.landErrOnBranch[branch]; err != nil {
		return err
	}
	g.landed = append(g.landed, [3]string{branch, base, message})
	return nil
}

func (g *fakeGit) ChangedFiles(string, string) ([]string, error) {
	g.call("changedFiles")
	g.changes++
	if g.changedErr != nil {
		return nil, g.changedErr
	}
	if g.changed == nil {
		return nil, nil
	}
	return g.changed(g.changes), nil
}

// ChangedLines answers the changed-line count a cap pick reads.
func (g *fakeGit) ChangedLines(string, string) (int, error) {
	g.changedLinesCalls++
	return g.changedLines, g.changedLinesErr
}

// ChangedLinesByFile answers the per-file changed-line counts a split pick
// reads; a nil map is an answer, not a failure.
func (g *fakeGit) ChangedLinesByFile(string, string) (map[string]int, error) {
	g.call("changedLinesByFile")
	g.linesByFileCalls++
	return g.linesByFile, g.linesByFileErr
}

// ModifiedFiles answers no modified path: a test that needs one wraps fakeGit.
func (g *fakeGit) ModifiedFiles(string, string) ([]string, error) {
	return nil, nil
}

// MergeBase answers the newest Head answer unless a test sets mergeBaseFn, so
// every rig that does not move the base sees B == M.
func (g *fakeGit) MergeBase(_, a, b string) (string, error) {
	if g.mergeBaseFn != nil {
		return g.mergeBaseFn(a, b)
	}
	return g.lastHead, nil
}

func (g *fakeGit) AddLandWorktree(_, dir, branch, rev string) error {
	g.landAdds = append(g.landAdds, dir)
	g.landAddBranches = append(g.landAddBranches, branch)
	g.landAddRevs = append(g.landAddRevs, rev)
	if g.landAddErr != nil {
		return g.landAddErr
	}
	return os.MkdirAll(dir, 0o755)
}

func (g *fakeGit) SquashInto(dir, rev string) (string, error) {
	g.squashes = append(g.squashes, dir)
	g.squashRevs = append(g.squashRevs, rev)
	if g.squashErr != nil {
		return "", g.squashErr
	}
	g.lastSquashTree = "tree-merge"
	return g.lastSquashTree, nil
}

func (g *fakeGit) RemoveLandWorktree(_, dir, branch string) error {
	g.landRemoved = append(g.landRemoved, dir)
	g.landRemoveBranches = append(g.landRemoveBranches, branch)
	return os.RemoveAll(dir)
}

func (g *fakeGit) TreeOf(_, rev string) (string, error) {
	g.treeCalls = append(g.treeCalls, rev)
	if g.treeFn != nil {
		return g.treeFn(rev)
	}
	return g.lastSquashTree, nil
}

// CheckoutHead answers the commit and branch the fake reports as checked out.
func (g *fakeGit) CheckoutHead(string) (string, string, error) {
	g.checkoutCalls++
	if g.checkoutFn != nil {
		return g.checkoutFn()
	}
	return "sha-1", "main", nil
}

// ApplyTree records the change and answers the paths it wrote.
func (g *fakeGit) ApplyTree(_, from, tree string) ([]string, error) {
	g.applies = append(g.applies, [2]string{from, tree})
	if g.applyErr != nil {
		return nil, g.applyErr
	}
	g.lastApplyTree = tree
	if g.applyFiles == nil {
		return []string{"file.txt"}, nil
	}
	return g.applyFiles, nil
}

// WorkTreeTree answers the tree of the working tree.
func (g *fakeGit) WorkTreeTree(repo string) (string, error) {
	g.workTreeCalls++
	if g.workTreeFn != nil {
		return g.workTreeFn(repo)
	}
	return g.lastApplyTree, nil
}

func (g *fakeGit) CommitAll(string, string) (bool, error) {
	g.call("commitAll")
	g.commits++
	return g.commitErr == nil, g.commitErr
}

func (g *fakeGit) LandedCommit(_, base, fork, verifiedSHA, message string) (string, bool, error) {
	g.call("landedCommit")
	g.landedCommitCalls++
	g.landedCommitArgs = append(g.landedCommitArgs, [4]string{base, fork, verifiedSHA, message})
	return g.landedCommit, g.landedCommitOK, g.landedCommitErr
}

func (g *fakeGit) BranchExists(_, name string) (bool, error) {
	g.call("branchExists")
	g.branchChecks = append(g.branchChecks, name)
	if g.branchFn != nil {
		return g.branchFn(name)
	}
	return false, nil
}

func (g *fakeGit) ValidBranchName(_, name string) error {
	g.call("validBranchName")
	if g.validNameFn != nil {
		return g.validNameFn(name)
	}
	return nil
}

func (g *fakeGit) CreateBranch(_, name, commit string) error {
	g.call("createBranch")
	g.createdBranches = append(g.createdBranches, [2]string{name, commit})
	return g.createBranchErr
}

func (g *fakeGit) LandOntoBranch(_, branch, commit, _ string) (string, error) {
	g.call("landOntoBranch")
	g.ontoCalls = append(g.ontoCalls, [2]string{branch, commit})
	if g.ontoErr != nil {
		return "", g.ontoErr
	}
	if g.ontoSHA != "" {
		return g.ontoSHA, nil
	}
	return commit, nil
}

func (g *fakeGit) RemoveWorktree(_ string, dir, branch string) error {
	if g.removeWorktreeErr != nil {
		return g.removeWorktreeErr
	}
	g.removed = append(g.removed, dir)
	g.removedBranches = append(g.removedBranches, branch)
	return os.RemoveAll(dir)
}
