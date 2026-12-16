package flow

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// adoptLockKey is the repo-wide adopt lock of the main checkout. The ledger is
// the repo's own, so the key is per repo: one adopter runs at a time.
const adoptLockKey = "adopt"

// adoptAbortReserve is the time the fence before the abort keeps for AbortMerge:
// it runs at most three git calls, each bounded at 2 minutes (merge --abort,
// rev-parse --git-path, status). The reserve is added to the land TTL so the
// steps before the abort keep the whole land TTL even with the shortest worker
// timeout (1 minute).
const adoptAbortReserve = 6 * time.Minute

// adoptCarriedPrefix starts the dispatch line an adopt records after the merge
// paths of the main checkout are carried into the task worktree.
const adoptCarriedPrefix = "adopt: carried from "

// adoptAbortedPrefix starts the dispatch line an adopt records after the merge
// in the main checkout was aborted. Recovery reads it to tell an adopt whose
// abort ran from one that stopped before it.
const adoptAbortedPrefix = "adopt: aborted the merge in "

// AdoptRefusal is the refusal of a main checkout whose merge state holds
// entries run cannot carry. Every refused entry is named, uncapped, each as
// "XY path" so the user sees the status columns; the user clears them and
// reruns the same line.
func AdoptRefusal(repo, sha string, refused []string) error {
	return fmt.Errorf("repo %s is mid-merge with changes run cannot carry: %s; stage or revert each of them, then rerun anjir2 run --merge %s \"<task>\"",
		repo, strings.Join(refused, ", "), sha)
}

