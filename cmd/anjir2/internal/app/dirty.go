package app

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
)

// cleanHint tells the user what to do with the changes that block a run. Init
// prints it after it writes files, and a refused run repeats it.
const cleanHint = "commit or stash these changes before the first run; run needs a clean repository"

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

// checkBaseCheckout refuses a squash-mode run whose main checkout is not on the
// project's base_branch: the landing needs it there, and would stop only after
// the paid work (GitHub issue #42). Apply mode lands no commit, and without a
// base_branch the current branch is the base.
func checkBaseCheckout(repo string, p config.Project) error {
	if p.Land.Mode == config.LandApply || p.BaseBranch == "" {
		return nil
	}
	current, err := gitx.CurrentBranch(repo)
	if err == nil && current == p.BaseBranch {
		return nil
	}
	on := fmt.Sprintf("on %q", current)
	if err != nil { // a detached HEAD, as a rule
		on = fmt.Sprintf("on no branch (%v)", err)
	}
	return fmt.Errorf("run: a task lands on base_branch %q, but the main checkout is %s; switch the checkout or change base_branch in .anjir2/project.toml before the run", p.BaseBranch, on)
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
