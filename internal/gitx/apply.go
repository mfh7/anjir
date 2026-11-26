package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrApplyConflict is returned when git apply could not apply the change to
// the working tree. Nothing was written.
var ErrApplyConflict = errors.New("apply conflict")

// CheckoutHead returns the commit and the branch checked out in repo. On a
// detached HEAD the branch is "" and there is no error; callers name that
// "detached HEAD". It writes nothing.
func CheckoutHead(repo string) (sha, branch string, err error) {
	sha, err = run(repo, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", err
	}
	branch, err = run(repo, "symbolic-ref", "--short", "-q", "HEAD")
	if err == nil {
		return sha, branch, nil
	}
	// symbolic-ref -q exits 1 exactly when HEAD points at no branch.
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return sha, "", nil
	}
	return "", "", err
}

// ApplyTree writes the change from the commit from to the tree tree into the
// working tree of repo and returns the changed paths. git apply runs without
// --index and without --cached, so the index and HEAD stay as they are. A
// failure writes nothing: a conflict is ErrApplyConflict naming each path git
// could not apply, any other failure is a plain error.
func ApplyTree(repo, from, tree string) ([]string, error) {
	if err := guardWrites(repo); err != nil {
		return nil, err
	}
	files, err := appliedPaths(repo, from, tree)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, ErrNothingToLand
	}
	patch, err := appliedPatch(repo, from, tree)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("git", "apply", "--binary", "--whitespace=nowarn")
	cmd.Dir = repo
	cmd.Stdin = bytes.NewReader(patch)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			paths := applyConflictPaths(string(out))
			if len(paths) == 0 {
				paths = []string{firstLine(string(out))}
			}
			return nil, fmt.Errorf("%w: %s", ErrApplyConflict, strings.Join(paths, ", "))
		}
		return nil, fmt.Errorf("git apply: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return files, nil
}

// appliedPaths lists the paths that differ between from and tree. Renames are
// listed as a delete and an add, so both paths count.
func appliedPaths(repo, from, tree string) ([]string, error) {
	// Not through run: it trims the list, and -z keeps a path whole.
	cmd := exec.Command("git", "diff", "--name-only", "-z", "--no-renames", from, tree)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only %s %s: %w", from, tree, err)
	}
	var files []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// appliedPatch returns the raw bytes of the patch from to tree, binary files
// and full index lines included, so git apply writes the change as it is.
func appliedPatch(repo, from, tree string) ([]byte, error) {
	// Not through run: it trims, and a patch's trailing newline is part of it.
	cmd := exec.Command("git", "diff", "--binary", "--full-index", "--no-renames", from, tree)
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff %s %s: %w", from, tree, err)
	}
	return out, nil
}

// applyConflictPaths reads the paths out of git apply's error lines: "error:
// patch failed: <path>:<n>" and "error: <path>: <reason>". A line of another
// shape is skipped, and a path named twice is listed once, in git's order.
func applyConflictPaths(out string) []string {
	var paths []string
	seen := make(map[string]bool)
	for line := range strings.SplitSeq(out, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "error: ")
		if !ok {
			continue
		}
		var path string
		if after, isPatch := strings.CutPrefix(rest, "patch failed: "); isPatch {
			// <path>:<line>: the last colon separates the line number.
			if i := strings.LastIndex(after, ":"); i > 0 {
				path = after[:i]
			}
		} else if i := strings.LastIndex(rest, ": "); i > 0 {
			path = rest[:i]
		}
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	return paths
}

// firstLine is the first non-empty line of out, trimmed; git apply's output
// names why it failed when no path could be read out of it.
func firstLine(out string) string {
	for line := range strings.SplitSeq(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// WorkTreeTree returns the tree hash of the working tree of repo, untracked
// files included. It honours .gitignore and info/exclude, keeps tracked files,
// and never touches .git/index: it stages into a temporary index and writes
// only loose objects. A line git writes on stderr never reaches the hash.
func WorkTreeTree(repo string) (string, error) {
	// The temporary index runs `git add`, so the guard applies as it does to
	// every writer.
	if err := guardWrites(repo); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "anjir2-worktree-index-*")
	if err != nil {
		return "", fmt.Errorf("create the temporary index directory: %w", err)
	}
	defer os.RemoveAll(dir)
	env := append(os.Environ(), "GIT_INDEX_FILE="+filepath.Join(dir, "index"))

	readTree := exec.Command("git", "read-tree", "HEAD")
	readTree.Dir = repo
	readTree.Env = env
	if out, err := readTree.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git read-tree HEAD: %w: %s", err, strings.TrimSpace(string(out)))
	}
	addAll := exec.Command("git", "add", "-A")
	addAll.Dir = repo
	addAll.Env = env
	if out, err := addAll.CombinedOutput(); err != nil {
		return "", fmt.Errorf("git add -A: %w: %s", err, strings.TrimSpace(string(out)))
	}
	tree := exec.Command("git", "write-tree")
	tree.Dir = repo
	tree.Env = env
	var stderr bytes.Buffer
	tree.Stderr = &stderr
	out, err := tree.Output()
	if err != nil {
		return "", fmt.Errorf("git write-tree: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(string(out)), nil
}

// ApplyPatch applies the patch file at patch to the working tree of dir with
// git apply, which changes nothing when any part of the patch does not apply.
// Under test dir must be inside the temp directory.
func ApplyPatch(dir, patch string) error {
	if err := guardWrites(dir); err != nil {
		return err
	}
	_, err := run(dir, "apply", patch)
	return err
}
