// Tests never write a real repository. This guard is production code, not a
// test helper: a test binary (or a child process a test started) must not add
// a worktree, merge a branch, delete a branch or commit in a repository
// outside the temp directory, because gitx writes, and a test that called Land
// on the real checkout would squash-merge into the real main. A script that
// breaks a production line by hand to prove a test lives inside the worktree
// and is deleted before the report, never in /tmp and never against a real
// repository.
//
// This is the only file in the package that imports "testing", so the rest of
// the code reads the guard through underTest. The read functions (CurrentBranch,
// Clean, DirtyFiles, DiffStat, ChangedFiles) run no writing git subcommand and
// stay unguarded: a test may read any repository.

package gitx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// underTest is true inside a test binary. It is a package-level variable so a
// test can switch it and prove both the refusal and the production path.
var underTest = testing.Testing

// underTestBinary reports whether this process must keep away from repositories
// outside the temp directory: a test binary, or a child of one. A test that
// builds and execs the anjir2 binary sets ANJIR_UNDER_TEST=1, and that child is
// not a test binary itself, so testing.Testing is false there and the variable
// is the only thing that keeps it fail-closed.
func underTestBinary() bool {
	return underTest() || os.Getenv("ANJIR_UNDER_TEST") == "1"
}

// guardWrites refuses a repository or worktree directory outside the temp
// directory when this process is under test. The path is resolved through its
// symlinks first, so a temp path that links to a real repository is refused
// too. The checkout, the new worktree directory and the tree CommitAll commits
// all pass through here.
func guardWrites(path string) error {
	if !underTestBinary() {
		return nil
	}
	outside, err := outsideTemp(path)
	if err != nil || outside {
		return fmt.Errorf("gitx %s: refusing to write to a git repository outside the temp directory inside a test", path)
	}
	return nil
}

// outsideTemp reports whether path, with the symlinks on both sides resolved,
// is outside os.TempDir() (macOS: /var is /private/var). A path that does not
// exist yet is resolved through its nearest existing ancestor, so a new
// worktree directory under a temp directory is inside. A path that cannot be
// resolved counts as outside: the guard refuses it, so a broken path fails
// closed.
func outsideTemp(path string) (bool, error) {
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return false, err
	}
	resolved, err := resolvePath(path)
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(temp, resolved)
	if err != nil {
		return false, err
	}
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
}

// resolvePath returns path, made absolute, with every symlink resolved. It
// follows a link even when its target does not exist yet, so a temp path that
// links to a path outside the temp directory is still judged by its target.
func resolvePath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	dir, base := filepath.Split(abs)
	if base == "" {
		return abs, nil
	}
	parent, err := resolvePath(filepath.Clean(dir))
	if err != nil {
		return "", err
	}
	next := filepath.Join(parent, base)
	if target, err := os.Readlink(next); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(parent, target)
		}
		return resolvePath(target)
	}
	return next, nil
}
