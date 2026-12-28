// Package scratch owns the per-task scratch directory: one folder per task under
// the OS temp dir, which the flow creates before an agent starts (with TMPDIR
// set to it) and removes when the task ends. Removal is limited to that one
// folder: it is checked before anything is deleted. The package imports config
// only, for the repository key.
package scratch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// ErrRefused is returned by Remove when the folder it would delete is not the
// scratch folder of the task: outside the temp dir, a symlink out of it, or a
// base name other than the task id. Nothing is deleted then.
var ErrRefused = errors.New("scratch: refused to remove a directory that is not the scratch folder of the task")

// WithEnv returns argv with TMPDIR set to dir. The assignment goes through
// env, so the agent and everything it starts use dir as their temp directory.
func WithEnv(argv []string, dir string) []string {
	return append([]string{"env", "TMPDIR=" + dir}, argv...)
}

// Root returns the scratch root of the repository at repo: <os temp dir>/anjir2-<repo key>.
func Root(repo string) string {
	return filepath.Join(os.TempDir(), "anjir2-"+config.RepoKey(repo))
}

// Dir returns the scratch folder of task id in the repository at repo.
func Dir(repo, id string) string {
	return filepath.Join(Root(repo), id)
}

// Create makes the scratch folder of task id and returns its path. It is
// idempotent, so every launch of the task may call it.
func Create(repo, id string) (string, error) {
	dir := Dir(repo, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create scratch dir: %w", err)
	}
	return dir, nil
}

// roundSuffix names the folder of a review round: beside the task's folder, not
// in it, because an agent may write any name in its own TMPDIR.
const roundSuffix = ".review"

// RoundDir returns the folder of a review round of task id.
func RoundDir(repo, id string) string { return Dir(repo, id+roundSuffix) }

// CreateRound makes the folder of a review round of task id, like Create.
// Something else at that path, a link above all, is an error: the reviewer
// would write outside the folder the end of the round removes.
func CreateRound(repo, id string) (string, error) {
	dir := RoundDir(repo, id)
	if info, err := os.Lstat(dir); err == nil && !info.IsDir() {
		return "", fmt.Errorf("create scratch dir: %s is not a folder", dir)
	}
	return Create(repo, id+roundSuffix)
}

// RemoveRound deletes the folder of a review round of task id, with the checks
// of Remove, and nothing in the task's own folder.
func RemoveRound(repo, id string) error { return removeFolder(repo, id+roundSuffix) }

// Remove deletes the scratch folder of task id and the folder a review round of
// it left. A folder that does not exist is already removed and is not an error.
// Before anything is deleted a path is resolved with EvalSymlinks and must be
// strictly under the resolved temp dir with its own folder name as base name;
// otherwise Remove returns ErrRefused and deletes nothing there. Every entry is
// made writable first (Go module caches are read-only), then the tree is deleted
// in Go.
func Remove(repo, id string) error {
	return errors.Join(removeFolder(repo, id), RemoveRound(repo, id))
}

// removeFolder deletes one folder of the scratch root, as Remove describes.
func removeFolder(repo, id string) error {
	dir := Dir(repo, id)
	resolved, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("resolve scratch dir: %w", err)
	}
	if err := checkFolder(resolved, id); err != nil {
		return err
	}
	chmodErr := makeWritable(resolved)
	if err := os.RemoveAll(resolved); err != nil {
		return errors.Join(chmodErr, fmt.Errorf("remove scratch dir: %w", err))
	}
	return chmodErr
}

// checkFolder accepts resolved only when it lies strictly under the resolved
// temp dir and its base name is the task id.
func checkFolder(resolved, id string) error {
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return fmt.Errorf("resolve temp dir: %w", err)
	}
	rel, err := filepath.Rel(temp, resolved)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %s", ErrRefused, resolved)
	}
	if filepath.Base(resolved) != id {
		return fmt.Errorf("%w: %s is not the folder of %s", ErrRefused, resolved, id)
	}
	return nil
}

// makeWritable adds the owner's write bit to every folder (and read and
// execute, so its entries can be listed and removed) and every regular file
// under root. Symlinks are left alone: following one could change a file
// outside the folder. Errors are joined and do not stop the walk.
func makeWritable(root string) error {
	var errs []error
	walkErr := filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			errs = append(errs, err)
			return nil
		}
		var mode os.FileMode
		switch {
		case info.IsDir():
			mode = info.Mode().Perm() | 0o700
		case info.Mode().IsRegular():
			mode = info.Mode().Perm() | 0o600
		default:
			return nil
		}
		if err := os.Chmod(path, mode); err != nil {
			errs = append(errs, err)
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}
	return errors.Join(errs...)
}
