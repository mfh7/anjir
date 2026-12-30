package gitx

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrBranchMissing is returned by LandOntoBranch when the repository has no
// local branch with the requested name.
var ErrBranchMissing = errors.New("branch does not exist")

// notAncestor reports whether err is merge-base --is-ancestor's exit 1, the
// plain "is not an ancestor" answer, as opposed to a git failure.
func notAncestor(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}

// conflictNames reads the conflicted paths from merge-tree --write-tree
// --name-only output: the tree id on the first line, the paths next, then a
// blank separator and merge-tree's own messages, which are no paths.
func conflictNames(out string) []string {
	var names []string
	for i, line := range strings.Split(out, "\n") {
		if i == 0 {
			continue
		}
		line = strings.TrimRight(line, "\r")
		if line == "" {
			break
		}
		names = append(names, line)
	}
	return names
}

// worktreeCheckoutOf returns the path of a worktree that has the local branch
// checked out, if the repository has one. It reads only.
func worktreeCheckoutOf(repo, branch string) (string, bool, error) {
	out, err := worktreeBusy(repo, runMerge, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return "", false, err
	}
	dir := ""
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			dir = strings.TrimPrefix(line, "worktree ")
		case line == "branch refs/heads/"+branch:
			return dir, true, nil
		}
	}
	return "", false, nil
}

// ontoMoveHook runs between the landing's last read and its compare-and-set
// ref move; nil outside the tests, where it stands for a concurrent branch
// move (the landmerge.go landCheck pattern).
var ontoMoveHook func(repo, branch string)

// ontoPostScan answers the checked-out scan that runs after a completed move.
// It is worktreeCheckoutOf outside the tests, which replace it to stand for a
// checkout that appeared during the landing, or for a failed scan.
var ontoPostScan = worktreeCheckoutOf

// ontoRevert runs the second compare-and-set that moves the captured tip back
// when the post-move scan refuses the landing; replaced only in the test of a
// failed revert.
var ontoRevert = func(repo, ref, restore, current string) (string, error) {
	return runMerge(repo, "update-ref", ref, restore, current)
}

// LandOntoBranch lands commit onto the existing local branch named branch,
// returns the branch tip the landing results in, and never rewrites history: a
// branch already holding commit answers its current tip; a branch at an
// ancestor of commit fast-forwards onto it; any other branch gains one merge
// commit whose parents are its tip and commit, so the landed commits join with
// their original shas. The branch is read once, and every later call and move
// uses that captured tip: every update-ref is a compare-and-set on it, so a
// branch that moved while the landing was computed is refused and left as the
// other writer set it.
//
// A branch checked out in a worktree is refused before the move, and the scan
// runs again after it: a checkout that appeared during the landing, and a
// failed rescan, both revert the move back to the captured tip. No error path
// leaves the branch moved except one whose revert failed too; that refusal
// names both facts and the landed sha for by-hand work. A conflicting merge is
// refused with its paths. The refusals protect the branch ref, the index and
// the worktrees; merge-tree writes its tree objects even on a conflict, and an
// unreferenced object from a refused move is harmless, collected by git gc.
// LandOntoBranch returns ValidBranchName's refusal for a name it refuses,
// before it reads the branch ref; commit must be a full object id.
func LandOntoBranch(repo, branch, commit, message string) (string, error) {
	if err := guardWrites(repo); err != nil {
		return "", err
	}
	if err := ValidBranchName(repo, branch); err != nil {
		return "", err
	}
	if err := checkObjectID("merged commit", commit); err != nil {
		return "", err
	}
	ref := "refs/heads/" + branch
	tip, err := runMerge(repo, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", fmt.Errorf("git land onto %s: %w", branch, ErrBranchMissing)
		}
		return "", err
	}
	if _, err := runMerge(repo, "merge-base", "--is-ancestor", commit, tip); err == nil {
		return tip, nil
	} else if !notAncestor(err) {
		return "", err
	}
	if dir, ok, err := worktreeCheckoutOf(repo, branch); err != nil {
		return "", err
	} else if ok {
		return "", fmt.Errorf("git land onto %s: the branch is checked out in %s: remove that worktree or check out another branch there first", branch, dir)
	}
	moveTo := ""
	if _, err := runMerge(repo, "merge-base", "--is-ancestor", tip, commit); err == nil {
		moveTo = commit
	} else if !notAncestor(err) {
		return "", err
	} else {
		mt, err := runMerge(repo, "merge-tree", "--write-tree", "--name-only", tip, commit)
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 {
				return "", fmt.Errorf("git land onto %s: the merge conflicts in %s: nothing was moved", branch, UnmergedPathsText(conflictNames(mt)))
			}
			return "", err
		}
		tree := strings.TrimRight(strings.SplitN(mt, "\n", 2)[0], "\r")
		if !objectID(tree) {
			return "", fmt.Errorf("git land onto %s: merge-tree printed %q, not a tree id", branch, tree)
		}
		newCommit, err := runMergeInput(repo, message+"\n", "commit-tree", tree, "-p", tip, "-p", commit)
		if err != nil {
			return "", fmt.Errorf("git land onto %s: build the merge commit: %w", branch, err)
		}
		if !objectID(newCommit) {
			return "", fmt.Errorf("git land onto %s: commit-tree printed %q, not a commit id", branch, newCommit)
		}
		moveTo = newCommit
	}
	if ontoMoveHook != nil {
		ontoMoveHook(repo, branch)
	}
	if _, err := runMerge(repo, "update-ref", ref, moveTo, tip); err != nil {
		return "", fmt.Errorf("git land onto %s: move the branch: %w", branch, err)
	}
	dir, found, serr := ontoPostScan(repo, branch)
	if serr != nil || found {
		if _, rerr := ontoRevert(repo, ref, tip, moveTo); rerr != nil {
			if serr != nil {
				return "", fmt.Errorf("git land onto %s: re-checking the branch's worktrees failed (%v) and reverting the move failed: %v: the branch is at %s, work it out by hand", branch, serr, rerr, moveTo)
			}
			return "", fmt.Errorf("git land onto %s: the branch was checked out in %s during the landing, and reverting the move failed: %v: the branch is at %s, work it out by hand", branch, dir, rerr, moveTo)
		}
		if serr != nil {
			return "", fmt.Errorf("git land onto %s: re-checking the branch's worktrees failed: %v: the move was reverted", branch, serr)
		}
		return "", fmt.Errorf("git land onto %s: the branch was checked out in %s during the landing: the move was reverted; finish in that worktree or remove it, then run the landing again", branch, dir)
	}
	return moveTo, nil
}
