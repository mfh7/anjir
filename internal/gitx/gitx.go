package gitx

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ErrNothingToLand is returned when a squash merge produces no changes.
var ErrNothingToLand = errors.New("nothing to land")

// landLockWaits are the waits between retries when another git process holds
// .git/index.lock. A package variable so tests run fast.
var landLockWaits = []time.Duration{
	1 * time.Second,
	2 * time.Second,
	3 * time.Second,
	4 * time.Second,
	5 * time.Second,
}

func run(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// CurrentBranch returns the checked-out branch name.
func CurrentBranch(repo string) (string, error) {
	return run(repo, "symbolic-ref", "--short", "HEAD")
}

// Head returns the full sha of the commit branch points to.
func Head(repo, branch string) (string, error) {
	return run(repo, "rev-parse", "--verify", "refs/heads/"+branch+"^{commit}")
}

// Clean reports whether the repository has no tracked or untracked changes.
func Clean(repo string) (bool, error) {
	out, err := run(repo, "status", "--porcelain", "--untracked-files=all")
	return out == "", err
}

// DirtyFiles lists the paths that make repo dirty, as git status --porcelain
// reports them: modified, staged and untracked files alike, so a change in a
// checkout that should have stayed untouched can be named. A clean repository
// lists nothing.
func DirtyFiles(repo string) ([]string, error) {
	// Not through run: it trims the line, and a line of porcelain status keeps
	// its leading space (" M file.txt").
	cmd := exec.Command("git", "status", "--porcelain", "--untracked-files=all")
	cmd.Dir = repo
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git status --porcelain: %w", err)
	}
	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		// Each line is two status columns, a space, then the path; a rename
		// reads "R  old -> new", whose last path is the one that exists now.
		if len(line) < 4 {
			continue
		}
		name := strings.TrimSpace(line[3:])
		if _, after, ok := strings.Cut(name, " -> "); ok {
			name = after
		}
		files = append(files, name)
	}
	return files, nil
}

// AddWorktree creates parent directories and adds a worktree on a new branch.
// Under test both the repository and the new directory must be inside the temp
// directory.
func AddWorktree(repo, dir, branch, base string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := guardWrites(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("create worktree parent: %w", err)
	}
	exists, err := branchExists(repo, branch)
	if err != nil {
		return err
	}
	if exists {
		_, err := run(repo, "worktree", "add", "-b", branch, dir, base)
		return err
	}
	next := func(failed error) ([]string, bool, error) {
		exists, err := branchExists(repo, branch)
		if err != nil {
			return nil, false, err
		}
		if !exists {
			return nil, true, nil
		}
		tip, err := Head(repo, branch)
		if err != nil {
			return nil, false, err
		}
		baseTip, err := run(repo, "rev-parse", "--verify", base+"^{commit}")
		if err != nil {
			return nil, false, err
		}
		if tip != baseTip {
			return nil, false, nil
		}
		return []string{"worktree", "add", dir, branch}, true, nil
	}
	_, err = worktreeBusy(repo, run, next, "worktree", "add", "-b", branch, dir, base)
	return err
}

// ErrMergeConflict is returned when a squash merge hits a real conflict.
var ErrMergeConflict = errors.New("merge conflict")

// Land squash-merges branch and commits it with message. The repo must be clean
// and checked out on base. Failed operations leave it clean. Under test the
// repository must be inside the temp directory: Land merges into base.
//
// A transient .git/index.lock is waited out and retried, never answered with
// merge --abort or reset --hard: another git process holds the lock for a
// moment, and resetting would act on that process's state. A real merge
// conflict and every other git error keep the abort and reset path.
func Land(repo, branch, base, message string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	verified, err := Head(repo, branch)
	if err != nil {
		return err
	}
	return land(repo, branch, base, message, verified)
}

// LandVerified is Land with a pinned commit: every merge attempt checks that
// branch still points at verified and merges that commit, so a branch that
// moves during an index.lock retry cannot land unverified work.
func LandVerified(repo, branch, base, message, verified string) error {
	if verified == "" {
		return fmt.Errorf("land: verified sha is empty")
	}
	return land(repo, branch, base, message, verified)
}

func land(repo, branch, base, message, verified string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	if err := landReady(repo, base); err != nil {
		return err
	}
	baseHead, err := run(repo, "rev-parse", "--verify", base+"^{commit}")
	if err != nil {
		return err
	}
	target := branch
	if verified != "" {
		target = verified
	}
	for attempt := 0; ; attempt++ {
		if verified != "" {
			if err := checkVerifiedTip(repo, branch, verified); err != nil {
				return err
			}
		}
		_, err := run(repo, "merge", "--squash", target)
		if err == nil {
			break
		}
		if !indexLockHeld(err) {
			conflict := strings.TrimSpace(err.Error())
			_, _ = run(repo, "merge", "--abort")
			_, _ = run(repo, "reset", "--hard", base)
			if mergeConflict(err) {
				return fmt.Errorf("%w: squash merge conflict or failure (%s)", ErrMergeConflict, conflict)
			}
			return fmt.Errorf("squash merge failure (%s)", conflict)
		}
		if attempt >= len(landLockWaits) {
			return fmt.Errorf("land: git index.lock held (%d tries)", len(landLockWaits))
		}
		time.Sleep(landLockWaits[attempt])
		landCheck(landAfterWait)
		if err := landReady(repo, base); err != nil {
			return err
		}
	}
	clean, err := Clean(repo)
	if err != nil {
		return err
	}
	if clean {
		return ErrNothingToLand
	}
	// The squash merge left the changes staged. Capture that state so a commit
	// retry can tell the expected staged changes from someone else's.
	staged, err := readStagedState(repo)
	if err != nil {
		return err
	}
	for attempt := 0; ; attempt++ {
		landCheck(landBeforeCommit)
		_, err := run(repo, "commit", "-m", message)
		if err == nil {
			return checkLandedCommit(repo, baseHead, staged.tree)
		}
		if !indexLockHeld(err) {
			_, _ = run(repo, "reset", "--hard", base)
			return fmt.Errorf("commit squash merge: %w", err)
		}
		if attempt >= len(landLockWaits) {
			return fmt.Errorf("land: git index.lock held (%d tries)", len(landLockWaits))
		}
		time.Sleep(landLockWaits[attempt])
		landCheck(landAfterWait)
		if verified != "" {
			if err := checkVerifiedTip(repo, branch, verified); err != nil {
				return err
			}
		}
		current, err := CurrentBranch(repo)
		if err != nil {
			return err
		}
		if current != base {
			return fmt.Errorf("land requires branch %q, currently on %q", base, current)
		}
		now, err := readStagedState(repo)
		if err != nil {
			return err
		}
		if now != staged {
			return fmt.Errorf("land requires a clean repository")
		}
	}
}

