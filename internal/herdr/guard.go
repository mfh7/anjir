// Tests never touch the real herdr and never write the real ledger. This guard
// is production code, not a test helper: a test binary (or a child process a
// test started) must not exec the herdr CLI or dial the herdr socket, because
// a test once sent a real prompt to a real pane of the machine it ran on. A
// script that breaks a production line by hand to prove a test lives inside
// the worktree and is deleted before the report, never in /tmp and never
// against a real herdr.
//
// This is the only file in the package that imports "testing", so the rest of
// the code reads the guard through underTest.

package herdr

import (
	"errors"
	"os"
	"testing"
)

// underTest is true inside a test binary. It is a package-level variable so a
// test can switch it and prove both the refusal and the production path.
var underTest = testing.Testing

// errRealHerdr is the refusal of every path that would reach a live herdr.
var errRealHerdr = errors.New("herdr: refusing to use the real herdr inside a test binary (use a fake runner)")

// underTestBinary reports whether this process must keep away from the real
// herdr: a test binary, or a child of one. A test that builds and execs the
// anjir2 binary sets ANJIR_UNDER_TEST=1, and that child is not a test binary
// itself, so testing.Testing is false there and the variable is the only
// thing that keeps it fail-closed.
func underTestBinary() bool {
	return underTest() || os.Getenv("ANJIR_UNDER_TEST") == "1"
}

// guardRealHerdr refuses the real herdr when this process is under test.
func guardRealHerdr() error {
	if underTestBinary() {
		return errRealHerdr
	}
	return nil
}
