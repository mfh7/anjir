package gitx

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// conflictRepo builds a repo whose main and upstream branches change file.txt
// differently and returns the upstream sha; main is checked out on the conflict.
func conflictRepo(t *testing.T) (dir, merged string) {
	t.Helper()
	r := repo(t)
	git(t, r, "checkout", "-b", "upstream")
	writeFile(t, r, "file.txt", "upstream\n")
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "upstream change")
	merged = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")
	writeFile(t, r, "file.txt", "main\n")
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "main change")
	return r, merged
}

// TestMergeIntoOutcomes pins the five outcomes of a merge and the entry
// refusal of a revision that is not a full hex object id.
func TestMergeIntoOutcomes(t *testing.T) {
	t.Run("conflict", func(t *testing.T) {
		r, merged := conflictRepo(t)
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto on a conflict: %v, want a nil error", err)
		}
		head, present, err := MergeHead(r)
		if err != nil || !present || head != merged {
			t.Fatalf("MergeHead = %q, %v, %v; want %q present", head, present, err, merged)
		}
		paths, err := UnmergedPaths(r)
		if err != nil || len(paths) != 1 || paths[0] != "file.txt" {
			t.Fatalf("UnmergedPaths = %q, %v; want file.txt", paths, err)
		}
		if status := git(t, r, "status", "--porcelain"); !strings.Contains(status, "UU file.txt") {
			t.Fatalf("status = %q, want UU file.txt", status)
		}
	})

	t.Run("clean", func(t *testing.T) {
		r := repo(t)
		git(t, r, "checkout", "-b", "upstream")
		writeFile(t, r, "new.txt", "new\n")
		git(t, r, "add", "new.txt")
		git(t, r, "commit", "-m", "upstream work")
		merged := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto on a clean merge: %v", err)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after a clean merge = %v, %v", clean, err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead after a clean merge = %v, %v; want absent", present, err)
		}
	})

	t.Run("already up to date", func(t *testing.T) {
		r := repo(t)
		merged := git(t, r, "rev-parse", "HEAD")
		writeFile(t, r, "later.txt", "later\n")
		git(t, r, "add", "later.txt")
		git(t, r, "commit", "-m", "later")
		before := git(t, r, "rev-parse", "HEAD")
		err := MergeInto(r, merged)
		if err == nil {
			t.Fatal("MergeInto on an already merged sha: want a refusal, got nil")
		}
		if strings.Contains(err.Error(), "\n") {
			t.Fatalf("the refusal = %q, want one line", err)
		}
		if got := git(t, r, "rev-parse", "HEAD"); got != before {
			t.Fatalf("HEAD moved to %s despite the refusal, want %s", got, before)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after the refusal = %v, %v", clean, err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead after the refusal = %v, %v; want absent", present, err)
		}
	})

	t.Run("fast-forward", func(t *testing.T) {
		r := repo(t)
		base := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "upstream")
		writeFile(t, r, "new.txt", "new\n")
		git(t, r, "add", "new.txt")
		git(t, r, "commit", "-m", "ahead")
		merged := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		// main is the base, the ancestor of merged: a plain merge would move
		// the tip; --no-ff must land a merge commit with two parents instead.
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto on a fast-forward: %v", err)
		}
		got := git(t, r, "log", "-1", "--pretty=%P", "HEAD")
		if want := base + " " + merged; got != want {
			t.Fatalf("the merge commit's parents = %q, want %q", got, want)
		}
	})

	t.Run("other failure", func(t *testing.T) {
		r := repo(t)
		missing := strings.Repeat("d", 40)
		err := MergeInto(r, missing)
		if err == nil || !strings.Contains(err.Error(), "not something we can merge") {
			t.Fatalf("MergeInto on an unknown full sha = %v, want the git refusal", err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead after the failure = %v, %v; want absent", present, err)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after the failure = %v, %v", clean, err)
		}
	})

	t.Run("non-hex rev", func(t *testing.T) {
		r := repo(t)
		err := MergeInto(r, "--help")
		if err == nil || err.Error() != `merge rev: "--help" is not a full hex object id` {
			t.Fatalf("MergeInto(--help) = %v, want the entry refusal", err)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after the entry refusal = %v, %v", clean, err)
		}
	})
}

// TestUnmergedPathsRead: the read lists the conflicted path while unmerged and
// nothing after the resolve.
func TestUnmergedPathsRead(t *testing.T) {
	r, merged := conflictRepo(t)
	if err := MergeInto(r, merged); err != nil {
		t.Fatalf("MergeInto: %v", err)
	}
	paths, err := UnmergedPaths(r)
	if err != nil || len(paths) != 1 || paths[0] != "file.txt" {
		t.Fatalf("UnmergedPaths = %q, %v; want file.txt", paths, err)
	}
	writeFile(t, r, "file.txt", "resolved\n")
	git(t, r, "add", "file.txt")
	paths, err = UnmergedPaths(r)
	if err != nil || len(paths) != 0 {
		t.Fatalf("UnmergedPaths after the resolve = %q, %v; want none", paths, err)
	}
}

