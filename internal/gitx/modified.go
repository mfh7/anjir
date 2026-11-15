package gitx

import (
	"fmt"
	"os/exec"
	"strings"
)

// ModifiedFiles lists the paths that differ between the merge base of base and
// HEAD and exist at both ends; a rename counts as a delete plus an add.
func ModifiedFiles(dir, base string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--no-renames", "--diff-filter=M", "-z", base+"...HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --diff-filter=M %s...HEAD: %w", base, err)
	}
	var files []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}
