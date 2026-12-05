package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withUnderTest runs the test with the guard's answer forced, and restores it.
// The production line is the same in both modes; only the answer differs.
func withUnderTest(t *testing.T, answer bool) {
	t.Helper()
	old := underTest
	underTest = func() bool { return answer }
	t.Cleanup(func() { underTest = old })
}

// outsidePath is a path outside the temp directory: a directory above the temp
// directory, which is outside it wherever the suite runs, including a checkout
// copied into the temp directory itself. The guard refuses it before any git
// command runs, so nothing is written there.
func outsidePath(t *testing.T) string {
	t.Helper()
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("eval temp dir: %v", err)
	}
	for dir := filepath.Dir(temp); ; dir = filepath.Dir(dir) {
		outside, err := outsideTemp(dir)
		if err != nil {
			t.Fatalf("outsideTemp(%q): %v", dir, err)
		}
		if outside {
			return dir
		}
		if dir == filepath.Dir(dir) {
			t.Fatalf("no directory above the temp directory %q is outside it", temp)
		}
	}
}

// outsideDirUnder returns a fresh path outside the temp directory that does
// not exist: a unique name under outsidePath, so a test can prove nothing was
// created there.
func outsideDirUnder(t *testing.T) string {
	t.Helper()
	base := filepath.Base(t.TempDir())
	return filepath.Join(outsidePath(t), "anjir-gitx-guard-"+base)
}

// writer is one guarded function, called with a repository and a worktree
// directory, so every writer is proved the same way.
type writer struct {
	name string
	call func(repo, dir string) error
}

func writers() []writer {
	return []writer{
		{"AddWorktree", func(repo, dir string) error { return AddWorktree(repo, dir, "t/guard", "main") }},
		{"Land", func(repo, _ string) error { return Land(repo, "t/guard", "main", "guard") }},
		{"RemoveWorktree", func(repo, dir string) error { return RemoveWorktree(repo, dir, "t/guard") }},
		{"CommitAll", func(_ string, dir string) error { _, err := CommitAll(dir, "guard"); return err }},
	}
}

// wantRefusal checks the documented refusal: it names the path and says what
// it refuses.
func wantRefusal(t *testing.T, err error, path string) {
	t.Helper()
	if err == nil {
		t.Fatalf("write to %q was allowed, want the refusal", path)
	}
	msg := err.Error()
	if !strings.Contains(msg, path) {
		t.Fatalf("refusal %q does not name the path %q", msg, path)
	}
	if !strings.Contains(msg, "refusing to write to a git repository outside the temp directory inside a test") {
		t.Fatalf("refusal %q does not carry the documented text", msg)
	}
}

// A test binary must never write a repository outside the temp directory: each
// writer refuses, and the refusal names the path.
func TestWritersRefuseOutsideTempUnderTest(t *testing.T) {
	withUnderTest(t, true)
	outside := outsidePath(t)
	for _, w := range writers() {
		t.Run(w.name, func(t *testing.T) {
			wantRefusal(t, w.call(outside, filepath.Join(outside, "wt")), outside)
		})
	}
}

// A child process a test started is not a test binary, so it marks itself with
// ANJIR_UNDER_TEST=1; the guard must honour that too, or a child that forgot
// its temp repository writes the real one.
func TestWritersRefuseOutsideTempForAChildMarkedUnderTest(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "1")
	outside := outsidePath(t)
	for _, w := range writers() {
		t.Run(w.name, func(t *testing.T) {
			wantRefusal(t, w.call(outside, filepath.Join(outside, "wt")), outside)
		})
	}
}

// The production path is the same code: with the guard off, a writer reaches
// git. Here the repository is a real temp repository, so the write is real.
func TestWritersAllowInsideTemp(t *testing.T) {
	withUnderTest(t, true)
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "t/guard", "main"); err != nil {
		t.Fatalf("AddWorktree inside temp: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if made, err := CommitAll(wt, "change"); err != nil || !made {
		t.Fatalf("CommitAll inside temp = %v, %v", made, err)
	}
	if err := Land(r, "t/guard", "main", "T-56: land"); err != nil {
		t.Fatalf("Land inside temp: %v", err)
	}
	if err := RemoveWorktree(r, wt, "t/guard"); err != nil {
		t.Fatalf("RemoveWorktree inside temp: %v", err)
	}
}

