package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOutsideTempIsAbsoluteOutsideAndAbsent pins the helper: the path is
// absolute, lies outside the temp directory by the same filepath.Rel rule the
// guards use (with symlinks resolved on the temp side), and nothing exists
// there after the call.
func TestOutsideTempIsAbsoluteOutsideAndAbsent(t *testing.T) {
	path := OutsideTemp(t)
	if !filepath.IsAbs(path) {
		t.Fatalf("OutsideTemp = %q, want an absolute path", path)
	}
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	rel, err := filepath.Rel(temp, path)
	if err != nil {
		t.Fatalf("filepath.Rel(%q, %q): %v", temp, path, err)
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("OutsideTemp = %q is inside the temp directory %q", path, temp)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("Lstat(%q) after OutsideTemp = %v, want not-exist", path, err)
	}
}
