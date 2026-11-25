package gitx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestChangedLinesByFileTimeout: a count that runs past numstatTimeout is an
// error naming the bound, and the same call under the default counts again.
func TestChangedLinesByFileTimeout(t *testing.T) {
	r := repo(t)
	git(t, r, "checkout", "-b", "ticket")
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("changed\nmore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "ticket work")

	old := numstatTimeout
	numstatTimeout = time.Nanosecond
	t.Cleanup(func() { numstatTimeout = old })

	if _, err := ChangedLinesByFile(r, "main"); err == nil || !strings.Contains(err.Error(), "timed out after 1ns") {
		t.Fatalf("ChangedLinesByFile under the bound = %v, want the timeout error", err)
	}

	numstatTimeout = old
	got, err := ChangedLinesByFile(r, "main")
	if err != nil {
		t.Fatalf("ChangedLinesByFile: %v", err)
	}
	if got["file.txt"] != 3 { // 1 deleted + 2 added
		t.Fatalf("ChangedLinesByFile = %v, want file.txt counted 3", got)
	}
}
