package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestReadWorktreeStateMidMerge reads the state of a worktree in the middle of
// a merge that the task left dirty on purpose: the conflict, a staged rename
// with an edit, a deleted file, a path git lists twice, an untracked file, a
// symbolic link and two nested repositories. It then proves a second read is
// equal and that an edit and a staged path move the state.
func TestReadWorktreeStateMidMerge(t *testing.T) {
	r, merged := conflictRepo(t)
	writeFile(t, r, "old name.txt", "old\n")
	writeFile(t, r, "gone.txt", "gone\n")
	writeFile(t, r, "tracked.txt", "tracked\n")
	git(t, r, "add", ".")
	git(t, r, "commit", "-m", "files the merge does not touch")
	if err := MergeInto(r, merged); err != nil {
		t.Fatalf("MergeInto on a conflict: %v", err)
	}

	git(t, r, "mv", "old name.txt", "new name.txt")
	writeFile(t, r, "new name.txt", "old\nedited\n")
	if err := os.Remove(filepath.Join(r, "gone.txt")); err != nil {
		t.Fatalf("remove gone.txt: %v", err)
	}
	git(t, r, "rm", "-q", "--cached", "tracked.txt")
	writeFile(t, r, "untracked.txt", "untracked\n")
	link(t, r, "ln", "file.txt")

	nest := filepath.Join(r, "nest")
	if err := os.MkdirAll(nest, 0o755); err != nil {
		t.Fatalf("make nest: %v", err)
	}
	git(t, nest, "init", "-b", "main")
	git(t, nest, "config", "user.name", "Test")
	git(t, nest, "config", "user.email", "test@example.com")
	writeFile(t, nest, "n.txt", "n\n")
	git(t, nest, "add", "n.txt")
	git(t, nest, "commit", "-m", "nested")
	nestHead := git(t, nest, "rev-parse", "HEAD")

	empty := filepath.Join(r, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatalf("make empty: %v", err)
	}
	git(t, empty, "init", "-b", "main")

	state, err := ReadWorktreeState(r)
	if err != nil {
		t.Fatalf("ReadWorktreeState: %v", err)
	}
	if !state.Dirty() {
		t.Fatalf("Dirty = false on a worktree in the middle of a merge")
	}
	if !state.HasMergeHead {
		t.Fatalf("HasMergeHead = false, want true")
	}
	if got := strings.TrimSpace(state.MergeHead); got != merged {
		t.Fatalf("MergeHead = %q, want %q", got, merged)
	}

	type want struct {
		xy, from string
		disk     string
		prefix   bool
	}
	wants := map[string]want{
		"file.txt":      {"UU", "", "file ", true},
		"new name.txt":  {"RM", "old name.txt", "file ", true},
		"gone.txt":      {" D", "", "missing", false},
		"tracked.txt":   {"D ,??", "", "file ", true},
		"untracked.txt": {"??", "", "file ", true},
		"ln":            {"??", "", "link file.txt", false},
		"nest/":         {"??", "", "dir " + nestHead, false},
		"empty/":        {"??", "", "dir ", false},
	}
	if len(state.Paths) != len(wants) {
		var keys []string
		for path := range state.Paths {
			keys = append(keys, path)
		}
		t.Fatalf("Paths = %q, want exactly %d paths", keys, len(wants))
	}
	for path, w := range wants {
		got, ok := state.Paths[path]
		if !ok {
			t.Errorf("Paths[%q] is absent", path)
			continue
		}
		if got.XY != w.xy || got.From != w.from {
			t.Errorf("Paths[%q] = %q, %q; want %q, %q", path, got.XY, got.From, w.xy, w.from)
		}
		if w.prefix && !strings.HasPrefix(got.Disk, w.disk) {
			t.Errorf("Paths[%q].Disk = %q, want the prefix %q", path, got.Disk, w.disk)
		}
		if !w.prefix && got.Disk != w.disk {
			t.Errorf("Paths[%q].Disk = %q, want %q", path, got.Disk, w.disk)
		}
	}

	again, err := ReadWorktreeState(r)
	if err != nil {
		t.Fatalf("a second ReadWorktreeState: %v", err)
	}
	if !reflect.DeepEqual(state, again) {
		t.Fatalf("a second read = %+v, want the first %+v", again, state)
	}

	writeFile(t, r, "untracked.txt", "untracked\nedited\n")
	git(t, r, "add", "file.txt")
	after, err := ReadWorktreeState(r)
	if err != nil {
		t.Fatalf("ReadWorktreeState after the edits: %v", err)
	}
	if after.Paths["untracked.txt"].Disk == state.Paths["untracked.txt"].Disk {
		t.Errorf("Disk of untracked.txt = %q after an edit, want it to differ", after.Paths["untracked.txt"].Disk)
	}
	if got := after.Paths["file.txt"].XY; got != "M " {
		t.Errorf("Paths[file.txt].XY = %q after git add, want %q", got, "M ")
	}
}

// TestReadWorktreeStateClean proves a fresh repository is not dirty and has no
// MERGE_HEAD.
func TestReadWorktreeStateClean(t *testing.T) {
	r := repo(t)
	state, err := ReadWorktreeState(r)
	if err != nil {
		t.Fatalf("ReadWorktreeState: %v", err)
	}
	if state.Dirty() {
		t.Fatalf("Dirty = true with Paths = %+v, want false", state.Paths)
	}
	if state.HasMergeHead || state.MergeHead != "" {
		t.Fatalf("MergeHead = %q, %v; want it absent", state.MergeHead, state.HasMergeHead)
	}
}

// TestParseStatusEntriesFailsClosed proves the parse refuses a status without
// its branch header, a short entry, an entry whose third byte is not a space
// and a rename without its old path.
func TestParseStatusEntriesFailsClosed(t *testing.T) {
	for _, in := range []string{
		" M a.txt\x00",
		"## main\x00M\x00",
		"## main\x00MM_a.txt\x00",
		"## main\x00R  new.txt\x00",
	} {
		if _, err := parseStatusEntries(in); err == nil {
			t.Errorf("parseStatusEntries(%q) = nil error, want a refusal", in)
		}
	}
}
