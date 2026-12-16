package gitx

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// MergeState classifies what a merge in progress left in the main checkout
// repo. Three lists come back, each in git's order:
//
//   - unmerged: a conflicted path, XY one of DD AU UD UA DU AA UU;
//   - changed: a staged path whose disk equals its index (X is M, A or D and
//     Y is a space);
//   - refused: every other entry as "XY path", that is any non-unmerged entry
//     with Y not a space, beside ??, !!, any R, C or T.
//
// An unstaged entry is refused because git merge --abort refuses on MM and AM
// and keeps an unrelated edit, so the caller must ask the user to stage or
// revert the named paths before an abort.
//
// The read is one git status in the NUL-separated form with --branch, so the
// first field is the branch header and runMerge's trim cannot eat the leading
// space of a first entry. --no-optional-locks keeps the read from refreshing
// and rewriting the index's stat data. The command is bounded by
// mergeReadTimeout (2 minutes) and its whole output is buffered in memory, as
// every runMerge command is. MergeState does not read MERGE_HEAD; the caller
// does that with MergeHead.
func MergeState(repo string) (unmerged, changed, refused []string, err error) {
	out, err := runMerge(repo, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return nil, nil, nil, err
	}
	return parseMergeStatus(out)
}

// parseMergeStatus reads the NUL-separated output of git status --porcelain=v1
// -z --branch: the branch header, then two status columns, a space and the raw
// path, and after a rename or a copy one more field holding the old path.
//
// It fails closed: no branch header (a warning that reached the combined
// output), an entry shorter than four bytes, an entry whose third byte is not
// a space, and a rename or copy without its old path are each an error.
func parseMergeStatus(out string) (unmerged, changed, refused []string, err error) {
	fields := strings.Split(out, "\x00")
	if !strings.HasPrefix(fields[0], "## ") {
		return nil, nil, nil, errors.New("read the merge state: the status has no branch header")
	}
	for i := 1; i < len(fields); i++ {
		entry := fields[i]
		if entry == "" {
			continue
		}
		if len(entry) < 4 || entry[2] != ' ' {
			return nil, nil, nil, fmt.Errorf("read the merge state: malformed status entry %q", entry)
		}
		xy, path := entry[:2], entry[3:]
		if strings.ContainsAny(xy, "RC") {
			i++
			if i >= len(fields) || fields[i] == "" {
				return nil, nil, nil, fmt.Errorf("read the merge state: malformed status entry %q", entry)
			}
		}
		switch {
		case unmergedXY(xy):
			unmerged = append(unmerged, path)
		case stagedXY(xy):
			changed = append(changed, path)
		default:
			refused = append(refused, xy+" "+path)
		}
	}
	return unmerged, changed, refused, nil
}

