package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// writeBinary writes a file git reads as binary: a NUL byte before any other
// content, so grep -I leaves it out.
func writeBinary(t *testing.T, dir, rel string) error {
	t.Helper()
	return os.WriteFile(filepath.Join(dir, rel), []byte("package p\n\x00binary\n"), 0o644)
}

// TestPackageLinesAt: the exported count is grepCounts over the committed
// tree, so it reads HEAD as the diffstat's package lines do, skips a binary
// blob and a test file, and reports a bad revision as an error.
func TestPackageLinesAt(t *testing.T) {
	r := repo(t)
	writeLines(t, r, "pkg/a.go", 3)
	writeLines(t, r, "pkg/b.go", 2)
	writeLines(t, r, "pkg/a_test.go", 9)
	if err := writeBinary(t, r, "pkg/blob.go"); err != nil {
		t.Fatal(err)
	}
	commitAllIn(t, r, "pkg")

	dirs := []string{"pkg"}
	got, err := PackageLinesAt(r, "HEAD", dirs, goKinds)
	if err != nil {
		t.Fatalf("PackageLinesAt: %v", err)
	}
	want := map[string]int{"pkg/a.go": 3, "pkg/b.go": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("PackageLinesAt = %v, want %v", got, want)
	}
	raw, err := grepCounts(r, "HEAD", dirs, goKinds)
	if err != nil {
		t.Fatalf("grepCounts: %v", err)
	}
	if !reflect.DeepEqual(got, raw) {
		t.Fatalf("PackageLinesAt = %v, grepCounts = %v; want the same count", got, raw)
	}

	// A directory with no committed file is no entry at all, not an error.
	none, err := PackageLinesAt(r, "HEAD", []string{"empty"}, goKinds)
	if err != nil {
		t.Fatalf("PackageLinesAt of an empty directory: %v", err)
	}
	if len(none) != 0 {
		t.Fatalf("PackageLinesAt of an empty directory = %v, want none", none)
	}

	// An unknown revision is an error, never a silent 0.
	if _, err := PackageLinesAt(r, "nosuchrev", dirs, goKinds); err == nil {
		t.Fatal("PackageLinesAt with an unknown revision: no error")
	}
}
