// Tests never write the real ledger and never touch the real herdr. This guard
// is production code, not a test helper: a test binary (or a child process a
// test started) must not open a ledger outside the temp directory, because a
// test once wrote a run row, a watchdog lock and a heartbeat into the real
// ledger of the repository under work. A script that breaks a production line
// by hand to prove a test lives inside the worktree and is deleted before the
// report, never in /tmp and never against the real ledger.
//
// This is the only file in the package that imports "testing", so the rest of
// the code reads the guard through underTest.

package ledger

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

// underTestBinary reports whether this process must keep away from the real
// ledger: a test binary, or a child of one. A test that builds and execs the
// anjir2 binary sets ANJIR_UNDER_TEST=1, and that child is not a test binary
// itself, so testing.Testing is false there and the variable is the only
// thing that keeps it fail-closed.
func underTestBinary() bool {
	return underTest() || os.Getenv("ANJIR_UNDER_TEST") == "1"
}

// guardPath refuses a ledger path outside the temp directory when this
// process is under test. The path is resolved through its symlinks first, so a
// temp path that links to the real repository is refused too.
func guardPath(path string) error {
	if !underTestBinary() {
		return nil
	}
	outside, err := OutsideTemp(path)
	if err != nil || outside {
		return fmt.Errorf("ledger %s: refusing to open a ledger outside the temp directory inside a test binary", path)
	}
	return nil
}

// OutsideTemp reports whether path, with the symlinks on both sides resolved,
// is outside os.TempDir() (macOS: /var is /private/var). A path that does not
// exist yet is resolved through its nearest existing ancestor, so a new ledger
// file under a temp directory is inside. A path that cannot be resolved counts
// as outside: the caller refuses it, so a broken path fails closed.
//
// internal/app uses it for the files the watchdog, the executor and the board
// write under a repository root.
func OutsideTemp(path string) (bool, error) {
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
		// Rel fails only across Windows drives, and then no relative path exists: outside.
		return true, nil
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
