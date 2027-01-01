package gitx

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// status reads the working tree's state without letting git rewrite .git/index:
// a plain status refreshes the stat data of the index file, and the tests
// around the primitives assert those bytes stay as they are.
func status(t *testing.T, dir string) string {
	t.Helper()
	return git(t, dir, "--no-optional-locks", "status", "--porcelain")
}

// indexBytes is the raw content of the index file of dir.
func indexBytes(t *testing.T, dir string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatalf("read the index: %v", err)
	}
	return data
}

// writeFile writes name in dir.
func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// applyCall runs one ApplyTree and proves the index file's bytes are the same
// right after it. The two index reads sit around the one call, with no other
// git command between them.
func applyCall(t *testing.T, repo, from, tree string) ([]string, error) {
	t.Helper()
	before := indexBytes(t, repo)
	files, err := ApplyTree(repo, from, tree)
	after := indexBytes(t, repo)
	if !bytes.Equal(before, after) {
		t.Fatal("ApplyTree changed the index file")
	}
	return files, err
}

// workTreeCall runs one WorkTreeTree with the index file's bytes read right
// before and right after it, and no other git command between them.
func workTreeCall(t *testing.T, repo string) (string, error) {
	t.Helper()
	before := indexBytes(t, repo)
	tree, err := WorkTreeTree(repo)
	after := indexBytes(t, repo)
	if !bytes.Equal(before, after) {
		t.Fatal("WorkTreeTree changed the index file")
	}
	return tree, err
}

// workTreeProbe also proves the status line is the same around the call.
func workTreeProbe(t *testing.T, repo string) (string, error) {
	t.Helper()
	before := status(t, repo)
	tree, err := workTreeCall(t, repo)
	if after := status(t, repo); after != before {
		t.Fatalf("WorkTreeTree changed the status: %q -> %q", before, after)
	}
	return tree, err
}

// fiveChanges commits a parent and a target whose diff covers a modified, an
// added, a deleted, a binary and a mode-changed file, then resets the checkout
// to the parent. It returns the parent commit and the target tree.
func fiveChanges(t *testing.T, dir string) (parent, tree string) {
	t.Helper()
	writeFile(t, dir, "gone.txt", "gone\n")
	writeFile(t, dir, "script.sh", "#!/bin/sh\necho hi\n")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "parent")
	parent = git(t, dir, "rev-parse", "HEAD")

	writeFile(t, dir, "file.txt", "changed\n")
	writeFile(t, dir, "added.txt", "added\n")
	writeFile(t, dir, "bin.dat", "bin\x00ary\n")
	if err := os.Remove(filepath.Join(dir, "gone.txt")); err != nil {
		t.Fatalf("remove gone.txt: %v", err)
	}
	if err := os.Chmod(filepath.Join(dir, "script.sh"), 0o755); err != nil {
		t.Fatalf("chmod script.sh: %v", err)
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "target")
	tree = git(t, dir, "rev-parse", "HEAD^{tree}")
	git(t, dir, "reset", "--hard", parent)
	return parent, tree
}

func TestCheckoutHeadOnBranch(t *testing.T) {
	r := repo(t)
	sha, branch, err := CheckoutHead(r)
	if err != nil {
		t.Fatalf("CheckoutHead: %v", err)
	}
	if want := git(t, r, "rev-parse", "HEAD"); sha != want {
		t.Fatalf("sha = %q, want %q", sha, want)
	}
	if branch != "main" {
		t.Fatalf("branch = %q, want main", branch)
	}
}

func TestCheckoutHeadDetached(t *testing.T) {
	r := repo(t)
	git(t, r, "checkout", "--detach")
	sha, branch, err := CheckoutHead(r)
	if err != nil {
		t.Fatalf("CheckoutHead on a detached HEAD: %v", err)
	}
	if want := git(t, r, "rev-parse", "HEAD"); sha != want {
		t.Fatalf("sha = %q, want %q", sha, want)
	}
	if branch != "" {
		t.Fatalf("branch = %q, want the empty name of a detached HEAD", branch)
	}
}

