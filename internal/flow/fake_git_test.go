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
	landed          [][3]string     // branch, base, message
	commits         int             // CommitAll calls
	dirty           map[string]bool // directories Clean reports as dirty
	commitErr       error           // error for CommitAll
	stat            string          // answer for DiffStat
	statErr         error           // error for DiffStat
	diffstats       int             // DiffStat calls
	// pkgs answers PackageLines; pkgErr is its error; pkgCalls counts calls.
	pkgs     []gitx.PackageLines
	pkgErr   error
	pkgCalls int
	// changed answers ChangedFiles on its n-th call (1-based); nil means no
	// changed files. changes counts the calls.
	changed    func(n int) []string
	changes    int
	changedErr error
	// onLand runs at the start of Land, so a test can see what the ledger
	// holds at that moment.
	onLand func()
	// dirtyFiles answers DirtyFiles on its n-th call (1-based); nil means the
	// main checkout is clean. dirtyCalls counts the calls.
	dirtyFiles func(n int) []string
	dirtyCalls int
	dirtyErr   error
	// headFn answers Head on its n-th call (1-based); nil means "sha-1".
	headFn    func(n int) string
	headCalls int
}

func (g *fakeGit) CurrentBranch(string) (string, error) {
	if g.branch == "" {
		return "main", nil
	}
	return g.branch, nil
}

func (g *fakeGit) Head(_, _ string) (string, error) {
	g.headCalls++
	if g.headFn != nil {
		return g.headFn(g.headCalls), nil
	}
	return "sha-1", nil
}

func (g *fakeGit) Clean(dir string) (bool, error) {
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

func (g *fakeGit) AddWorktree(_ string, dir, _, _ string) error {
	g.worktrees = append(g.worktrees, dir)
	return os.MkdirAll(dir, 0o755) // real enough for the shell test runner
}

func (g *fakeGit) DiffStat(string, string, string) (string, error) {
	g.diffstats++
	return g.stat, g.statErr
}

func (g *fakeGit) PackageLines(string, string, string) ([]gitx.PackageLines, error) {
	g.pkgCalls++
	return g.pkgs, g.pkgErr
}

func (g *fakeGit) Land(_, branch, base, message string) error {
	return g.LandVerified("", branch, base, message, "")
}

func (g *fakeGit) LandVerified(_, branch, base, message, _ string) error {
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
	g.changes++
	if g.changedErr != nil {
		return nil, g.changedErr
	}
	if g.changed == nil {
		return nil, nil
	}
	return g.changed(g.changes), nil
}

// ModifiedFiles answers no modified path: a test that needs one wraps fakeGit.
func (g *fakeGit) ModifiedFiles(string, string) ([]string, error) {
	return nil, nil
}

func (g *fakeGit) CommitAll(string, string) (bool, error) {
	g.commits++
	return g.commitErr == nil, g.commitErr
}

func (g *fakeGit) RemoveWorktree(_ string, dir, _ string) error {
	g.removed = append(g.removed, dir)
	return os.RemoveAll(dir)
}
