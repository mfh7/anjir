package gitx

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// MainWorktree returns the main worktree of the repository that dir belongs
// to: the parent of the common git directory (git rev-parse --git-common-dir),
// with symbolic links resolved. A linked worktree and a subdirectory of either
// give the same path as the main checkout. A directory outside a git
// repository is an error. Reads only; nothing is written.
func MainWorktree(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("main worktree: empty directory")
	}
	cmd := exec.Command("git", "rev-parse", "--git-common-dir")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("main worktree of %s: git rev-parse --git-common-dir: %w", dir, err)
	}
	common := strings.TrimSpace(string(out))
	if common == "" {
		return "", fmt.Errorf("main worktree of %s: git printed no common directory", dir)
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	main, err := filepath.EvalSymlinks(filepath.Dir(filepath.Clean(common)))
	if err != nil {
		return "", fmt.Errorf("main worktree of %s: %w", dir, err)
	}
	return main, nil
}
