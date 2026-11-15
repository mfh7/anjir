package gitx

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Grep lists the repository-relative Go files of repo that contain word as a
// whole word. No match is not an error; it returns an empty list.
func Grep(repo, word string) ([]string, error) {
	cmd := exec.Command("git", "grep", "-l", "-w", "-F", "-e", word, "--", "*.go")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() == 1 {
				return nil, nil
			}
			return nil, fmt.Errorf("git grep %q: %w: %s", word, err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git grep %q: %w", word, err)
	}
	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}
