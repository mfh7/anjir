package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDropGoTmpdirUnsetsIt pins the drop itself: a GOTMPDIR that is set is
// gone, and a second call keeps it gone.
func TestDropGoTmpdirUnsetsIt(t *testing.T) {
	other, err := os.MkdirTemp("", "gotmp-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	t.Setenv("GOTMPDIR", other)

	dropGoTmpdir()
	if got, ok := os.LookupEnv("GOTMPDIR"); ok {
		t.Fatalf("GOTMPDIR = %q after dropGoTmpdir, want it unset", got)
	}
	dropGoTmpdir()
	if got, ok := os.LookupEnv("GOTMPDIR"); ok {
		t.Fatalf("GOTMPDIR = %q after a second dropGoTmpdir, want it unset", got)
	}
}

// TestTempDirKeepsFoldersInsideWithGOTMPDIR pins the reason for the drop: a
// t.TempDir made after TempDir, in the test or in a subtest, lies inside
// os.TempDir even though GOTMPDIR pointed somewhere else.
func TestTempDirKeepsFoldersInsideWithGOTMPDIR(t *testing.T) {
	other, err := os.MkdirTemp("", "gotmp-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(other) })
	t.Setenv("GOTMPDIR", other)

	dropGoTmpdir()
	dir := TempDir(t)

	inside := func(t *testing.T, path string) {
		t.Helper()
		rel, err := filepath.Rel(os.TempDir(), path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("%s is outside the temp directory %s", path, os.TempDir())
		}
		rel, err = filepath.Rel(dir, path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("%s is outside the TempDir root %s", path, dir)
		}
	}

	inside(t, t.TempDir())
	t.Run("subtest", func(t *testing.T) {
		inside(t, t.TempDir())
	})
}