// A temp path that links to a path outside the temp directory is judged by its
// target, so the guard refuses it. The temp base is the resolved one (macOS:
// /var is /private/var) so only resolving the link can tell inside from
// outside here.
func TestWriterRefusesATempSymlinkToOutside(t *testing.T) {
	withUnderTest(t, true)
	outside := outsidePath(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	wantRefusal(t, AddWorktree(link, filepath.Join(t.TempDir(), "wt"), "t/guard", "main"), link)
}

// The read functions run no writing subcommand, so they stay usable on any
// path: here the worktree this test runs in, read only.
func TestReadFunctionsWorkOutsideTemp(t *testing.T) {
	withUnderTest(t, true)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	// On a detached HEAD, as in CI on a tag, CurrentBranch fails by design: only
	// git's own symbolic-ref error is accepted there, never the guard's or another.
	branch, err := CurrentBranch(wd)
	switch {
	case err != nil && strings.Contains(err.Error(), "refusing to write"):
		t.Fatalf("CurrentBranch was refused by the guard: %v", err)
	case err != nil && strings.Contains(err.Error(), "is not a symbolic ref") && detachedHead(t, wd):
		t.Logf("HEAD is detached, CurrentBranch fails as expected: %v", err)
	case err != nil || branch == "":
		t.Fatalf("CurrentBranch = %q, %v", branch, err)
	}
	if _, err := Clean(wd); err != nil {
		t.Fatalf("Clean: %v", err)
	}
	if _, err := DirtyFiles(wd); err != nil {
		t.Fatalf("DirtyFiles: %v", err)
	}
	if _, err := DiffStat(wd, "HEAD", "HEAD"); err != nil {
		t.Fatalf("DiffStat: %v", err)
	}
	if _, err := ChangedFiles(wd, "HEAD"); err != nil {
		t.Fatalf("ChangedFiles: %v", err)
	}
}

// detachedHead reports whether HEAD in repo names no branch.
func detachedHead(t *testing.T, repo string) bool {
	t.Helper()
	ref, err := run(repo, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		t.Fatalf("rev-parse --abbrev-ref HEAD: %v", err)
	}
	return ref == "HEAD"
}

// The worktree directory is guarded on its own: a temp repository with a
// directory outside the temp directory is still refused, because the write
// lands there too.
func TestWorktreeOperationsRefuseADirectoryOutsideTemp(t *testing.T) {
	withUnderTest(t, true)
	outsideDir := outsideDirUnder(t)
	for _, w := range []writer{
		{"AddWorktree", func(repo, dir string) error { return AddWorktree(repo, dir, "t/guard", "main") }},
		{"RemoveWorktree", func(repo, dir string) error { return RemoveWorktree(repo, dir, "t/guard") }},
	} {
		t.Run(w.name, func(t *testing.T) {
			// A broken guard would really create it; leave nothing behind.
			t.Cleanup(func() { _ = os.RemoveAll(outsideDir) })
			r := repo(t)
			wantRefusal(t, w.call(r, outsideDir), outsideDir)
			if _, err := os.Stat(outsideDir); !os.IsNotExist(err) {
				t.Fatalf("%s created %q, want no write there", w.name, outsideDir)
			}
		})
	}
}

// The guard is off outside a test binary and without the marker: the same
// check then allows a path outside the temp directory. The check is the only
// line the writers add, so this proves the production path is not refused.
func TestGuardAllowsOutsideTempWhenNotUnderTest(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	if err := guardWrites(outsidePath(t)); err != nil {
		t.Fatalf("guardWrites outside temp with the guard off = %v, want nil", err)
	}
}

// resolvedTempDir returns the temp directory with its symlinks resolved, so a
// test can compare resolvePath's answer with an exact path.
func resolvedTempDir(t *testing.T) string {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	return base
}

// A dangling link (its target does not exist yet) is followed to that target:
// EvalSymlinks cannot resolve it, so resolvePath reads the link itself and
// judges where a write through it would land.
func TestResolvePathFollowsADanglingLink(t *testing.T) {
	base := resolvedTempDir(t)
	target := filepath.Join(base, "missing")
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	got, err := resolvePath(link)
	if err != nil || got != target {
		t.Fatalf("resolvePath(%q) = %q, %v; want %q", link, got, err, target)
	}
}

// A path that does not exist and is not a link stays itself: resolvePath
// returns the missing path, not its parent directory.
func TestResolvePathKeepsAMissingPath(t *testing.T) {
	base := resolvedTempDir(t)
	missing := filepath.Join(base, "not-yet")
	got, err := resolvePath(missing)
	if err != nil || got != missing {
		t.Fatalf("resolvePath(%q) = %q, %v; want %q", missing, got, err, missing)
	}
}

// A dangling link inside the temp directory whose target is outside it is
// refused by the guard: the write would land at the target, not at the link.
func TestGuardRefusesADanglingLinkToOutside(t *testing.T) {
	withUnderTest(t, true)
	outsideDir := outsideDirUnder(t)
	base := resolvedTempDir(t)
	link := filepath.Join(base, "link")
	if err := os.Symlink(outsideDir, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	wantRefusal(t, guardWrites(link), link)
}
