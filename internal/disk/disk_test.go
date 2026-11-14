package disk

import (
	"path/filepath"
	"runtime"
	"testing"
)

// TestFreeBytesOfTempDir reads a real filesystem: it must answer with a
// positive count on unix and ErrUnknown elsewhere, and never block elsewhere.
func TestFreeBytesOfTempDir(t *testing.T) {
	n, err := FreeBytes(t.TempDir())
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		if err != ErrUnknown {
			t.Fatalf("FreeBytes on %s = %d, %v; want ErrUnknown", runtime.GOOS, n, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("FreeBytes: %v", err)
	}
	if n == 0 {
		t.Fatalf("FreeBytes = 0 on a temp dir")
	}
}

// TestFreeBytesMissingPathFails: a path that does not exist is an error on
// unix, so a caller must use Nearest first.
func TestFreeBytesMissingPathFails(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("no statfs on this platform")
	}
	if _, err := FreeBytes(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("FreeBytes of a missing path returned no error")
	}
}

// TestNearestWalksToExistingParent: a missing path resolves to its nearest
// existing parent; an existing path resolves to itself.
func TestNearestWalksToExistingParent(t *testing.T) {
	base := t.TempDir()
	if got := Nearest(base); got != filepath.Clean(base) {
		t.Errorf("Nearest(existing) = %q, want %q", got, base)
	}
	missing := filepath.Join(base, "a", "b", "c")
	if got := Nearest(missing); got != filepath.Clean(base) {
		t.Errorf("Nearest(missing) = %q, want %q", got, base)
	}
}
