package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDirtyFilesNamesWhatMakesTheRepoDirty covers the guard's question against a
// real repository: a clean checkout lists nothing, and an untracked, a modified
// and a staged file are each named.
func TestDirtyFilesNamesWhatMakesTheRepoDirty(t *testing.T) {
	r := repo(t)

	files, err := DirtyFiles(r)
	if err != nil || len(files) != 0 {
		t.Fatalf("clean repo: DirtyFiles = %q, %v; want none", files, err)
	}

	// Untracked, including a file under a new directory.
	if err := os.MkdirAll(filepath.Join(r, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "docs", "new.md"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if files, err := DirtyFiles(r); err != nil || !strings.Contains(strings.Join(files, ","), "docs/new.md") {
		t.Fatalf("untracked file: DirtyFiles = %q, %v; want docs/new.md", files, err)
	}

	// Modified and not staged.
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err = DirtyFiles(r)
	if err != nil {
		t.Fatalf("DirtyFiles: %v", err)
	}
	got := strings.Join(files, ",")
	if !strings.Contains(got, "file.txt") || !strings.Contains(got, "docs/new.md") {
		t.Fatalf("modified file: DirtyFiles = %q, want file.txt and docs/new.md", files)
	}

	// Staged.
	if err := os.WriteFile(filepath.Join(r, "staged.txt"), []byte("staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "staged.txt")
	if files, err := DirtyFiles(r); err != nil || !strings.Contains(strings.Join(files, ","), "staged.txt") {
		t.Fatalf("staged file: DirtyFiles = %q, %v; want staged.txt", files, err)
	}
	if clean, err := Clean(r); err != nil || clean {
		t.Fatalf("Clean = %v, %v; want dirty", clean, err)
	}

	git(t, r, "reset", "--hard")
	if err := os.RemoveAll(filepath.Join(r, "docs")); err != nil {
		t.Fatal(err)
	}
	if files, err := DirtyFiles(r); err != nil || len(files) != 0 {
		t.Fatalf("back to clean: DirtyFiles = %q, %v; want none", files, err)
	}
}

// TestDirtyFilesNamesTheWorktreeOfACheckout: the guard's question can be asked
// of a worktree, where an uncommitted edit is a dirty answer too.
func TestDirtyFilesInAWorktree(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if files, err := DirtyFiles(wt); err != nil || len(files) != 0 {
		t.Fatalf("clean worktree: DirtyFiles = %q, %v; want none", files, err)
	}
	if err := os.WriteFile(filepath.Join(wt, "stray.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if files, err := DirtyFiles(wt); err != nil || strings.Join(files, ",") != "stray.txt" {
		t.Fatalf("DirtyFiles = %q, %v; want [stray.txt]", files, err)
	}
}

// TestDirtyFilesNamesTheNewPathOfARename: git reports a staged rename as
// "R  old -> new"; the path that exists now is the one the guard names.
func TestDirtyFilesNamesTheNewPathOfARename(t *testing.T) {
	r := repo(t)
	git(t, r, "mv", "file.txt", "renamed.txt")
	files, err := DirtyFiles(r)
	if err != nil {
		t.Fatalf("DirtyFiles: %v", err)
	}
	if strings.Join(files, ",") != "renamed.txt" {
		t.Fatalf("DirtyFiles = %q, want [renamed.txt]", files)
	}
}

// TestDirtyFilesKeepsAOneCharacterPath: an untracked file named "a" makes a
// porcelain line of exactly four bytes ("?? a"). The short-line check must keep
// lines of that length, so the file is still named.
func TestDirtyFilesKeepsAOneCharacterPath(t *testing.T) {
	r := repo(t)
	if err := os.WriteFile(filepath.Join(r, "a"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := DirtyFiles(r)
	if err != nil {
		t.Fatalf("DirtyFiles: %v", err)
	}
	if strings.Join(files, ",") != "a" {
		t.Fatalf("DirtyFiles = %q, want [a]", files)
	}
}
