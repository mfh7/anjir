package gitx

import (
	"path/filepath"
	"testing"
)

// TestShellFolderFromExecPath: the walk starts at git's exec path, steps up to
// the first folder that holds bin/sh.exe, and reaches the volume root with
// none.
func TestShellFolderFromExecPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Git")
	shPath := filepath.Join(root, "bin", "sh.exe")
	holdsShell := func(path string) bool { return path == shPath }
	for _, arch := range []string{"mingw64", "clangarm64"} {
		t.Run(arch, func(t *testing.T) {
			execPath := filepath.Join(root, arch, "libexec", "git-core")
			if got := shellFolderFromExecPath(execPath, holdsShell); got != root {
				t.Errorf("shellFolderFromExecPath(%q) = %q, want %q", execPath, got, root)
			}
		})
	}
	t.Run("no bin/sh.exe", func(t *testing.T) {
		execPath := filepath.Join(root, "mingw64", "libexec", "git-core")
		seen := map[string]bool{}
		got := shellFolderFromExecPath(execPath, func(path string) bool {
			seen[path] = true
			return false
		})
		if got != "" {
			t.Errorf("shellFolderFromExecPath = %q, want none", got)
		}
		top := filepath.Clean(execPath)
		for filepath.Dir(top) != top {
			top = filepath.Dir(top)
		}
		if !seen[filepath.Join(top, "bin", "sh.exe")] {
			t.Errorf("the walk did not reach the root %q; checked %d paths", top, len(seen))
		}
	})
}