// unmergedXY reports whether the two status columns name a conflicted path.
func unmergedXY(xy string) bool {
	switch xy {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

// stagedXY reports whether an entry is staged and its disk equals its index.
func stagedXY(xy string) bool {
	return xy[1] == ' ' && strings.ContainsAny(xy[:1], "MAD")
}

// CarryMergePaths copies the main checkout's working state of the paths of a
// MergeState call whose refused list is empty into the worktree dir, and gives
// the worktree's index what main holds on disk:
//
//   - a path of unmerged: the copy only, so the worktree index keeps it
//     unmerged and the writer still sees the conflict;
//   - a path of changed: the copy, then git add when main holds it and
//     git rm --cached --ignore-unmatch when it does not, so the worktree index
//     takes main's disk state;
//   - a merge path of the worktree's own replay, that is a path of
//     git diff --cached --name-only base there in neither list: the same copy
//     and index update, so a path that main already cleaned (a staged
//     git rm -f of a merge-added path, a staged revert to the base) gets the
//     base's state. base is the commit the merge started from, not the
//     worktree's HEAD: a replay that met no conflict commits the merge by
//     itself, and every path of that commit differs from the base, so a diff
//     against HEAD would list nothing and lose such a path on the abort.
//     --cached keeps an unstaged worktree edit out of that list, so it is
//     never overwritten.
//
// It never writes in repo. Before the first write it refuses dir and repo that
// overlap once their symlinks are resolved, and every path that filepath.IsLocal
// rejects. A path whose parent is a symbolic link that leaves either side fails
// with the os.Root error "path escapes from parent". A file is streamed with
// io.Copy and keeps its permission bits, a symbolic link is copied as the same
// target text, a path absent in main is removed in dir, and a directory is
// refused. Every git command is bounded by mergeReadTimeout (2 minutes).
//
// Paths are carried in list order; a failure stops at that path, and the paths
// carried before it stay carried in the task worktree while the main checkout
// is untouched. base passes checkObjectID like every sha of the merge library,
// so an empty, short or option-shaped base never reaches git. One adopter per
// main checkout at a time is assumed; the caller serializes adopters.
func CarryMergePaths(repo, dir, base string, unmerged, changed []string) error {
	if err := guardWrites(dir); err != nil {
		return err
	}
	if err := checkObjectID("carry base", base); err != nil {
		return err
	}
	realRepo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		return fmt.Errorf("carry into %s: %w", dir, err)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return fmt.Errorf("carry into %s: %w", dir, err)
	}
	if pathInside(realDir, realRepo) || pathInside(realRepo, realDir) {
		return fmt.Errorf("carry into %s: the worktree and the main checkout %s overlap", dir, repo)
	}

	out, err := runMerge(dir, "--no-optional-locks", "--literal-pathspecs", "diff", "--cached", "--name-only", "-z", base)
	if err != nil {
		return err
	}
	listed := make(map[string]bool, len(unmerged)+len(changed))
	for _, path := range unmerged {
		listed[path] = true
	}
	for _, path := range changed {
		listed[path] = true
	}
	var extra []string
	for path := range strings.SplitSeq(out, "\x00") {
		if path != "" && !listed[path] {
			extra = append(extra, path)
		}
	}

	for _, paths := range [][]string{unmerged, changed, extra} {
		for _, path := range paths {
			if !filepath.IsLocal(path) {
				return fmt.Errorf("carry %q: the path escapes %s", path, dir)
			}
		}
	}

	repoRoot, err := os.OpenRoot(repo)
	if err != nil {
		return fmt.Errorf("carry into %s: %w", dir, err)
	}
	defer repoRoot.Close()
	dirRoot, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("carry into %s: %w", dir, err)
	}
	defer dirRoot.Close()

	for _, path := range unmerged {
		if _, err := carryMergePath(repoRoot, dirRoot, repo, path); err != nil {
			return err
		}
	}
	for _, paths := range [][]string{changed, extra} {
		for _, path := range paths {
			present, err := carryMergePath(repoRoot, dirRoot, repo, path)
			if err != nil {
				return err
			}
			if err := stageCarried(dir, path, present); err != nil {
				return err
			}
		}
	}
	return nil
}

// pathInside reports whether path is parent itself or below it.
func pathInside(parent, path string) bool {
	rel, err := filepath.Rel(parent, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// carryMergePath copies one path's working state from repoRoot to dirRoot and
// reports whether repo holds it; false means it was absent in main and the
// dir-side entry, if any, was removed.
func carryMergePath(repoRoot, dirRoot *os.Root, repo, path string) (bool, error) {
	info, err := repoRoot.Lstat(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("carry %q: %w", path, err)
		}
		return false, clearCarried(dirRoot, path)
	}
	switch {
	case info.Mode().IsRegular():
		return true, carryFile(repoRoot, dirRoot, path, info.Mode().Perm())
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := repoRoot.Readlink(path)
		if err != nil {
			return false, fmt.Errorf("carry %q: %w", path, err)
		}
		if err := clearCarried(dirRoot, path); err != nil {
			return false, err
		}
		if parent := filepath.Dir(path); parent != "." {
			if err := dirRoot.MkdirAll(parent, 0o755); err != nil {
				return false, fmt.Errorf("carry %q: %w", path, err)
			}
		}
		if err := dirRoot.Symlink(target, path); err != nil {
			return false, fmt.Errorf("carry %q: %w", path, err)
		}
		return true, nil
	}
	return false, fmt.Errorf("carry %q: not a file or a symbolic link in %s", path, repo)
}

// carryFile streams one regular file from repoRoot to dirRoot and sets the
// source's permission bits on the copy, because the create mode passes the
// umask.
func carryFile(repoRoot, dirRoot *os.Root, path string, perm fs.FileMode) error {
	in, err := repoRoot.Open(path)
	if err != nil {
		return fmt.Errorf("carry %q: %w", path, err)
	}
	defer in.Close()
	if err := clearCarried(dirRoot, path); err != nil {
		return err
	}
	if parent := filepath.Dir(path); parent != "." {
		if err := dirRoot.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("carry %q: %w", path, err)
		}
	}
	out, err := dirRoot.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("carry %q: %w", path, err)
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("carry %q: %w", path, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("carry %q: %w", path, err)
	}
	if err := dirRoot.Chmod(path, perm); err != nil {
		return fmt.Errorf("carry %q: %w", path, err)
	}
	return nil
}

