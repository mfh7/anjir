package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestModifiedFilesSinceMergeBase: only a path that existed at the merge base
// and still exists at HEAD is listed, so an added, deleted or renamed one is not.
func TestModifiedFilesSinceMergeBase(t *testing.T) {
	r := repo(t)
	for _, name := range []string{"gone.txt", "ren.txt"} {
		if err := os.WriteFile(filepath.Join(r, name), []byte("base\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, r, "add", "gone.txt", "ren.txt")
	git(t, r, "commit", "-m", "base files")

	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}

	// Another task lands a test file on the base after the fork.
	if err := os.WriteFile(filepath.Join(r, "late_test.go"), []byte("package late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "late_test.go")
	git(t, r, "commit", "-m", "late test on main")

	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "added.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "late_test.go"), []byte("package late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "file.txt", "added.txt", "late_test.go")
	git(t, wt, "rm", "gone.txt")
	git(t, wt, "mv", "ren.txt", "moved.txt")
	git(t, wt, "commit", "-m", "branch work")

	files, err := ModifiedFiles(wt, "main")
	if err != nil {
		t.Fatalf("ModifiedFiles: %v", err)
	}
	if want := []string{"file.txt"}; !reflect.DeepEqual(files, want) {
		t.Fatalf("ModifiedFiles = %q, want %q", files, want)
	}
}
