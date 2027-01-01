package testenv

import (
	"io/fs"
	"runtime"
)

// HasPerm reports whether info has exactly the permission bits want. Windows
// has no Unix permission bits and reports 0666 or 0777 for every writable file
// or folder, so there HasPerm always reports true.
func HasPerm(info fs.FileInfo, want fs.FileMode) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm() == want
}
