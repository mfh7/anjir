package app

import (
	"io"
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

// TestGuardRepoRefusesOutsideTemp pins the shared check: the real repository
// is refused, a temp repository is allowed.
func TestGuardRepoRefusesOutsideTemp(t *testing.T) {
	main := testenv.OutsideTemp(t)
	if err := guardRepo(main); err == nil || !strings.Contains(err.Error(), main) || !strings.Contains(err.Error(), "outside the temp directory") {
		t.Fatalf("guardRepo(main repo) = %v, want the path and the rule", err)
	}
	if err := guardRepo(t.TempDir()); err != nil {
		t.Fatalf("guardRepo(temp) = %v, want nil", err)
	}
}

// TestLedgerForAndInboxRefuseOutsideTemp proves both writers go through the
// shared guard: neither opens or names a file under the real repository.
func TestLedgerForAndInboxRefuseOutsideTemp(t *testing.T) {
	main := testenv.OutsideTemp(t)
	if l, err := ledgerFor(main); err == nil {
		l.Close()
		t.Fatal("ledgerFor(main repo) succeeded, want the refusal")
	} else if !strings.Contains(err.Error(), "outside the temp directory") {
		t.Fatalf("ledgerFor error = %v, want the refusal", err)
	}
	if dir, err := inboxDir(main); err == nil || dir != "" {
		t.Fatalf("inboxDir(main repo) = %q, %v; want the refusal", dir, err)
	}
	// The refusals must create nothing: neither the repository nor its .anjir2.
	for _, p := range []string{main, filepath.Join(main, ".anjir2")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("Stat(%s) after the refusal = %v, want not-exist", p, err)
		}
	}
}

// TestLedgerForAllowsTemp proves the temp repository the tests use still works.
func TestLedgerForAllowsTemp(t *testing.T) {
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor(temp): %v", err)
	}
	l.Close()
	dir, err := inboxDir(repo)
	if err != nil {
		t.Fatalf("inboxDir(temp): %v", err)
	}
	if dir != filepath.Join(repo, inboxPath) {
		t.Fatalf("inboxDir = %q, want the repository inbox", dir)
	}
}

// TestGuardRepoAllowsOutsideWhenNotUnderTest switches the guard's answer: the
// same repository the test refused above is now allowed, without writing.
func TestGuardRepoAllowsOutsideWhenNotUnderTest(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	if err := guardRepo(testenv.OutsideTemp(t)); err != nil {
		t.Fatalf("guardRepo with the guard off = %v, want nil", err)
	}
}

// TestGuardRepoHonoursAChildMark proves a child process a test started fails
// closed even though it is not a test binary.
func TestGuardRepoHonoursAChildMark(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	if err := guardRepo(testenv.OutsideTemp(t)); err == nil {
		t.Fatal("guardRepo with ANJIR_UNDER_TEST=1 = nil, want the refusal")
	}
}

// TestInboxDirRefusesSymlinkOutOfTemp proves the inbox destination itself is
// checked, not just the repository: a temp repository whose .anjir2/inbox
// links outside is refused.
func TestInboxDirRefusesSymlinkOutOfTemp(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Symlink("/", filepath.Join(repo, ".anjir2", "inbox")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	dir, err := inboxDir(repo)
	if err == nil || dir != "" {
		t.Fatalf("inboxDir = %q, %v; want the destination refusal", dir, err)
	}
	if !strings.Contains(err.Error(), "refusing to write outside the temp directory") {
		t.Fatalf("error = %v, want the destination refusal", err)
	}
}

// TestInitRefusesOutsideTemp proves init writes nothing under a repository
// outside the temp directory. "/" is outside temp and not writable, so a
// broken guard fails here on the permission instead of writing.
func TestInitRefusesOutsideTemp(t *testing.T) {
	if _, err := New(Opts{Stderr: io.Discard}).Init("/", nil); err == nil || !strings.Contains(err.Error(), "outside the temp directory") {
		t.Fatalf("Init(/) error = %v, want the repository refusal", err)
	}
}

// TestInitRefusesSymlinkOutOfTemp proves init checks its destinations: a temp
// repository whose .anjir2 links outside is refused before project.toml or
// .gitignore is written.
func TestInitRefusesSymlinkOutOfTemp(t *testing.T) {
	repo := t.TempDir()
	if err := os.Symlink("/", filepath.Join(repo, ".anjir2")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	if _, err := New(Opts{Stderr: io.Discard}).Init(repo, nil); err == nil || !strings.Contains(err.Error(), "refusing to write outside the temp directory") {
		t.Fatalf("Init error = %v, want the destination refusal", err)
	}
}
