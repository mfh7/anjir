package gitx

import (
	"fmt"
	"os/exec"
	"strings"
)

// DirtyPaths lists the paths that make dir dirty, one entry per path, raw.
// Unlike DirtyFiles it reads the NUL-separated form of git status, so a path
// keeps its spaces, its non-ASCII bytes and even a newline; a rename or a copy
// yields the path that exists now and never the old one.
func DirtyPaths(dir string) ([]string, error) {
	cmd := exec.Command("git", "status", "--porcelain", "-z", "--untracked-files=all")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git status --porcelain -z: %w", err)
	}
	return dirtyPathsFromStatus(string(out)), nil
}

// dirtyPathsFromStatus reads the NUL-separated output of git status --porcelain
// -z: two status columns, a space, then the path, and after a rename or a copy
// one more field holding the old path.
func dirtyPathsFromStatus(out string) []string {
	var paths []string
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		// "?? a" is the shortest entry a path of one character makes.
		if len(entry) < 4 {
			continue
		}
		if strings.ContainsAny(entry[:2], "RC") {
			i++
		}
		paths = append(paths, entry[3:])
	}
	return paths
}
