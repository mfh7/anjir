//go:build unix

package outfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveUsesRawFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes a read-only folder")
	}
	root := t.TempDir()
	sub := filepath.Join(root, "alternate", "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatalf("make %s: %v", sub, err)
	}
	if err := os.Symlink("alternate/sub", filepath.Join(root, "link")); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	t.Chdir(root)
	// The root is read-only, so a temp made in the cleaned folder "." fails and
	// a temp made in link/.. (alternate) works.
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatalf("chmod %s: %v", root, err)
	}
	t.Cleanup(func() { os.Chmod(root, 0o700) })

	if err := Move([]byte("new\n"), "link/../b.md"); err != nil {
		t.Fatalf("Move: %v", err)
	}
	wantRead(t, filepath.Join(root, "alternate", "b.md"), "new\n")
	wantEntries(t, root, "alternate", "link")
	wantEntries(t, filepath.Join(root, "alternate"), "b.md", "sub")
}
