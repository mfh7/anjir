package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNumstatChangedLines: the count is added plus deleted over base...HEAD,
// a binary file counts 0, and the base's own files count nothing.
func TestNumstatChangedLines(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	text := "one\ntwo\n"
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	added := make([]byte, 0, 40*len("line\n"))
	for i := 0; i < 40; i++ {
		added = append(added, "line\n"...)
	}
	if err := os.WriteFile(filepath.Join(wt, "added.txt"), added, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "blob.bin"), []byte{0, 1, 2, 0, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "file.txt", "added.txt", "blob.bin")
	git(t, wt, "commit", "-m", "branch work")

	n, err := ChangedLines(wt, "main")
	if err != nil {
		t.Fatalf("ChangedLines: %v", err)
	}
	// file.txt: 1 deleted + 2 added; added.txt: 40 added; blob.bin: binary, 0.
	if want := 1 + 2 + 40; n != want {
		t.Fatalf("ChangedLines = %d, want %d", n, want)
	}
	if n, err := ChangedLines(r, "main"); err != nil || n != 0 {
		t.Fatalf("ChangedLines of a clean diff = %d, %v; want 0", n, err)
	}
}
