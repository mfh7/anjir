package disk

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestFreeBytesOfTempDir reads a real filesystem: a folder and a file inside it
// answer with a positive count on unix and Windows; plan9 reports ErrUnknown.
func TestFreeBytesOfTempDir(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "plan9" {
		if n, err := FreeBytes(dir); err != ErrUnknown {
			t.Fatalf("FreeBytes on plan9 = %d, %v; want ErrUnknown", n, err)
		}
		return
	}
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	for _, path := range []string{dir, file} {
		n, err := FreeBytes(path)
		if err != nil {
			t.Fatalf("FreeBytes(%s): %v", path, err)
		}
		if n == 0 {
			t.Fatalf("FreeBytes(%s) = 0", path)
		}
	}
}

// TestFreeBytesMissingPathFails: a missing path is an error on unix and
// Windows, so a caller must use Nearest first.
func TestFreeBytesMissingPathFails(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("no statfs on this platform")
	}
	if _, err := FreeBytes(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("FreeBytes of a missing path returned no error")
	}
}

// TestDeviceOfFolderAndFile pins that a folder and a file inside it are on the
// same device, and that a missing path is an error.
func TestDeviceOfFolderAndFile(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("no device id on this platform")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	devDir, err := Device(dir)
	if err != nil {
		t.Fatalf("Device(folder): %v", err)
	}
	devFile, err := Device(file)
	if err != nil {
		t.Fatalf("Device(file): %v", err)
	}
	if devDir != devFile {
		t.Errorf("Device(folder) = %d, Device(file) = %d; want the same", devDir, devFile)
	}
	if _, err := Device(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("Device of a missing path returned no error")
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
