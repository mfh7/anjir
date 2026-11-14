package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// withUnderTest runs the test with the guard's answer forced, and restores it.
func withUnderTest(t *testing.T, answer bool) {
	t.Helper()
	old := underTest
	underTest = func() bool { return answer }
	t.Cleanup(func() { underTest = old })
}

// TestOpenRefusesOutsideTemp proves Open refuses the real repository's ledger
// inside a test binary, and names both the path and the rule.
func TestOpenRefusesOutsideTemp(t *testing.T) {
	path := filepath.Join(testenv.OutsideTemp(t), ".anjir2", "ledger.db")
	l, err := Open(path)
	if err == nil {
		l.Close()
		t.Fatalf("Open(%s) succeeded, want the refusal", path)
	}
	if !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "refusing to open a ledger outside the temp directory inside a test binary") {
		t.Fatalf("error = %v, want the path and the rule", err)
	}
	// The refusal must create nothing: neither the ledger nor its .anjir2.
	for _, p := range []string{path, filepath.Dir(path)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("Stat(%s) after the refusal = %v, want not-exist", p, err)
		}
	}
}

// TestOpenReadOnlyRefusesOutsideTemp is the same rule on the read-only path.
func TestOpenReadOnlyRefusesOutsideTemp(t *testing.T) {
	path := filepath.Join(testenv.OutsideTemp(t), ".anjir2", "ledger.db")
	if _, err := OpenReadOnly(path); err == nil || !strings.Contains(err.Error(), "refusing to open a ledger outside the temp directory inside a test binary") {
		t.Fatalf("OpenReadOnly error = %v, want the refusal", err)
	}
}

// TestOpenRefusesSymlinkOutOfTemp proves the guard resolves symlinks: a path
// that looks like it is inside the temp directory but links outside it is
// refused.
func TestOpenRefusesSymlinkOutOfTemp(t *testing.T) {
	// The link sits under the *resolved* temp path, so dropping the symlink
	// resolution would judge the link by its own name (inside temp) instead of
	// its target. The target is "/" and not writable, so a broken guard fails
	// on the permission instead of writing anything.
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	dir, err := os.MkdirTemp(temp, "sym")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	link := filepath.Join(dir, "link")
	if err := os.Symlink("/", link); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	path := filepath.Join(link, ".anjir2", "ledger.db")
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "refusing to open a ledger outside the temp directory") {
		t.Fatalf("Open(%s) error = %v, want the symlink target to be refused", path, err)
	}
}

// TestOpenAllowsInsideTemp proves the ledgers the tests use keep working.
func TestOpenAllowsInsideTemp(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("Open inside the temp directory: %v", err)
	}
	l.Close()
}

// TestOpenAllowsOutsideWhenNotUnderTest switches the guard's answer and proves
// the production path is not refused: the check allows the same path it
// refused above.
func TestOpenAllowsOutsideWhenNotUnderTest(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	path := filepath.Join(testenv.OutsideTemp(t), ".anjir2", "ledger.db")
	if err := guardPath(path); err != nil {
		t.Fatalf("guardPath outside the temp directory with the guard off = %v, want nil", err)
	}
}

// TestGuardHonoursAChildMark proves a child process a test started fails closed
// even though it is not a test binary.
func TestGuardHonoursAChildMark(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	path := filepath.Join(testenv.OutsideTemp(t), ".anjir2", "ledger.db")
	if err := guardPath(path); err == nil {
		t.Fatal("guardPath with ANJIR_UNDER_TEST=1 = nil, want the refusal")
	}
}

// TestOutsideTemp pins the path judgement both the ledger and app guards use.
func TestOutsideTemp(t *testing.T) {
	outside, err := OutsideTemp(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil || outside {
		t.Fatalf("OutsideTemp(temp) = %v, %v; want false, nil", outside, err)
	}
	outside, err = OutsideTemp(filepath.Join(testenv.OutsideTemp(t), "ledger.db"))
	if err != nil || !outside {
		t.Fatalf("OutsideTemp(main repo) = %v, %v; want true, nil", outside, err)
	}
}
