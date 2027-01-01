package testenv

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestHasPerm: a 0600 file has permission 0600 everywhere; 0644 only where
// Unix permission bits exist.
func TestHasPerm(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !HasPerm(info, 0o600) {
		t.Errorf("HasPerm(%v, 0600) = false, want true", info.Mode().Perm())
	}
	want := runtime.GOOS == "windows"
	if got := HasPerm(info, 0o644); got != want {
		t.Errorf("HasPerm(%v, 0644) = %v, want %v", info.Mode().Perm(), got, want)
	}
}
