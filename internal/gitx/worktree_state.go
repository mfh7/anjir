package gitx

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WorktreeState is a snapshot of a worktree: every path git status lists with
// its status columns and a mark of the disk at that path, and the raw
// MERGE_HEAD of the repository. A later read-only check compares two of these
// to see whether anything moved in between, which is how a review round tells
// its own start from its own report.
//
// The state is read-only: ReadWorktreeState writes nothing.
type WorktreeState struct {
	Paths        map[string]PathState
	MergeHead    string
	HasMergeHead bool
}

// PathState is what one listed path holds. XY is git's two status columns, as
// git prints them ("UU" for a conflict). A path that git lists twice keeps one
// entry whose XY is the columns joined with a comma, in git's order; a
// duplicate does not make the state an error, because a review round lists one.
// From is the old path of a rename or a copy and "" otherwise. Disk marks what
// is on disk at the path: "missing", "link <target>", "dir <commit>",
// "other <mode>" or "file <mode> <sha256 hex>".
//
// The fields hold strings only, so two PathState values compare with ==.
type PathState struct{ XY, From, Disk string }

// Dirty reports whether git status listed any path.
func (s WorktreeState) Dirty() bool {
	return len(s.Paths) > 0
}

// ReadWorktreeState reads the state of the worktree in dir. Every git command
// runs there and is bounded by mergeReadTimeout.
//
// One git status in the NUL-separated form with --branch gives the paths and
// their columns, as MergeState reads them. --no-optional-locks keeps the read
// from refreshing and rewriting the index. Each path then gets its disk mark
// through an os.Root of dir, so a symbolic link is never followed out of dir,
// and MERGE_HEAD is read as raw bytes.
//
// Every error goes back to the caller: a state that cannot be read fully is
// not a state any check may compare.
func ReadWorktreeState(dir string) (WorktreeState, error) {
	out, err := runMerge(dir, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return WorktreeState{}, err
	}
	paths, err := parseStatusEntries(out)
	if err != nil {
		return WorktreeState{}, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return WorktreeState{}, fmt.Errorf("read the worktree state: %w", err)
	}
	defer root.Close()
	for path, state := range paths {
		mark, err := diskMark(root, dir, path)
		if err != nil {
			return WorktreeState{}, err
		}
		state.Disk = mark
		paths[path] = state
	}
	mergeHead, has, err := mergeHeadRaw(dir)
	if err != nil {
		return WorktreeState{}, err
	}
	return WorktreeState{Paths: paths, MergeHead: mergeHead, HasMergeHead: has}, nil
}

// parseStatusEntries reads the NUL-separated output of git status --porcelain=v1
// -z --branch: the branch header, then two status columns, a space and the raw
// path, and after a rename or a copy one more field holding the old path.
//
// It fails closed like parseMergeStatus: no branch header (a warning that
// reached the combined output), an entry shorter than four bytes, an entry
// whose third byte is not a space, and a rename or a copy without its old path
// are each an error. A path git lists twice is joined into one entry instead.
func parseStatusEntries(out string) (map[string]PathState, error) {
	fields := strings.Split(out, "\x00")
	if !strings.HasPrefix(fields[0], "## ") {
		return nil, errors.New("read the worktree state: the status has no branch header")
	}
	states := make(map[string]PathState)
	for i := 1; i < len(fields); i++ {
		entry := fields[i]
		if entry == "" {
			continue
		}
		if len(entry) < 4 || entry[2] != ' ' {
			return nil, fmt.Errorf("read the worktree state: malformed status entry %q", entry)
		}
		xy, path := entry[:2], entry[3:]
		var from string
		if strings.ContainsAny(xy, "RC") {
			i++
			if i >= len(fields) || fields[i] == "" {
				return nil, fmt.Errorf("read the worktree state: malformed status entry %q", entry)
			}
			from = fields[i]
		}
		if prev, ok := states[path]; ok {
			prev.XY += "," + xy
			if prev.From == "" {
				prev.From = from
			}
			states[path] = prev
			continue
		}
		states[path] = PathState{XY: xy, From: from}
	}
	return states, nil
}

// diskMark marks what is on disk at path, relative to the worktree root. The
// caller keeps the path as git named it; a trailing slash is dropped for the
// disk calls only.
//
// Lstat decides first, so a symbolic link is read with Readlink and never
// followed, and a path that Lstat shows non-regular is never opened: a FIFO
// found here cannot block. A directory is marked by its HEAD. A regular file
// is opened through the root, and the open handle decides: a path replaced
// between Lstat and Open is marked from the handle's own mode, and its bytes
// are streamed into a sha256 so a chmod changes the mark.
func diskMark(root *os.Root, dir, path string) (string, error) {
	rel := strings.TrimSuffix(path, "/")
	info, err := root.Lstat(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "missing", nil
		}
		return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
	}
	mode := info.Mode()
	switch {
	case mode&fs.ModeSymlink != 0:
		target, err := root.Readlink(rel)
		if err != nil {
			return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
		}
		return "link " + target, nil
	case mode.IsDir():
		commit, err := dirMark(filepath.Join(dir, rel))
		if err != nil {
			return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
		}
		return "dir " + commit, nil
	case !mode.IsRegular():
		return fmt.Sprintf("other %v", mode), nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Sprintf("other %v", info.Mode()), nil
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return "", fmt.Errorf("read the worktree state of %q: %w", path, err)
	}
	return fmt.Sprintf("file %v %x", info.Mode(), sum.Sum(nil)), nil
}

// dirMark returns HEAD of the repository in dir. Only a rev-parse that ran and
// exited non-zero gives the empty mark, as a nested repository with no commit
// yet does. A timeout and every other failure to run git are returned: runMerge
// wraps its run error with %w only after its timeout case, and that timeout
// error is a plain fmt.Errorf, so it wraps no *exec.ExitError.
func dirMark(dir string) (string, error) {
	out, err := runMerge(dir, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", nil
		}
		return "", err
	}
	return out, nil
}
