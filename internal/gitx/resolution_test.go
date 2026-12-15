package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// resolutionFixture builds a repo with a resolved catch-up merge on branch
// "ticket": f.txt changed on both sides in different hunks, blob.bin changed on
// both sides (the conflict, resolved to bytes that match neither parent),
// onlyside.txt on the upstream side only and ticketonly.txt on the ticket side
// only. It returns the repo, the ticket worktree, the base and the merged sha,
// and the sha of the resolved merge commit.
func resolutionFixture(t *testing.T) (r, wt, base, merged, merge string) {
	t.Helper()
	r = repo(t)
	writeFile(t, r, "f.txt", "one\ntwo\nthree\n")
	if err := os.WriteFile(filepath.Join(r, "blob.bin"), []byte{0, 1}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "base files")
	base = git(t, r, "rev-parse", "HEAD")

	git(t, r, "checkout", "-b", "upstream")
	writeFile(t, r, "f.txt", "upstream\ntwo\nthree\n")
	writeFile(t, r, "onlyside.txt", "upstream side\n")
	if err := os.WriteFile(filepath.Join(r, "blob.bin"), []byte{0x10, 0x11}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "upstream work")
	merged = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")

	wt = filepath.Join(t.TempDir(), "ticket")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	writeFile(t, wt, "f.txt", "one\ntwo\nticket\n")
	writeFile(t, wt, "ticketonly.txt", "ticket side\n")
	if err := os.WriteFile(filepath.Join(wt, "blob.bin"), []byte{0x20, 0x21}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "-A")
	git(t, wt, "commit", "-m", "ticket work")

	if _, err := run(wt, "merge", "--no-ff", merged, "-m", "merge upstream"); err == nil {
		t.Fatal("the fixture's merge: want the blob.bin conflict, got a clean merge")
	}
	if err := os.WriteFile(filepath.Join(wt, "blob.bin"), []byte{0x30, 0x00, 0x32}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "blob.bin")
	git(t, wt, "commit", "--no-edit")
	merge = git(t, wt, "rev-parse", "HEAD")
	return r, wt, base, merged, merge
}

// TestResolutionPathsMergeAndFix: the path set is the merge's combined diff
// (f.txt and the resolved blob.bin, not the one-side-only files) plus the paths
// of a fix commit after it, and the merge found is the one whose second parent
// is the merged sha even when a newer merge follows it.
func TestResolutionPathsMergeAndFix(t *testing.T) {
	_, wt, base, merged, merge := resolutionFixture(t)

	found, err := mergeCommitOf(wt, base, merged)
	if err != nil || found != merge {
		t.Fatalf("mergeCommitOf = %q, %v; want %q", found, err, merge)
	}
	paths, err := ResolutionPaths(wt, base, merged)
	if err != nil {
		t.Fatalf("ResolutionPaths: %v", err)
	}
	have := pathSet(paths)
	for _, want := range []string{"f.txt", "blob.bin"} {
		if !have[want] {
			t.Fatalf("ResolutionPaths = %q, want %s", paths, want)
		}
	}
	for _, want := range []string{"onlyside.txt", "ticketonly.txt"} {
		if have[want] {
			t.Fatalf("ResolutionPaths = %q, must not hold the one-side-only %s", paths, want)
		}
	}

	// A fix commit after the merge, then a second merge whose second parent is
	// not merged: the first matching rev-list line is still the ticket's merge.
	writeFile(t, wt, "fix.txt", "fix\n")
	git(t, wt, "add", "fix.txt")
	git(t, wt, "commit", "-m", "fix the resolution")
	git(t, wt, "checkout", "-b", "sidework")
	writeFile(t, wt, "sidework.txt", "sidework\n")
	git(t, wt, "add", "sidework.txt")
	git(t, wt, "commit", "-m", "sidework")
	git(t, wt, "checkout", "ticket")
	if _, err := run(wt, "merge", "--no-ff", "sidework", "-m", "merge sidework"); err != nil {
		t.Fatalf("the second merge: %v", err)
	}

	found, err = mergeCommitOf(wt, base, merged)
	if err != nil || found != merge {
		t.Fatalf("mergeCommitOf with a newer merge = %q, %v; want %q", found, err, merge)
	}
	paths, err = ResolutionPaths(wt, base, merged)
	if err != nil {
		t.Fatalf("ResolutionPaths on the child tip: %v", err)
	}
	have = pathSet(paths)
	if !have["f.txt"] || !have["fix.txt"] {
		t.Fatalf("ResolutionPaths on the child tip = %q, want f.txt and the fix-only fix.txt", paths)
	}
	if have["onlyside.txt"] {
		t.Fatalf("ResolutionPaths on the child tip = %q, must not hold onlyside.txt", paths)
	}
}

