package gitx

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Grep lists the repository-relative source and test files of repo that
// contain word as a whole word. No match is not an error; it returns an
// empty list.
func Grep(repo, word string, kinds FileKinds) ([]string, error) {
	return grep(repo, word, kinds, "-w")
}

// GrepFixed lists the repository-relative source and test files of repo that
// contain text as a fixed string, whether it stands as a word or inside a
// longer one. No match is not an error; it returns an empty list.
func GrepFixed(repo, text string, kinds FileKinds) ([]string, error) {
	return grep(repo, text, kinds)
}

// grep is the one search behind Grep and GrepFixed: a fixed-string git grep
// over the working tree, kept to the source and test files the kinds name.
// extra holds the flags that tell the two searches apart.
func grep(repo, pattern string, kinds FileKinds, extra ...string) ([]string, error) {
	if kinds == nil {
		return nil, errors.New("no file patterns")
	}
	args := append([]string{"grep", "-l"}, extra...)
	args = append(args, "-F", "-I", "-e", pattern)
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() == 1 {
				return nil, nil
			}
			return nil, fmt.Errorf("git grep %q: %w: %s", pattern, err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git grep %q: %w", pattern, err)
	}
	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line != "" && (kinds.IsSource(line) || kinds.IsTest(line)) {
			files = append(files, line)
		}
	}
	return files, nil
}
