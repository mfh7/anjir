package app

import (
	"fmt"
	"os"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/disk"
)

// freeBytes reads the free space the disk guard compares with the floor. It
// measures the nearest existing parent, so a directory a run is about to create
// still has a filesystem to read. A test replaces it.
var freeBytes = func(path string) (uint64, error) {
	return disk.FreeBytes(disk.Nearest(path))
}

// floorBytes is the project's free disk floor in bytes; zero means the guard is off.
func floorBytes(p config.Project) uint64 {
	return uint64(p.MinFreeDiskGB) << 30
}

// checkFreeDisk refuses a task when the free space of the worktrees dir or of
// TMPDIR is below the floor. The error names both paths and their free space in
// GiB, on one line. A path that cannot be read does not refuse: the guard never
// blocks on what it cannot measure. A floor of zero turns the guard off.
func checkFreeDisk(p config.Project) error {
	if p.MinFreeDiskGB == 0 {
		return nil
	}
	floor := floorBytes(p)
	tmp := os.TempDir()
	wtFree, wtErr := freeBytes(p.WorktreesDir)
	tmpFree, tmpErr := freeBytes(tmp)
	low := (wtErr == nil && wtFree < floor) || (tmpErr == nil && tmpFree < floor)
	if !low {
		return nil
	}
	return fmt.Errorf("not enough free disk to start a task: worktrees dir %s has %s free, TMPDIR %s has %s free; min_free_disk_gb is %d (free space, or lower the floor in .anjir2/project.toml)",
		p.WorktreesDir, gibText(wtFree, wtErr), tmp, gibText(tmpFree, tmpErr), p.MinFreeDiskGB)
}

// gibText formats free bytes in GiB, or "unknown" when the read failed.
func gibText(free uint64, err error) string {
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%.1f GiB", float64(free)/(1<<30))
}