func TestApplyTreeWritesWorkTreeOnly(t *testing.T) {
	r := repo(t)
	parent, tree := fiveChanges(t, r)
	if got := status(t, r); got != "" {
		t.Fatalf("status before the apply = %q, want a clean checkout", got)
	}
	head := git(t, r, "rev-parse", "HEAD")

	files, err := applyCall(t, r, parent, tree)
	if err != nil {
		t.Fatalf("ApplyTree: %v", err)
	}
	slices.Sort(files)
	want := []string{"added.txt", "bin.dat", "file.txt", "gone.txt", "script.sh"}
	if runtime.GOOS == "windows" {
		// Windows ignores the executable bit, so script.sh is not in the diff.
		want = []string{"added.txt", "bin.dat", "file.txt", "gone.txt"}
	}
	if !slices.Equal(files, want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD moved from %s to %s", head, got)
	}
	if got := status(t, r); !strings.Contains(got, "M file.txt") {
		t.Fatalf("status after the apply = %q, want the working tree written", got)
	}
	got, err := workTreeProbe(t, r)
	if err != nil {
		t.Fatalf("WorkTreeTree: %v", err)
	}
	if got != tree {
		t.Fatalf("the working tree is %s, want the applied tree %s", got, tree)
	}
}

func TestApplyTreeOnDetachedHead(t *testing.T) {
	r := repo(t)
	writeFile(t, r, "file.txt", "changed\n")
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "change")
	tree := git(t, r, "rev-parse", "HEAD^{tree}")
	parent := git(t, r, "rev-parse", "HEAD~1")
	git(t, r, "reset", "--hard", parent)
	git(t, r, "checkout", "--detach")

	files, err := applyCall(t, r, parent, tree)
	if err != nil {
		t.Fatalf("ApplyTree on a detached HEAD: %v", err)
	}
	if !slices.Equal(files, []string{"file.txt"}) {
		t.Fatalf("files = %v, want [file.txt]", files)
	}
	data, err := os.ReadFile(filepath.Join(r, "file.txt"))
	if err != nil || string(data) != "changed\n" {
		t.Fatalf("file.txt = %q, %v", data, err)
	}
}

func TestApplyTreeConflictWritesNothing(t *testing.T) {
	r := repo(t)
	writeFile(t, r, "file.txt", "theirs\n")
	writeFile(t, r, "h.txt", "theirs\n")
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "target")
	tree := git(t, r, "rev-parse", "HEAD^{tree}")
	parent := git(t, r, "rev-parse", "HEAD~1")
	git(t, r, "reset", "--hard", parent)
	// Both the patched file and the file the patch adds already hold other
	// content, so git apply can place neither.
	writeFile(t, r, "file.txt", "local\n")
	writeFile(t, r, "h.txt", "local\n")
	before := status(t, r)

	files, err := applyCall(t, r, parent, tree)
	if !errors.Is(err, ErrApplyConflict) {
		t.Fatalf("ApplyTree error = %v, want ErrApplyConflict", err)
	}
	if files != nil {
		t.Fatalf("files = %v, want none on a conflict", files)
	}
	for _, name := range []string{"file.txt", "h.txt"} {
		if n := strings.Count(err.Error(), name); n != 1 {
			t.Fatalf("%s is named %d times in %q, want once", name, n, err.Error())
		}
	}
	if after := status(t, r); after != before {
		t.Fatalf("status changed on a conflict: %q -> %q", before, after)
	}
}

func TestApplyTreeNothingToApply(t *testing.T) {
	r := repo(t)
	tree := git(t, r, "rev-parse", "HEAD^{tree}")
	before := status(t, r)

	files, err := applyCall(t, r, "HEAD", tree)
	if !errors.Is(err, ErrNothingToLand) {
		t.Fatalf("ApplyTree error = %v, want ErrNothingToLand", err)
	}
	if files != nil {
		t.Fatalf("files = %v, want none", files)
	}
	if after := status(t, r); after != before {
		t.Fatalf("status changed on an empty change: %q -> %q", before, after)
	}
}