// pathSet turns a path list into a lookup set.
func pathSet(paths []string) map[string]bool {
	set := make(map[string]bool, len(paths))
	for _, path := range paths {
		set[path] = true
	}
	return set
}

// TestResolutionNoMergeFoundIsNamedError: a branch with no merge of the merged
// sha is the named error, never paths and never nil, and a historical merge
// already on the base is not read.
func TestResolutionNoMergeFoundIsNamedError(t *testing.T) {
	t.Run("plain branch", func(t *testing.T) {
		r := repo(t)
		base := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "-b", "upstream")
		writeFile(t, r, "upstream.txt", "upstream\n")
		git(t, r, "add", "upstream.txt")
		git(t, r, "commit", "-m", "upstream work")
		merged := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		wt := filepath.Join(t.TempDir(), "ticket")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		writeFile(t, wt, "ticket.txt", "ticket\n")
		git(t, wt, "add", "ticket.txt")
		git(t, wt, "commit", "-m", "ticket work")

		paths, err := ResolutionPaths(wt, base, merged)
		want := fmt.Sprintf("gitx: no merge of %s found in %s..HEAD: no merge found", merged, base)
		if err == nil || !errors.Is(err, ErrNoMergeFound) || err.Error() != want {
			t.Fatalf("ResolutionPaths with no merge = %q, %v; want the named error", paths, err)
		}
		if paths != nil {
			t.Fatalf("ResolutionPaths with no merge = %q, want nil paths", paths)
		}
	})

	t.Run("historical merge on the base", func(t *testing.T) {
		r := repo(t)
		git(t, r, "checkout", "-b", "side")
		writeFile(t, r, "side.txt", "side\n")
		git(t, r, "add", "side.txt")
		git(t, r, "commit", "-m", "side work")
		merged := git(t, r, "rev-parse", "HEAD")
		git(t, r, "checkout", "main")
		git(t, r, "merge", "--no-ff", "side", "-m", "historical merge")
		base := git(t, r, "rev-parse", "HEAD")

		wt := filepath.Join(t.TempDir(), "ticket")
		if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		writeFile(t, wt, "ticket.txt", "ticket\n")
		git(t, wt, "add", "ticket.txt")
		git(t, wt, "commit", "-m", "ticket work")

		paths, err := ResolutionPaths(wt, base, merged)
		want := fmt.Sprintf("gitx: no merge of %s found in %s..HEAD: no merge found", merged, base)
		if err == nil || !errors.Is(err, ErrNoMergeFound) || err.Error() != want {
			t.Fatalf("ResolutionPaths over a historical merge = %q, %v; want the named error", paths, err)
		}
		if paths != nil {
			t.Fatalf("ResolutionPaths over a historical merge = %q, want nil paths", paths)
		}
	})
}

