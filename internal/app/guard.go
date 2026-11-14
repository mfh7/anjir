// Tests never write under the real repository: this guard is production code,
// not a test helper. The ledger, the report inbox and the files the watchdog,
// the executor and the board write all live under a repository root, so one
// check on that root keeps a test from writing into the repository under work.
// A script that breaks a production line by hand lives inside the worktree and
// is deleted before the report.
//
// This is the only file in the package that imports "testing", so the rest of
// the code reads the guard through underTest.

package app

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// underTest is true inside a test binary. It is a package-level variable so a
// test can switch it and prove both the refusal and the production path.
var underTest = testing.Testing

// underTestBinary reports whether this process must keep away from a real
// repository: a test binary, or a child of one (ANJIR_UNDER_TEST=1), which is
// not a test binary itself and has to fail closed on its own.
func underTestBinary() bool {
	return underTest() || os.Getenv("ANJIR_UNDER_TEST") == "1"
}

// guardRepo refuses a repository root outside the temp directory when this
// process is under test.
func guardRepo(repo string) error {
	if !underTestBinary() {
		return nil
	}
	outside, err := ledger.OutsideTemp(repo)
	if err != nil || outside {
		return fmt.Errorf("repository %s: refusing to write under a repository outside the temp directory inside a test binary", repo)
	}
	return nil
}

// guardPath refuses a destination outside the temp directory when this process
// is under test. It resolves symlinks on the destination and its ancestors, so
// a temp repository whose .anjir2 or inbox links outside is refused too. The
// repository check alone is not enough: the file that is written is what
// matters.
func guardPath(path string) error {
	if !underTestBinary() {
		return nil
	}
	outside, err := ledger.OutsideTemp(path)
	if err != nil || outside {
		return fmt.Errorf("%s: refusing to write outside the temp directory inside a test binary", path)
	}
	return nil
}

// guardProcessStart refuses to start any process when this process is under
// test. A test never starts a real watchdog: it injects a fake Starter and
// records what would have been started. The refusal reads the same variable
// as the other guards, so both the test binary and a child of one fail closed.
func guardProcessStart() error {
	if underTestBinary() {
		return errors.New("refusing to start a process inside a test binary (inject a fake starter)")
	}
	return nil
}
