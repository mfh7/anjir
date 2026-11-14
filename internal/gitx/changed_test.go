package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestChangedFilesListsRenamesAsBothPaths: a rename is a delete and an add,
// so the old path and the new path both appear, and a clean branch lists none.
func TestChangedFilesListsRenamesAsBothPaths(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if files, err := ChangedFiles(wt, "main"); err != nil || files != nil {
		t.Fatalf("clean branch: ChangedFiles = %q, %v; want none", files, err)
	}
	if err := os.MkdirAll(filepath.Join(wt, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "src", "a.go"), []byte("package src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "src/a.go")
	git(t, wt, "commit", "-m", "add src/a.go")
	if err := os.MkdirAll(filepath.Join(wt, "moved"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "mv", "file.txt", "moved/file.txt")
	git(t, wt, "commit", "-m", "rename file.txt")

	files, err := ChangedFiles(wt, "main")
	if err != nil {
		t.Fatalf("ChangedFiles: %v", err)
	}
	want := []string{"file.txt", "moved/file.txt", "src/a.go"}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("ChangedFiles = %q, want %q", files, want)
	}
}

func TestChangedFilesFailsOnUnknownBase(t *testing.T) {
	r := repo(t)
	if _, err := ChangedFiles(r, "no-such-branch"); err == nil {
		t.Fatal("ChangedFiles against a missing base: want an error")
	}
}

// Another task can land on the base while this one runs. Only what this branch
// changed counts: the diff is taken from the merge base, not from the moved tip
// of the base.
func TestChangedFilesIgnoresWhatLandedOnTheBaseMeanwhile(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "mine.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "mine.txt")
	git(t, wt, "commit", "-m", "mine")

	// Meanwhile, another task lands on main.
	if err := os.WriteFile(filepath.Join(r, "theirs.txt"), []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "theirs.txt")
	git(t, r, "commit", "-m", "theirs")

	files, err := ChangedFiles(wt, "main")
	if err != nil {
		t.Fatalf("ChangedFiles: %v", err)
	}
	if want := []string{"mine.txt"}; !reflect.DeepEqual(files, want) {
		t.Fatalf("ChangedFiles = %q, want %q (not the file that landed on main)", files, want)
	}
}