// TestResolutionLinesByFileCounts: the counts come from git diff --numstat
// against the merge's first parent, restricted to the resolution set; a binary
// path counts 0 and a one-side-only file is kept out.
//
// Stated limit: the diff is <P1> HEAD, so the count of a selected file also
// holds the upstream's non-conflict hunks in that file (f.txt here).
func TestResolutionLinesByFileCounts(t *testing.T) {
	_, wt, base, merged, merge := resolutionFixture(t)
	writeFile(t, wt, "fix.txt", "fix\n")
	git(t, wt, "add", "fix.txt")
	git(t, wt, "commit", "-m", "fix the resolution")

	got, err := ResolutionLinesByFile(wt, base, merged)
	if err != nil {
		t.Fatalf("ResolutionLinesByFile: %v", err)
	}
	p1 := git(t, wt, "rev-parse", merge+"^1")
	for _, name := range []string{"f.txt", "fix.txt"} {
		line := git(t, wt, "diff", "--numstat", p1, "HEAD", "--", name)
		added, deleted, ok := numstatCounts(line)
		if !ok {
			t.Fatalf("numstat line of %s = %q, want two counts", name, line)
		}
		if got[name] != added+deleted {
			t.Fatalf("ResolutionLinesByFile[%q] = %d, want %d from git", name, got[name], added+deleted)
		}
	}
	if n, ok := got["blob.bin"]; !ok || n != 0 {
		t.Fatalf("ResolutionLinesByFile[blob.bin] = %d, %v; want a binary 0", n, ok)
	}
	for _, name := range []string{"onlyside.txt", "ticketonly.txt"} {
		if _, ok := got[name]; ok {
			t.Fatalf("ResolutionLinesByFile = %v, must not count the one-side-only %s", got, name)
		}
	}
}

// TestHasMergeRead: true on the merge branch, false on a plain branch, and a
// git failure is an error, not a false answer.
func TestHasMergeRead(t *testing.T) {
	_, wt, base, merged, _ := resolutionFixture(t)
	if ok, err := HasMerge(wt, base, merged); err != nil || !ok {
		t.Fatalf("HasMerge on the merge branch = %v, %v; want true", ok, err)
	}

	r := repo(t)
	base = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "-b", "upstream")
	writeFile(t, r, "upstream.txt", "upstream\n")
	git(t, r, "add", "upstream.txt")
	git(t, r, "commit", "-m", "upstream work")
	merged = git(t, r, "rev-parse", "HEAD")
	git(t, r, "checkout", "main")
	if ok, err := HasMerge(r, base, merged); err != nil || ok {
		t.Fatalf("HasMerge on a plain branch = %v, %v; want false", ok, err)
	}

	bin := t.TempDir()
	script := "#!/bin/sh\necho 'fatal: cannot read objects' >&2\nexit 128\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if ok, err := HasMerge(r, base, merged); err == nil || ok || !strings.Contains(err.Error(), "git rev-list --merges --parents") {
		t.Fatalf("HasMerge on a failing git = %v, %v; want an error naming git rev-list", ok, err)
	}
}

// TestResolutionEntryChecks: every sha argument of the resolution reads is
// refused at entry unless it is a full hex object id, so a ref name or an
// option-shaped string never reaches git.
func TestResolutionEntryChecks(t *testing.T) {
	r := repo(t)
	sha := git(t, r, "rev-parse", "HEAD")
	for _, call := range []struct {
		name string
		err  func() error
		want string
	}{
		{"resolution base", func() error { _, err := ResolutionPaths(r, "main", sha); return err },
			`resolution base: "main" is not a full hex object id`},
		{"resolution merged", func() error { _, err := ResolutionLinesByFile(r, sha, "-h"); return err },
			`resolution merged: "-h" is not a full hex object id`},
		{"has merge base", func() error { _, err := HasMerge(r, "", sha); return err },
			`has merge base: "" is not a full hex object id`},
		{"has merge merged", func() error { _, err := HasMerge(r, sha, "HEAD"); return err },
			`has merge merged: "HEAD" is not a full hex object id`},
	} {
		if err := call.err(); err == nil || err.Error() != call.want {
			t.Fatalf("%s = %v, want %q", call.name, err, call.want)
		}
	}
}