// adoptMainMerge carries a half-finished merge of the main checkout into the
// task worktree after the replay, then aborts the merge in the main checkout
// under one deadline. One adopter per main checkout runs at a time through the
// adopt lock, and the lock's expiry is the deadline of the whole adopt.
//
// The fence before the abort re-checks the main checkout against the carry: a
// SameFiles read of the carried paths, then a merge state read, then the
// cancel, holder and deadline checks, then the abort. The re-check narrows the
// window a hand edit can fall into but does not close it: a byte edit of a
// carried path made after its own compare and before git merge --abort is not
// caught, and the window grows with the paths compared after it and with the
// merge state read; a list change or an unstaged entry is caught up to the
// merge state read. An index-only edit that rewrites a conflict stage of an
// unmerged path, such as one made with git update-index --index-info, keeps
// the path unmerged with the same disk bytes and is covered by neither the
// carry nor the re-check. An edit that writes a stage-0 entry instead, such as
// one made with git update-index --cacheinfo, ends the conflict and so is a
// list change or an unstaged entry.
//
// Every stop before the abort wrote nothing in the main checkout, so it says
// so and the user can rerun the same line; every stop from the abort on names
// the worktree that holds the carried merge and the rerun line.
func (t *taskState) adoptMainMerge(ctx context.Context, d Deps) error {
	repo, sha := t.repo, t.req.MergeSHA
	// stopBefore is the error of a stop before the abort: this run wrote
	// nothing in the main checkout, and it does not claim the checkout is still
	// mid-merge, because another adopter may have aborted it meanwhile.
	stopBefore := func(cause string) error {
		err := fmt.Errorf("adopt merge %s: %s; this run wrote nothing in the main checkout %s", sha, cause, repo)
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	// stopAfter is the error of a stop at or after the abort: the worktree
	// holds the merge and the carried paths, and the user reruns the line.
	stopAfter := func(cause string) error {
		err := fmt.Errorf("adopt merge %s: %s; the worktree %s holds the merge and the carried paths; rerun anjir2 run --merge %s \"<task>\" from a clean checkout",
			sha, cause, t.dir, sha)
		return t.fail(ctx, d, err.Error(), outside(err))
	}

	// Step 1: the claim serializes adopters of this main checkout and its
	// expiry is the deadline of the whole adopt. No wait, no retry.
	ttl := d.landLockTTL() + adoptAbortReserve
	deadline := d.clock().Add(ttl)
	ok, err := d.Ledger.Claim(adoptLockKey, t.id, ttl)
	if err != nil {
		return stopBefore(fmt.Sprintf("claim the adopt lock: %v", err))
	}
	if !ok {
		return stopBefore(fmt.Sprintf("another adopt of the main checkout runs (%s)", d.landHolder(adoptLockKey)))
	}
	defer func() { _, _ = d.Ledger.ReleaseClaim(adoptLockKey, t.id) }()

	// Step 2: the main checkout still holds the merge this task replays. An
	// absent, moved or unreadable MERGE_HEAD stops here.
	head, present, err := d.Git.MergeHead(repo)
	if err != nil {
		return stopBefore(fmt.Sprintf("read MERGE_HEAD of %s: %v", repo, err))
	}
	if !present || head != sha {
		return stopBefore(fmt.Sprintf("the main checkout no longer holds MERGE_HEAD %s", sha))
	}

	// Step 3: the main checkout stands where the worktree started, so the
	// carry copies between two checkouts of the same commit.
	branch, err := d.Git.CurrentBranch(repo)
	if err != nil {
		return stopBefore(fmt.Sprintf("read the main checkout %s: %v", repo, err))
	}
	baseHead, err := d.Git.Head(repo, t.base)
	if err != nil {
		return stopBefore(fmt.Sprintf("read the main checkout %s: %v", repo, err))
	}
	if branch != t.base || baseHead != t.req.MergeBase {
		return stopBefore(fmt.Sprintf("the main checkout %s is not on %s at %s", repo, t.base, t.req.MergeBase))
	}

	// Step 4: a fresh merge state read after the replay, because a read made
	// before the task can be stale. Refused entries stop before any write in
	// either checkout beyond the replay.
	unmerged, changed, refused, err := d.Git.MergeState(repo)
	if err != nil {
		return stopBefore(fmt.Sprintf("read the merge state of %s: %v", repo, err))
	}
	if len(refused) > 0 {
		return stopBefore(AdoptRefusal(repo, sha, refused).Error())
	}

	// Step 5: the carry into the task worktree, which never writes in repo.
	if err := d.Git.CarryMergePaths(repo, t.dir, t.req.MergeBase, unmerged, changed); err != nil {
		return stopBefore(fmt.Sprintf("carry the merge paths into %s: %v", t.dir, err))
	}

	// Step 6: the carried line names the whole lists by count and shows their
	// paths capped; the lists themselves stay whole.
	note := t.noter(d)
	carried := fmt.Sprintf("%s%s: %d unmerged, %d changed: %s", adoptCarriedPrefix, repo,
		len(unmerged), len(changed), UnmergedPathsText(slices.Concat(unmerged, changed)))
	if err := note("dispatch", carried); err != nil {
		return stopBefore(err.Error())
	}

	// Step 7: the fence before the only write in the main checkout. It opens
	// with the re-check of the main checkout against the carry: SameFiles
	// compares the bytes of every carried path, then the merge state read
	// catches a path staged, unstaged or resolved since that compare. Then a
	// cancel, a lost claim or a deadline with less than the abort's reserve left
	// stops here, before git touches the main checkout.
	//
	// The replay's own extra paths need no byte check and SameFiles does not
	// read them: such a path sits in no status entry of main, so main holds it
	// at HEAD's state in index and disk. A later edit of it in main either
	// stages it, which moves it into the changed list, or leaves it unstaged,
	// which makes it a refused entry; the merge state read below catches both.
	differ, err := d.Git.SameFiles(repo, t.dir, slices.Concat(unmerged, changed))
	if err != nil {
		return stopBefore(fmt.Sprintf("compare the carried paths with %s before the abort: %v", repo, err))
	}
	if len(differ) > 0 {
		return stopBefore(fmt.Sprintf("the main checkout %s changed since the carry: %s", repo, strings.Join(differ, ", ")))
	}
	againUnmerged, againChanged, againRefused, err := d.Git.MergeState(repo)
	if err != nil {
		return stopBefore(fmt.Sprintf("read the merge state of %s before the abort: %v", repo, err))
	}
	if moved := changedSinceCarry(unmerged, changed, againUnmerged, againChanged, againRefused); len(moved) > 0 {
		return stopBefore(fmt.Sprintf("the main checkout %s changed since the carry: %s", repo, strings.Join(moved, ", ")))
	}
	if err := ctx.Err(); err != nil {
		return stopBefore(fmt.Sprintf("cancelled before the abort: %v", err))
	}
	if holder := d.landHolder(adoptLockKey); holder != t.id {
		return stopBefore(fmt.Sprintf("the adopt lock is no longer held by %s (now %s)", t.id, holder))
	}
	if d.clock().Add(adoptAbortReserve).After(deadline) {
		return stopBefore("the adopt deadline passed before the abort")
	}

	// Step 8: the abort in the main checkout. AbortMerge checks what the abort
	// left with bounded reads, so no separate clean read runs here.
	if err := d.Git.AbortMerge(repo); err != nil {
		return stopAfter(err.Error())
	}

	// Step 9: the abort line recovery reads to let a resume or a continue of
	// the task go on as an ordinary merge task. A record error here leaves a
	// clean main checkout without the line, which recovery refuses with the
	// rerun line.
	if err := note("dispatch", adoptAbortedPrefix+repo+"; the main checkout is clean"); err != nil {
		return stopAfter(err.Error())
	}
	return nil
}

// changedSinceCarry compares a fresh merge state read of the main checkout
// with the carried lists and names what changed: every refused entry as the
// read gave it, then each path that sits in exactly one of the two unmerged
// lists or in exactly one of the two changed lists, sorted and each path once.
// The lists compare as sets, so the same paths in another order do not differ,
// and a path that moved from unmerged to changed is named once.
func changedSinceCarry(unmerged, changed, nowUnmerged, nowChanged, refused []string) []string {
	var moved []string
	for _, pair := range [][2][]string{{unmerged, nowUnmerged}, {changed, nowChanged}} {
		moved = append(moved, oneSide(pair[0], pair[1])...)
	}
	slices.Sort(moved)
	return append(slices.Clone(refused), slices.Compact(moved)...)
}

// oneSide lists the paths that sit in exactly one of a and b.
func oneSide(a, b []string) []string {
	inA := make(map[string]bool, len(a))
	for _, path := range a {
		inA[path] = true
	}
	inB := make(map[string]bool, len(b))
	for _, path := range b {
		inB[path] = true
	}
	var out []string
	for _, paths := range [][]string{a, b} {
		for _, path := range paths {
			if inA[path] != inB[path] {
				out = append(out, path)
			}
		}
	}
	return out
}

// adoptAborted reports whether events hold the dispatch line an adopt records
// after it aborted the merge in the main checkout. With it the task is an
// ordinary merge task; without it the main checkout may still be mid-merge.
func adoptAborted(events []ledger.Event) bool {
	for _, ev := range events {
		if ev.Kind == "dispatch" && strings.HasPrefix(ev.Line, adoptAbortedPrefix) {
			return true
		}
	}
	return false
}

// adoptPending is the refusal of a resume or a continue of an adopted task
// whose ledger records no abort of the merge in the main checkout: the main
// checkout may still be mid-merge, so the user checks it and reruns the line.
func adoptPending(sha string) error {
	return fmt.Errorf("merge %s was adopted from the main checkout, but the ledger records no abort of that merge there, so the main checkout may still be mid-merge; check it, then rerun anjir2 run --merge %s \"<task>\"", sha, sha)
}
