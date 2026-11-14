package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

func commitFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-m", name)
}

// TestDescribeForms: the short sha without a tag, the tag on the tagged commit,
// and "<tag>+N" after it.
func TestDescribeForms(t *testing.T) {
	r := repo(t)
	sha := git(t, r, "rev-parse", "--short=7", "HEAD")
	d, err := Describe(r)
	if err != nil || d.Version != sha || d.Sha != sha || len(sha) != 7 {
		t.Fatalf("no tag: Describe = %+v, %v; want sha %q", d, err, sha)
	}
	git(t, r, "tag", "v1.2.0")
	if d, err := Describe(r); err != nil || d.Version != "v1.2.0" || d.Sha != sha {
		t.Fatalf("on the tag: Describe = %+v, %v; want v1.2.0", d, err)
	}
	commitFile(t, r, "a.txt")
	commitFile(t, r, "b.txt")
	if d, err := Describe(r); err != nil || d.Version != "v1.2.0+2" {
		t.Fatalf("after the tag: Describe = %+v, %v; want v1.2.0+2", d, err)
	}
}

func TestDescribeNotARepository(t *testing.T) {
	if _, err := Describe(t.TempDir()); err == nil {
		t.Fatal("Describe outside a repository: want an error")
	}
}

// TestAheadBehind: no upstream means none, no error; with an upstream the
// counts follow the commits on each side.
func TestAheadBehind(t *testing.T) {
	r := repo(t)
	if a, b, ok, err := AheadBehind(r); err != nil || ok || a != 0 || b != 0 {
		t.Fatalf("no upstream: = %d, %d, %v, %v; want 0, 0, false, nil", a, b, ok, err)
	}
	remote := filepath.Join(t.TempDir(), "remote.git")
	git(t, r, "init", "--bare", "-b", "main", remote)
	git(t, r, "remote", "add", "origin", remote)
	git(t, r, "push", "-u", "origin", "main")
	if a, b, ok, err := AheadBehind(r); err != nil || !ok || a != 0 || b != 0 {
		t.Fatalf("in sync: = %d, %d, %v, %v; want 0, 0, true, nil", a, b, ok, err)
	}
	commitFile(t, r, "a.txt")
	commitFile(t, r, "b.txt")
	if a, b, ok, err := AheadBehind(r); err != nil || !ok || a != 2 || b != 0 {
		t.Fatalf("ahead: = %d, %d, %v, %v; want 2, 0, true, nil", a, b, ok, err)
	}
	// Behind: push the two commits, then move the branch back past them.
	git(t, r, "push", "origin", "main")
	git(t, r, "reset", "--hard", "HEAD~2")
	commitFile(t, r, "c.txt")
	if a, b, ok, err := AheadBehind(r); err != nil || !ok || a != 1 || b != 2 {
		t.Fatalf("diverged: = %d, %d, %v, %v; want 1, 2, true, nil", a, b, ok, err)
	}
}