// clearCarried removes the dir-side entry of path when it exists.
func clearCarried(dirRoot *os.Root, path string) error {
	if _, err := dirRoot.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("carry %q: %w", path, err)
	}
	if err := dirRoot.Remove(path); err != nil {
		return fmt.Errorf("carry %q: %w", path, err)
	}
	return nil
}

// stageCarried gives the worktree's index what main holds on disk for path:
// git add when main holds it, and a staged removal otherwise. --ignore-unmatch
// covers a path the worktree index does not have, such as one the merge
// already deleted there.
func stageCarried(dir, path string, present bool) error {
	if present {
		_, err := runMerge(dir, "--literal-pathspecs", "add", "--", path)
		return err
	}
	_, err := runMerge(dir, "--literal-pathspecs", "rm", "-q", "--cached", "--ignore-unmatch", "--", path)
	return err
}

// AbortMerge runs git merge --abort in repo, so the main checkout is clean for
// the rest of an adopted merge run. It guards repo first and the command is
// bounded by mergeReadTimeout (2 minutes).
//
// Afterwards it checks what the abort left, by MERGE_HEAD and by a MergeState
// read rendered as the unmerged paths, then the changed paths, then the
// refused entries. A git that refused with MERGE_HEAD still present changed
// nothing, so the error names the git error alone. A git that refused with
// MERGE_HEAD already gone (an interrupted abort, a hand-removed MERGE_HEAD) is
// reported with every entry left. An abort that exits 0 but leaves MERGE_HEAD
// or an entry is an error too.
func AbortMerge(repo string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	_, abortErr := runMerge(repo, "merge", "--abort")
	if abortErr != nil {
		_, present, err := MergeHead(repo)
		if err != nil {
			return errors.Join(abortErr, err)
		}
		if present {
			return fmt.Errorf("abort the merge in %s: %w", repo, abortErr)
		}
		left, err := mergeLeft(repo)
		if err != nil {
			return errors.Join(abortErr, err)
		}
		if left != "" {
			return fmt.Errorf("abort the merge in %s: %w; left changes: %s", repo, abortErr, left)
		}
		return fmt.Errorf("abort the merge in %s: %w", repo, abortErr)
	}
	_, present, err := MergeHead(repo)
	if err != nil {
		return err
	}
	if present {
		return fmt.Errorf("the merge abort in %s left MERGE_HEAD", repo)
	}
	left, err := mergeLeft(repo)
	if err != nil {
		return err
	}
	if left != "" {
		return fmt.Errorf("the merge abort in %s left changes: %s", repo, left)
	}
	return nil
}

// mergeLeft renders what a merge state still leaves in repo: the unmerged
// paths, then the changed paths, then the refused entries, joined by
// UnmergedPathsText. No entry is the empty string.
func mergeLeft(repo string) (string, error) {
	unmerged, changed, refused, err := MergeState(repo)
	if err != nil {
		return "", err
	}
	return UnmergedPathsText(slices.Concat(unmerged, changed, refused)), nil
}