func TestApplyConflictPaths(t *testing.T) {
	cases := map[string]struct {
		out  string
		want []string
	}{
		"git's conflict lines": {
			out:  "error: patch failed: f.txt:1\nerror: f.txt: patch does not apply\nerror: h.txt: already exists in working directory\n",
			want: []string{"f.txt", "h.txt"},
		},
		"a path named twice": {
			out:  "error: patch failed: f.txt:1\nerror: patch failed: f.txt:9\n",
			want: []string{"f.txt"},
		},
		"a path with a space": {
			out:  "error: my file.txt: patch does not apply\n",
			want: []string{"my file.txt"},
		},
		"no error line": {
			out:  "Applying patch failed\n",
			want: nil,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := applyConflictPaths(tc.out); !slices.Equal(got, tc.want) {
				t.Fatalf("applyConflictPaths = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWorkTreeTree(t *testing.T) {
	t.Run("a clean checkout", func(t *testing.T) {
		r := repo(t)
		got, err := workTreeProbe(t, r)
		if err != nil {
			t.Fatalf("WorkTreeTree: %v", err)
		}
		if want := git(t, r, "rev-parse", "HEAD^{tree}"); got != want {
			t.Fatalf("tree = %s, want the HEAD tree %s", got, want)
		}
	})
	t.Run("after an edit", func(t *testing.T) {
		r := repo(t)
		head := git(t, r, "rev-parse", "HEAD^{tree}")
		writeFile(t, r, "file.txt", "edited\n")
		got, err := workTreeProbe(t, r)
		if err != nil {
			t.Fatalf("WorkTreeTree: %v", err)
		}
		if got == head {
			t.Fatal("the edited file left the tree at the HEAD tree")
		}
	})
	t.Run("after an untracked file", func(t *testing.T) {
		r := repo(t)
		head := git(t, r, "rev-parse", "HEAD^{tree}")
		writeFile(t, r, "new.txt", "new\n")
		got, err := workTreeProbe(t, r)
		if err != nil {
			t.Fatalf("WorkTreeTree: %v", err)
		}
		if got == head {
			t.Fatal("the untracked file left the tree at the HEAD tree")
		}
	})
	t.Run("an ignored file", func(t *testing.T) {
		r := repo(t)
		writeFile(t, r, ".gitignore", "ignored.txt\n")
		git(t, r, "add", ".gitignore")
		git(t, r, "commit", "-m", "ignore")
		head := git(t, r, "rev-parse", "HEAD^{tree}")
		writeFile(t, r, "ignored.txt", "ignored\n")
		got, err := workTreeProbe(t, r)
		if err != nil {
			t.Fatalf("WorkTreeTree: %v", err)
		}
		if got != head {
			t.Fatalf("tree = %s, want the HEAD tree %s: an ignored file is not in it", got, head)
		}
	})
}

// TestWorkTreeTreeKeepsStderrOut: only write-tree's stdout is the tree hash,
// so a trace line or an error text on stderr never ends up in it.
func TestWorkTreeTreeKeepsStderrOut(t *testing.T) {
	t.Run("a trace on stderr", func(t *testing.T) {
		r := repo(t)
		want := git(t, r, "rev-parse", "HEAD^{tree}")
		t.Setenv("GIT_TRACE", "1")
		got, err := WorkTreeTree(r)
		if err != nil {
			t.Fatalf("WorkTreeTree: %v", err)
		}
		if got != want {
			t.Fatalf("tree = %q, want the HEAD tree %q: a trace line reached the hash", got, want)
		}
	})
	t.Run("a failing write-tree names stderr", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		r := repo(t)
		bin := t.TempDir()
		script := "#!/bin/sh\ncase \"$1\" in\nwrite-tree) echo 'fatal: write-tree broke' >&2; exit 128;;\nesac\nexit 0\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)

		_, err := WorkTreeTree(r)
		if err == nil || !strings.Contains(err.Error(), "fatal: write-tree broke") {
			t.Fatalf("WorkTreeTree error = %v, want the stderr text", err)
		}
	})
}
