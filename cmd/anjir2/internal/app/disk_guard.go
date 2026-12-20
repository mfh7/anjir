package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/disk"
)

// floorOwnerMax is how many largest owners of the worktrees root the run
// refusal names.
const floorOwnerMax = 3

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
	msg := fmt.Sprintf("not enough free disk to start a task: worktrees dir %s has %s free, TMPDIR %s has %s free; min_free_disk_gb is %d (free space, or lower the floor in .anjir2/project.toml)",
		p.WorktreesDir, gibText(wtFree, wtErr), tmp, gibText(tmpFree, tmpErr), p.MinFreeDiskGB)
	// The refusal names the largest owners, still on one line.
	if owners := topWorktreeOwners(p.WorktreesDir); len(owners) > 0 {
		msg += "; largest under " + filepath.Dir(filepath.Clean(p.WorktreesDir)) + ": " + strings.Join(owners, "; ") + " (anjir2 gc lists and removes closed tasks)"
	}
	return errors.New(msg)
}

// topWorktreeOwners names the floorOwnerMax largest folders under the parent
// of the worktrees dir, each as "<dir> (<size>)", largest first, ties by name.
// A root that cannot be read or holds no folder names nothing: the refusal of
// the guard stands without it.
func topWorktreeOwners(worktreesDir string) []string {
	root := filepath.Dir(filepath.Clean(worktreesDir))
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	type owner struct {
		dir  string
		size uint64
	}
	var owners []owner
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		owners = append(owners, owner{dir, dirSpace(dir)})
	}
	if len(owners) == 0 {
		return nil
	}
	sort.Slice(owners, func(i, j int) bool {
		if owners[i].size != owners[j].size {
			return owners[i].size > owners[j].size
		}
		return owners[i].dir < owners[j].dir
	})
	if len(owners) > floorOwnerMax {
		owners = owners[:floorOwnerMax]
	}
	flat := strings.NewReplacer("\n", " ", "\r", " ")
	out := make([]string, 0, len(owners))
	for _, o := range owners {
		out = append(out, flat.Replace(o.dir)+" ("+spaceText(o.size)+")")
	}
	return out
}

// dirSpace sums the regular files of a tree, following no symlink; an
// unreadable entry adds nothing.
func dirSpace(path string) uint64 {
	var total uint64
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, ierr := d.Info()
		if ierr == nil && info.Mode().IsRegular() {
			total += uint64(info.Size())
		}
		return nil
	})
	return total
}

// spaceText formats bytes as GiB, MiB or KiB with one decimal.
func spaceText(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(b)/(1<<20))
	default:
		return fmt.Sprintf("%.1f KiB", float64(b)/1024)
	}
}

// gibText formats free bytes in GiB, or "unknown" when the read failed.
func gibText(free uint64, err error) string {
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%.1f GiB", float64(free)/(1<<30))
}
