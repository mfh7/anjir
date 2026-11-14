package config

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

// DefaultWorktreesDir returns the default worktrees directory of the repository
// at repoRoot: <home>/.anjir2/worktrees/<key>, where key is RepoKey(repoRoot).
// Two repositories with the same base name therefore get different folders,
// and a symlink to a root (even one with another name) gets the same folder as
// the real path.
func DefaultWorktreesDir(home, repoRoot string) string {
	return filepath.Join(home, ".anjir2", "worktrees", RepoKey(repoRoot))
}

// RepoKey is the per-repository name anjir2 uses for folders outside the
// repository: <base>-<h>. The root is resolved first: the absolute path with
// symlinks evaluated. The base is filepath.Base of that resolved root, and h is
// the first 8 lowercase hex digits of the sha256 of the same path. When the root
// cannot be resolved (for example, it does not exist), the cleaned absolute path
// is used for both base and hash.
func RepoKey(repoRoot string) string {
	root, err := filepath.Abs(repoRoot)
	if err != nil {
		root = filepath.Clean(repoRoot)
	}
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	base := filepath.Base(root)
	sum := sha256.Sum256([]byte(root))
	return base + "-" + hex.EncodeToString(sum[:])[:8]
}
