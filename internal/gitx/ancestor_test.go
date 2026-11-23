package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCommitSHAAndIsAncestor: a short sha resolves to the full one, a rev that
// names no commit is not an error, and a commit counts as an ancestor of main
// only when main holds it.
func TestCommitSHAAndIsAncestor(t *testing.T) {
	r := repo(t)
	base := git(t, r, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("second\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "second")
	tip := git(t, r, "rev-parse", "HEAD")

	sha, ok, err := CommitSHA(r, base[:7])
	if err != nil || !ok {
		t.Fatalf("CommitSHA(%q) = %q, %v, %v; want the base commit", base[:7], sha, ok, err)
	}
	if sha != base {
		t.Fatalf("CommitSHA(%q) = %q, want %q", base[:7], sha, base)
	}
	if len(sha) != 40 {
		t.Fatalf("CommitSHA returned %d hex digits, want 40", len(sha))
	}

	if sha, ok, err := CommitSHA(r, "0000000"); err != nil || ok || sha != "" {
		t.Fatalf("CommitSHA(0000000) = %q, %v, %v; want no commit and no error", sha, ok, err)
	}

	for _, commit := range []string{base, tip} {
		on, err := IsAncestor(r, commit, "main")
		if err != nil || !on {
			t.Fatalf("IsAncestor(%s, main) = %v, %v; want true", commit, on, err)
		}
	}

	git(t, r, "checkout", "-b", "side")
	if err := os.WriteFile(filepath.Join(r, "side.txt"), []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "side.txt")
	git(t, r, "commit", "-m", "side")
	side := git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")

	if on, err := IsAncestor(r, side, "main"); err != nil || on {
		t.Fatalf("IsAncestor(side, main) = %v, %v; want false", on, err)
	}
	if _, err := IsAncestor(r, base, "nope"); err == nil {
		t.Fatal("IsAncestor with a missing branch = nil error, want an error")
	}
}
