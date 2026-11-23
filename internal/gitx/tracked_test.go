package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// trackedWrite writes a repository-relative file, creating its directories.
func trackedWrite(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// TestTrackedFile: a committed file is tracked, and the same name is not
// tracked until git adds it.
func TestTrackedFile(t *testing.T) {
	r := repo(t)
	if ok, err := Tracked(r, "file.txt"); err != nil || !ok {
		t.Fatalf("Tracked(committed file) = %v, %v; want true, nil", ok, err)
	}
	trackedWrite(t, r, "new.txt", "new\n")
	if ok, err := Tracked(r, "new.txt"); err != nil || ok {
		t.Fatalf("Tracked(file before git add) = %v, %v; want false, nil", ok, err)
	}
	git(t, r, "add", "new.txt")
	if ok, err := Tracked(r, "new.txt"); err != nil || !ok {
		t.Fatalf("Tracked(staged file) = %v, %v; want true, nil", ok, err)
	}
}

// TestTrackedDirectory: a directory counts as tracked when one tracked file
// sits under it, so an untracked neighbour does not hide it.
func TestTrackedDirectory(t *testing.T) {
	r := repo(t)
	trackedWrite(t, r, "pkg/tracked.go", "package pkg\n")
	commitAllIn(t, r, "tracked file")
	trackedWrite(t, r, "pkg/untracked.go", "package pkg\n")
	if ok, err := Tracked(r, "pkg"); err != nil || !ok {
		t.Fatalf("Tracked(dir with one tracked file) = %v, %v; want true, nil", ok, err)
	}
	trackedWrite(t, r, "scratch/one.go", "package scratch\n")
	trackedWrite(t, r, "scratch/two.go", "package scratch\n")
	if ok, err := Tracked(r, "scratch"); err != nil || ok {
		t.Fatalf("Tracked(dir with only untracked files) = %v, %v; want false, nil", ok, err)
	}
}

// TestTrackedUntrackedAndIgnored: an untracked file, a file .git/info/exclude
// lists and a file a committed .gitignore matches are all untracked, though
// each one sits in the checkout.
func TestTrackedUntrackedAndIgnored(t *testing.T) {
	r := repo(t)
	trackedWrite(t, r, ".gitignore", "ignored.go\n")
	git(t, r, "add", ".gitignore")
	git(t, r, "commit", "-m", "gitignore")
	trackedWrite(t, r, "untracked.go", "package p\n")
	trackedWrite(t, r, "excluded.go", "package p\n")
	if err := os.WriteFile(filepath.Join(r, ".git", "info", "exclude"), []byte("excluded.go\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trackedWrite(t, r, "ignored.go", "package p\n")
	for _, p := range []string{"untracked.go", "excluded.go", "ignored.go"} {
		if _, err := os.Stat(filepath.Join(r, filepath.FromSlash(p))); err != nil {
			t.Fatalf("%s is not in the checkout: %v", p, err)
		}
		if ok, err := Tracked(r, p); err != nil || ok {
			t.Errorf("Tracked(%s) = %v, %v; want false, nil", p, ok, err)
		}
	}
}

// TestTrackedLiteralPathspec: a name with a "*" is read as a name, so it
// matches nothing; neither does pathspec magic.
func TestTrackedLiteralPathspec(t *testing.T) {
	r := repo(t)
	trackedWrite(t, r, "ab.go", "package p\n")
	commitAllIn(t, r, "ab")
	for _, p := range []string{"a*.go", ":(glob)a*"} {
		if ok, err := Tracked(r, p); err != nil || ok {
			t.Errorf("Tracked(%q) = %v, %v; want false, nil", p, ok, err)
		}
	}
}

// TestTrackedNotARepo: git cannot answer outside a repository, so Tracked
// returns the error instead of a quiet false.
func TestTrackedNotARepo(t *testing.T) {
	dir := t.TempDir()
	ok, err := Tracked(dir, "file.txt")
	if err == nil {
		t.Fatal("Tracked outside a repository returned no error")
	}
	if ok {
		t.Error("Tracked outside a repository = true, want false")
	}
	if !strings.Contains(err.Error(), "ls-files") {
		t.Errorf("error = %q, want one naming ls-files", err)
	}
}
