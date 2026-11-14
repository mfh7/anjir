package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// checkSkillPath refuses a skill path of a project seat that is not a plain
// path inside repoRoot: an absolute path, one with a ".." segment, or one that
// is, or passes through, a symlink. A file that does not exist yet is allowed.
func checkSkillPath(repoRoot, rel string) error {
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) {
		return errors.New("the path must be relative to the repository root, not absolute")
	}
	segs := strings.Split(filepath.ToSlash(rel), "/")
	for _, s := range segs {
		if s == ".." {
			return errors.New(`the path must stay inside the repository: no ".." segment`)
		}
	}
	if repoRoot == "" {
		return errors.New("no repository root to read the skill from")
	}
	root, err := filepath.EvalSymlinks(repoRoot)
	if err != nil {
		return err
	}
	cur := repoRoot
	for _, s := range segs {
		if s == "" || s == "." {
			continue
		}
		cur = filepath.Join(cur, s)
		fi, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			continue
		}
		target, err := filepath.EvalSymlinks(cur)
		if err == nil && !within(root, target) {
			return fmt.Errorf("%s is a symlink that resolves outside the repository", s)
		}
		return fmt.Errorf("%s is a symlink; a skill file is a plain file", s)
	}
	return nil
}

// within reports whether target is root or lies under it.
func within(root, target string) bool {
	r, err := filepath.Rel(root, target)
	return err == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// ReadSkill returns the text of a project seat's skill file. It applies the
// same checks as Load, and reads only a regular file.
func ReadSkill(repoRoot, rel string) (string, error) {
	if err := checkSkillPath(repoRoot, rel); err != nil {
		return "", fmt.Errorf("skill %q: %w", rel, err)
	}
	file := filepath.Join(repoRoot, filepath.FromSlash(rel))
	fi, err := os.Lstat(file)
	if err != nil {
		return "", fmt.Errorf("skill %q: %w", rel, err)
	}
	if !fi.Mode().IsRegular() {
		return "", fmt.Errorf("skill %q is not a regular file", rel)
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("skill %q: %w", rel, err)
	}
	return string(b), nil
}