// checkVerifiedTip refuses a branch that no longer points at the verified sha.
func checkVerifiedTip(repo, branch, verified string) error {
	tip, err := Head(repo, branch)
	if err != nil {
		return err
	}
	if tip != verified {
		return fmt.Errorf("land refused: branch tip %s differs from the verified sha %s", tip, verified)
	}
	return nil
}

// statusSnapshot is the porcelain status of repo, used to notice a checkout or
// index change between two commit retries.
func statusSnapshot(repo string) (string, error) {
	return run(repo, "status", "--porcelain", "--untracked-files=all")
}

// stagedState is the whole staged index: its tree hash and its porcelain
// status. The tree hash catches a same-path change the status letters cannot.
type stagedState struct {
	tree   string
	status string
}

// readStagedState records the staged content and the status line of repo.
func readStagedState(repo string) (stagedState, error) {
	tree, err := writeTree(repo)
	if err != nil {
		return stagedState{}, err
	}
	status, err := statusSnapshot(repo)
	if err != nil {
		return stagedState{}, err
	}
	return stagedState{tree: tree, status: status}, nil
}

// writeTree returns the tree hash of the staged index. It reads a copy of the
// index because git write-tree takes .git/index.lock, which the waiter may hold.
func writeTree(repo string) (string, error) {
	index, err := run(repo, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(index) {
		index = filepath.Join(repo, index)
	}
	data, err := os.ReadFile(index)
	if err != nil {
		return "", fmt.Errorf("read the index: %w", err)
	}
	copyFile, err := os.CreateTemp("", "anjir2-index-*")
	if err != nil {
		return "", fmt.Errorf("copy the index: %w", err)
	}
	defer os.Remove(copyFile.Name())
	if _, err := copyFile.Write(data); err != nil {
		copyFile.Close()
		return "", fmt.Errorf("copy the index: %w", err)
	}
	if err := copyFile.Close(); err != nil {
		return "", fmt.Errorf("copy the index: %w", err)
	}
	cmd := exec.Command("git", "write-tree")
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+copyFile.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git write-tree: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// landReady checks the two preconditions of a land: a clean repository on base.
func landReady(repo, base string) error {
	clean, err := Clean(repo)
	if err != nil {
		return err
	}
	if !clean {
		return fmt.Errorf("land requires a clean repository")
	}
	current, err := CurrentBranch(repo)
	if err != nil {
		return err
	}
	if current != base {
		return fmt.Errorf("land requires branch %q, currently on %q", base, current)
	}
	return nil
}

// indexLockHeld reports whether err is git refusing to write because another
// process holds .git/index.lock.
func indexLockHeld(err error) bool {
	return err != nil && strings.Contains(err.Error(), "index.lock")
}

// mergeConflict reports whether a failed merge is a real conflict, not another
// git failure such as a bad object or unrelated histories.
func mergeConflict(err error) bool {
	text := err.Error()
	return strings.Contains(text, "CONFLICT") || strings.Contains(text, "Automatic merge failed")
}

// RemoveWorktree removes dir when it exists and deletes only the named branch;
// an absent directory or branch is not an error. Under test the repository and
// the directory must be inside the temp directory.
func RemoveWorktree(repo, dir, branch string) error {
	return RemoveLandWorktree(repo, dir, branch)
}

// DiffStat returns the summary for changes from base to branch.
func DiffStat(repo, base, branch string) (string, error) {
	return run(repo, "diff", "--stat", base+"..."+branch)
}

// ChangedFiles lists the paths that differ between base and the HEAD of dir.
// Renames are listed as a delete and an add, so both paths count; a clean
// diff returns no paths.
func ChangedFiles(dir, base string) ([]string, error) {
	cmd := exec.Command("git", "diff", "--name-only", "--no-renames", "-z", base+"...HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff --name-only %s...HEAD: %w", base, err)
	}
	var files []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// CommitAll stages everything in dir (including new files, honouring
// .gitignore) and commits it with message. It reports whether a commit was
// made; a clean tree is not an error. Under test dir must be inside the temp
// directory.
func CommitAll(dir, message string) (bool, error) {
	if err := guardWrites(dir); err != nil {
		return false, err
	}
	if _, err := run(dir, "add", "-A"); err != nil {
		return false, err
	}
	if _, err := run(dir, "diff", "--cached", "--quiet"); err == nil {
		return false, nil
	}
	if _, err := run(dir, "commit", "-m", message); err != nil {
		return false, err
	}
	return true, nil
}
