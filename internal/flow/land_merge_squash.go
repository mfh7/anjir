package flow

import (
	"context"
	"errors"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// landSquashMerge lands a merge task in the project's squash style: the ticket
// lands as its usual squash commit, and one record commit follows whose parents
// are that squash commit and the merged sha, so the first-parent line shows the
// squash commit and then the record commit on top of it, both naming the
// ticket. tree is the tree the proof or the merge test accepted; every stop
// goes through t.fail and keeps the worktree.
//
// It reads the base tree first: when it already holds tree, the squash commit
// is on the base (a crash between the two commits, or a merge that changes no
// file) and only the record commit is made, with the base head as its first
// parent. lastRun is the setting read at the start of the landing: with it on,
// the re-read before the squash also happens on an unmoved base, since the
// last run took minutes like a moved-base test.
func (t *taskState) landSquashMerge(ctx context.Context, d Deps, message, verifiedSHA, baseHead, tree string, lastRun bool) (testedTree, landedSHA string, err error) {
	baseTree, err := d.Git.TreeOf(t.repo, baseHead)
	if err != nil {
		return "", "", t.fail(ctx, d, fmt.Sprintf("read the base tree: %v", err), outside(err))
	}
	squash := baseHead
	if tree != baseTree {
		if baseHead != t.req.MergeBase || lastRun {
			now, headErr := d.Git.Head(t.repo, t.base)
			if headErr != nil {
				return "", "", t.fail(ctx, d, fmt.Sprintf("read the base head: %v", headErr), outside(headErr))
			}
			if now != baseHead {
				moved := fmt.Errorf("land refused: %s moved during the merge test", t.base)
				return "", "", t.fail(ctx, d, moved.Error(), outside(moved))
			}
		}
		// The verified sha is never empty on the merge path: the branch-tip
		// fallback filled it before the proof.
		if landErr := d.Git.LandVerified(t.repo, t.branch, t.base, message, verifiedSHA); landErr != nil {
			return "", "", t.fail(ctx, d, fmt.Sprintf("land failed: %v", landErr), landCause(landErr))
		}
		squash, err = d.Git.Head(t.repo, t.base)
		if err != nil {
			return "", "", t.fail(ctx, d, fmt.Sprintf("read the squash commit: %v", err), outside(err))
		}
		squashTree, treeErr := d.Git.TreeOf(t.repo, squash)
		if treeErr != nil {
			return "", "", t.fail(ctx, d, fmt.Sprintf("read the squash tree: %v", treeErr), outside(treeErr))
		}
		if squashTree != tree {
			return "", "", t.fail(ctx, d, errLandTreeMismatch.Error(), outside(errLandTreeMismatch))
		}
	}
	// tree equals TreeOf(squash) here, so LandMergeCommit's own tree re-read
	// pins the record commit to the squash tree before its fast-forward.
	recorded, landErr := d.Git.LandMergeCommit(t.repo, t.base,
		fmt.Sprintf("record merge of %s (%s)", shortSHA(t.req.MergeSHA), t.id), tree, squash, t.req.MergeSHA)
	if landErr != nil {
		reason := fmt.Sprintf("land failed: %v", landErr)
		if errors.Is(landErr, gitx.ErrAlreadyMerged) {
			reason = fmt.Sprintf("land refused: %s is already merged into %s; worktree kept", t.req.MergeSHA, t.base)
		}
		return "", "", t.fail(ctx, d, reason, landCause(landErr))
	}
	return tree, recorded, nil
}
