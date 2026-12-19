package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// commitOn writes a file on the checked-out branch and commits it, returning
// the commit's sha.
func commitOn(t *testing.T, r, name, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r, name), []byte(text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", name)
	git(t, r, "commit", "-m", "add "+name)
	return git(t, r, "rev-parse", "HEAD")
}

// TestCreateBranchKeepsOwnCommits: a branch created at a task tip holds the
// task's own commits, same shas, same messages, and the base does not move.
func TestCreateBranchKeepsOwnCommits(t *testing.T) {
	r := repo(t)
	mainSHA := git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "-b", "t/1-work")
	commitOn(t, r, "a.txt", "first")
	second := commitOn(t, r, "b.txt", "second")
	if err := CreateBranch(r, "feature/carried", second); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if got := git(t, r, "rev-parse", "feature/carried"); got != second {
		t.Fatalf("branch tip = %s, want the task tip %s", got, second)
	}
	logs := git(t, r, "log", "--format=%s", "main..feature/carried")
	if want := "add b.txt\nadd a.txt"; logs != want {
		t.Fatalf("branch commits = %q, want the task's own commits %q", logs, want)
	}
	if got := git(t, r, "rev-parse", "main"); got != mainSHA {
		t.Fatalf("main moved to %s, want %s", got, mainSHA)
	}
}

// TestCreateBranchRefusals: an existing branch, an invalid name and an empty
// commit are refused, and no ref moves.
func TestCreateBranchRefusals(t *testing.T) {
	r := repo(t)
	mainSHA := git(t, r, "rev-parse", "HEAD")
	if err := CreateBranch(r, "main", mainSHA); !errors.Is(err, ErrBranchExists) {
		t.Fatalf("CreateBranch(main) = %v, want ErrBranchExists", err)
	}
	for _, name := range []string{"bad name", "x/", "bad..name", "~tilde", ""} {
		if err := CreateBranch(r, name, mainSHA); err == nil {
			t.Errorf("CreateBranch(%q) = nil, want a refusal", name)
		}
	}
	if err := CreateBranch(r, "feature/ok", ""); err == nil {
		t.Error("CreateBranch with an empty commit = nil, want a refusal")
	}
	if exists, err := BranchExists(r, "feature/ok"); err != nil || exists {
		t.Fatalf("BranchExists(feature/ok) = %v, %v, want absent", exists, err)
	}
	if got := git(t, r, "rev-parse", "main"); got != mainSHA {
		t.Fatalf("main moved to %s, want %s", got, mainSHA)
	}
}

// TestBranchExistsAndValidName: BranchExists answers local branches, and
// ValidBranchName accepts slash names and refuses blank ones.
func TestBranchExistsAndValidName(t *testing.T) {
	r := repo(t)
	if ok, err := BranchExists(r, "main"); err != nil || !ok {
		t.Fatalf("BranchExists(main) = %v, %v, want present", ok, err)
	}
	if ok, err := BranchExists(r, "no/such-branch"); err != nil || ok {
		t.Fatalf("BranchExists(no/such-branch) = %v, %v, want absent", ok, err)
	}
	if err := ValidBranchName(r, "feature/a-1_2"); err != nil {
		t.Fatalf("ValidBranchName(feature/a-1_2) = %v, want nil", err)
	}
	if err := ValidBranchName(r, "two words"); err == nil {
		t.Fatal("ValidBranchName(two words) = nil, want a refusal")
	}
	// Names git branch itself refuses although a bare ref check accepts
	// them, or that git expands to another name.
	for _, name := range []string{"HEAD", "-bad", "-", "--branch", "@{-1}"} {
		if err := ValidBranchName(r, name); err == nil {
			t.Errorf("ValidBranchName(%q) = nil, want a refusal", name)
		}
	}
}
