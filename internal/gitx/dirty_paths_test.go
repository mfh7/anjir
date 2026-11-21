package gitx

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// wantPaths fails unless DirtyPaths lists exactly want, sorted or not.
func wantPaths(t *testing.T, dir string, want ...string) {
	t.Helper()
	got, err := DirtyPaths(dir)
	if err != nil {
		t.Fatalf("DirtyPaths: %v", err)
	}
	sortedGot, sortedWant := append([]string(nil), got...), append([]string(nil), want...)
	sort.Strings(sortedGot)
	sort.Strings(sortedWant)
	if strings.Join(sortedGot, "\x00") != strings.Join(sortedWant, "\x00") {
		t.Fatalf("DirtyPaths = %q, want %q", got, want)
	}
}

// A clean repository lists nothing, and a modified, an untracked and a spaced
// path are named as they are on disk.
func TestDirtyPathsNamesRawPaths(t *testing.T) {
	r := repo(t)
	wantPaths(t, r)

	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "with space.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantPaths(t, r, "file.txt", "with space.txt")
}

// A path with non-ASCII bytes comes back as the bytes on disk, never quoted and
// never escaped.
func TestDirtyPathsKeepsNonASCIIRaw(t *testing.T) {
	r := repo(t)
	const name = "catatan-hari-ini-ünïcode.txt"
	if err := os.WriteFile(filepath.Join(r, name), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantPaths(t, r, name)
}

// git reports a staged rename as two NUL fields, the new path first: the guard
// names the path that exists now and never the old one.
func TestDirtyPathsNamesTheNewPathOfARename(t *testing.T) {
	r := repo(t)
	git(t, r, "mv", "file.txt", "renamed.txt")
	wantPaths(t, r, "renamed.txt")
}

// A rename is reported as two NUL fields, the new path first, whichever status
// column carries the R: the guard names the path that exists now and never the
// old one.
func TestDirtyPathsDropsTheOldPathOfARename(t *testing.T) {
	for _, entry := range []string{"R  new.txt\x00old.txt\x00", "RM new.txt\x00old.txt\x00", " R new.txt\x00old.txt\x00"} {
		got := dirtyPathsFromStatus(entry + "?? untracked.txt\x00")
		if strings.Join(got, ",") != "new.txt,untracked.txt" {
			t.Errorf("dirtyPathsFromStatus(%q) = %q, want [new.txt untracked.txt]", entry, got)
		}
	}
}

// A copy names the copied-from path in its second field; it is dropped too.
func TestDirtyPathsDropsTheSourceOfACopy(t *testing.T) {
	got := dirtyPathsFromStatus("C  copy.txt\x00source.txt\x00")
	if strings.Join(got, ",") != "copy.txt" {
		t.Fatalf("dirtyPathsFromStatus = %q, want [copy.txt]", got)
	}
}
