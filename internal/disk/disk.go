// Package disk reads the free space of a path. It imports nothing of ours and
// serves the disk guard: anjir2 run and the watchdog compare the free space of
// the worktrees dir and TMPDIR with the project's floor.
package disk

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrUnknown is returned by FreeBytes on a platform that cannot report free
// space. The guard reads it as "not low", so an unknown platform never blocks.
var ErrUnknown = errors.New("disk: free space is unknown on this platform")

// Nearest returns path when it exists, else its nearest existing parent. A
// directory that a run is about to create still has a filesystem to measure.
func Nearest(path string) string {
	p := filepath.Clean(path)
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}
