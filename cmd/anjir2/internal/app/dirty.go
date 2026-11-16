package app

import (
	"fmt"
	"os/exec"
	"strings"
)

// cleanHint tells the user what to commit before the first run. Init prints it
// after it writes files, and a refused run repeats it.
const cleanHint = "commit .gitignore (and .anjir2/project.toml if you track it) before the first run; run needs a clean repository"

// maxListedFiles is how many dirty files a refused run names before "and n more".
const maxListedFiles = 5

// dirtyFiles lists the repository's tracked and untracked changed paths, in
// git status order. An empty list means the repository is clean.
func dirtyFiles(repo string) ([]string, error) {
	cmd := exec.Command("git", "status", "--porcelain", "--untracked-files=all")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git status in %s: %w", repo, err)
	}
	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if len(line) > 3 {
			files = append(files, line[3:])
		}
	}
	return files, nil
}

// dirtyError is the refusal for a run on a dirty repository: it names the
// first dirty files and gives the same hint as Init.
func dirtyError(repo string, files []string) error {
	shown := strings.Join(files[:min(len(files), maxListedFiles)], ", ")
	if more := len(files) - maxListedFiles; more > 0 {
		shown += fmt.Sprintf(" and %d more", more)
	}
	return fmt.Errorf("repo %s is not clean: %s; %s", repo, shown, cleanHint)
}