// TestMergeHeadRead: absent, one sha, several lines, and gone after an abort
// and after the resolve commit.
func TestMergeHeadRead(t *testing.T) {
	t.Run("absent", func(t *testing.T) {
		r := repo(t)
		if sha, present, err := MergeHead(r); err != nil || present || sha != "" {
			t.Fatalf("MergeHead = %q, %v, %v; want absent", sha, present, err)
		}
	})

	t.Run("one sha", func(t *testing.T) {
		r, merged := conflictRepo(t)
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto: %v", err)
		}
		sha, present, err := MergeHead(r)
		if err != nil || !present || sha != merged {
			t.Fatalf("MergeHead = %q, %v, %v; want %q present", sha, present, err, merged)
		}
	})

	t.Run("two lines", func(t *testing.T) {
		r := repo(t)
		path := git(t, r, "rev-parse", "--git-path", "MERGE_HEAD")
		body := strings.Repeat("a", 40) + "\n" + strings.Repeat("b", 40) + "\n"
		writeFile(t, r, path, body)
		sha, present, err := MergeHead(r)
		if err != nil || !present || sha != "" {
			t.Fatalf("MergeHead of a two-line file = %q, %v, %v; want present with no sha", sha, present, err)
		}
	})

	t.Run("gone after abort", func(t *testing.T) {
		r, merged := conflictRepo(t)
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto: %v", err)
		}
		git(t, r, "merge", "--abort")
		if sha, present, err := MergeHead(r); err != nil || present || sha != "" {
			t.Fatalf("MergeHead after the abort = %q, %v, %v; want absent", sha, present, err)
		}
	})

	t.Run("gone after the resolve commit", func(t *testing.T) {
		r, merged := conflictRepo(t)
		if err := MergeInto(r, merged); err != nil {
			t.Fatalf("MergeInto: %v", err)
		}
		writeFile(t, r, "file.txt", "resolved\n")
		git(t, r, "add", "file.txt")
		git(t, r, "commit", "-m", "resolve")
		if sha, present, err := MergeHead(r); err != nil || present || sha != "" {
			t.Fatalf("MergeHead after the resolve = %q, %v, %v; want absent", sha, present, err)
		}
	})
}

// TestMergeIntoReadsTimeout: each bounded entry fails naming the git command it
// runs first when the bound has already passed. No sleep, no per-command bound.
func TestMergeIntoReadsTimeout(t *testing.T) {
	old := mergeReadTimeout
	mergeReadTimeout = time.Nanosecond
	t.Cleanup(func() { mergeReadTimeout = old })

	t.Run("merge", func(t *testing.T) {
		r := repo(t)
		writeFile(t, r, "new.txt", "new\n")
		git(t, r, "add", "new.txt")
		git(t, r, "commit", "-m", "ahead")
		merged := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		err := MergeInto(r, merged)
		if err == nil || err.Error() != fmt.Sprintf("git merge --no-ff %s: timed out after 1ns", merged) {
			t.Fatalf("MergeInto under the bound = %v, want the timeout naming git merge --no-ff", err)
		}
	})

	t.Run("resolution lines", func(t *testing.T) {
		r := repo(t)
		sha := git(t, r, "rev-parse", "HEAD")
		_, err := ResolutionLinesByFile(r, sha, sha)
		if err == nil || err.Error() != fmt.Sprintf("git rev-list --merges --parents %s..HEAD: timed out after 1ns", sha) {
			t.Fatalf("ResolutionLinesByFile under the bound = %v, want the timeout naming git rev-list", err)
		}
	})

	t.Run("has merge", func(t *testing.T) {
		r := repo(t)
		sha := git(t, r, "rev-parse", "HEAD")
		_, err := HasMerge(r, sha, sha)
		if err == nil || err.Error() != fmt.Sprintf("git rev-list --merges --parents %s..HEAD: timed out after 1ns", sha) {
			t.Fatalf("HasMerge under the bound = %v, want the timeout naming git rev-list", err)
		}
	})
}

// TestUnmergedPathsCap: the read returns every conflicted path raw, and the
// presentation keeps the first 20 and counts the rest.
func TestUnmergedPathsCap(t *testing.T) {
	r := repo(t)
	const files = 25
	for i := range files {
		writeFile(t, r, fmt.Sprintf("f%02d.txt", i), "base\n")
	}
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "files")
	git(t, r, "checkout", "-b", "upstream")
	for i := range files {
		writeFile(t, r, fmt.Sprintf("f%02d.txt", i), "upstream\n")
	}
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "upstream changes")
	merged := git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")
	for i := range files {
		writeFile(t, r, fmt.Sprintf("f%02d.txt", i), "main\n")
	}
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "main changes")

	if err := MergeInto(r, merged); err != nil {
		t.Fatalf("MergeInto on a 25-path conflict: %v, want a nil error", err)
	}
	paths, err := UnmergedPaths(r)
	if err != nil || len(paths) != files {
		t.Fatalf("UnmergedPaths = %d paths, %v; want all %d raw", len(paths), err, files)
	}
	want := strings.Join(paths[:unmergedPathsShown], ", ") + fmt.Sprintf(", and %d more", files-unmergedPathsShown)
	if got := UnmergedPathsText(paths); got != want {
		t.Fatalf("UnmergedPathsText = %q, want %q", got, want)
	}
	if got := UnmergedPathsText(paths); !strings.Contains(got, "and 5 more") {
		t.Fatalf("UnmergedPathsText = %q, want and 5 more", got)
	}
}
