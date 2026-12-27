package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSetupTempRoot pins setupTempRoot: it points TMPDIR, TMP and TEMP at one
// new folder directly in the test's folder and marks it; a second call, as in
// a binary a test starts again, keeps that folder and its cleanup removes
// nothing; the first cleanup removes the whole folder.
func TestSetupTempRoot(t *testing.T) {
	parent := TempDir(t)
	t.Setenv(tempRootMark, "")

	cleanup, err := setupTempRoot()
	if err != nil {
		t.Fatalf("setupTempRoot: %v", err)
	}
	root := os.TempDir()
	if got := os.Getenv("TMPDIR"); got != root {
		t.Fatalf("TMPDIR = %q, want %q", got, root)
	}
	if got := os.Getenv("TMP"); got != root {
		t.Fatalf("TMP = %q, want %q", got, root)
	}
	if got := os.Getenv("TEMP"); got != root {
		t.Fatalf("TEMP = %q, want %q", got, root)
	}
	if got := os.Getenv(tempRootMark); got == "" {
		t.Fatalf("%s = %q, want it set", tempRootMark, got)
	}
	if filepath.Dir(root) != parent {
		t.Fatalf("temp root = %q, want a folder directly in %q", root, parent)
	}

	second, err := setupTempRoot()
	if err != nil {
		t.Fatalf("second setupTempRoot: %v", err)
	}
	if got := os.TempDir(); got != root {
		t.Fatalf("os.TempDir() = %q after a second call, want %q kept", got, root)
	}
	second()
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("the second cleanup removed the temp root %q: %v", root, err)
	}

	left := filepath.Join(root, "left", "T-1")
	if err := os.MkdirAll(left, 0o755); err != nil {
		t.Fatalf("make a folder the test left: %v", err)
	}
	cleanup()
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("the temp root %q still exists after its cleanup: %v", root, err)
	}
}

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
