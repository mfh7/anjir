package gitx

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// mergeReadTimeout bounds one git command of the merge library: the merge run
// of MergeInto, every read of the resolution measure and the commit and ref
// move of LandMergeCommit. Like numstatTimeout it is a fixed internal safety
// bound rather than a size setting. It is a package variable so tests run fast.
//
// Stated limits: landReady (gitx.go) keeps the unbounded run that today's
// squash land uses, and the MERGE_HEAD file read is a local os.ReadFile of one
// small file.
var mergeReadTimeout = 2 * time.Minute

// runMerge runs git in dir under mergeReadTimeout and returns its trimmed
// output. A run past the bound is an error naming the command, so the caller
// can tell a hung git from a git that refused.
func runMerge(dir string, args ...string) (string, error) {
	return runMergeInput(dir, "", args...)
}

// runMergeInput is runMerge with input on git's standard input, for the one
// git command that takes its message that way (commit-tree).
func runMergeInput(dir, input string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mergeReadTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return string(out), fmt.Errorf("git %s: timed out after %s", strings.Join(args, " "), mergeReadTimeout)
		}
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// objectID reports whether s is one full hex object id: 40 hex digits for a
// SHA-1 repository or 64 for a SHA-256 one.
func objectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// checkObjectID refuses a sha argument that is not a full hex object id. Every
// sha argument of the merge library passes this check at entry, so an empty
// string, a short sha, a ref name or an option-shaped string such as "--help"
// is an error there and never reaches git as an argument.
func checkObjectID(name, sha string) error {
	if objectID(sha) {
		return nil
	}
	return fmt.Errorf("%s: %q is not a full hex object id", name, sha)
}

// MergeInto runs git merge --no-ff rev in dir, so a fast-forward also lands as
// a merge commit. The conflict state is the wanted outcome: a merge that
// stops on conflicts returns a nil error and leaves MERGE_HEAD and the
// unmerged paths for the caller to resolve. The caller decides the residue of
// an interrupted merge; MergeInto never aborts one.
//
// A merge that is already up to date is refused with one line. Any other
// failure, such as a revision that names no object, is the git error.
func MergeInto(dir, rev string) error {
	if err := guardWrites(dir); err != nil {
		return err
	}
	if err := checkObjectID("merge rev", rev); err != nil {
		return err
	}
	out, err := runMerge(dir, "merge", "--no-ff", rev)
	if err != nil {
		if mergeConflict(err) {
			return nil
		}
		return err
	}
	if strings.Contains(out, "Already up to date") {
		return fmt.Errorf("merge: %s is already merged into HEAD", rev)
	}
	return nil
}

// UnmergedPaths lists the paths git left unmerged in dir, raw and in git's
// order. The list is not capped here; UnmergedPathsText caps the presentation.
func UnmergedPaths(dir string) ([]string, error) {
	out, err := runMerge(dir, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for path := range strings.SplitSeq(out, "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// unmergedPathsShown is how many conflicted paths UnmergedPathsText lists
// before it counts the rest.
const unmergedPathsShown = 20

// UnmergedPathsText renders unmerged paths for a prompt or a stop line: one
// comma-separated list, cut after 20 paths with "and N more".
func UnmergedPathsText(paths []string) string {
	if len(paths) <= unmergedPathsShown {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s, and %d more", strings.Join(paths[:unmergedPathsShown], ", "), len(paths)-unmergedPathsShown)
}

// mergeHeadRaw reads MERGE_HEAD in dir's git directory as raw bytes, so a
// caller that compares snapshots keeps an octopus merge's several lines as
// they are. Absent is ("", false, nil). The path comes from git and the file
// itself is read directly: it is one small local file, not a git command that
// could hang.
func mergeHeadRaw(dir string) (string, bool, error) {
	path, err := runMerge(dir, "rev-parse", "--git-path", "MERGE_HEAD")
	if err != nil {
		return "", false, err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("read MERGE_HEAD: %w", err)
	}
	return string(data), true, nil
}

// MergeHead reads MERGE_HEAD in dir's git directory. Absent is ("", false,
// nil); a single sha is (sha, true, nil); several lines, as an octopus merge
// leaves them, is ("", true, nil).
func MergeHead(dir string) (string, bool, error) {
	data, present, err := mergeHeadRaw(dir)
	if err != nil || !present {
		return "", present, err
	}
	var lines []string
	for line := range strings.SplitSeq(data, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		return "", true, nil
	}
	fields := strings.Fields(lines[0])
	if len(fields) != 1 || !objectID(fields[0]) {
		return "", true, nil
	}
	return fields[0], true, nil
}
