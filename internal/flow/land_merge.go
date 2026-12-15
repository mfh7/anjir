package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// landLockGrace is how long a land lock outlives a crashed holder beyond the
// merge test's own bound.
const landLockGrace = 5 * time.Minute

// defaultLandPoll is the land lock's poll when Deps.Poll is unset.
const defaultLandPoll = 5 * time.Second

// acquireLandLock takes the land lock of base for owner and returns its
// release; without the claim it polls until ttl and then stops outside.
func (d Deps) acquireLandLock(ctx context.Context, base, owner string, ttl time.Duration) (func(), error) {
	key := "land." + base
	deadline := d.clock().Add(ttl)
	for {
		ok, err := d.Ledger.Claim(key, owner, ttl)
		if err != nil {
			return nil, outside(fmt.Errorf("claim the land lock of %s: %w", base, err))
		}
		if ok {
			return func() { _, _ = d.Ledger.ReleaseClaim(key, owner) }, nil
		}
		if !d.clock().Before(deadline) {
			return nil, outside(fmt.Errorf("land busy: %s holds the land lock of %s", d.landHolder(key), base))
		}
		if err := sleepCtx(ctx, d.pollInterval()); err != nil {
			return nil, outside(fmt.Errorf("wait for the land lock of %s: %w", base, err))
		}
	}
}

// landLockTTL is the claim's lifetime: the merge test's bound plus a grace, so
// a crashed holder blocks the next land at most that long.
func (d Deps) landLockTTL() time.Duration {
	return d.workerTimeout() + landLockGrace
}

// landHolder names the owner stored in the claim at key, "another flow" when
// the value cannot be read.
func (d Deps) landHolder(key string) string {
	value, ok, err := d.Ledger.Setting(key)
	if err != nil || !ok {
		return "another flow"
	}
	if _, holder, found := strings.Cut(value, ":"); found && holder != "" {
		return holder
	}
	return "another flow"
}

// pollInterval is the land lock's poll: d.Poll when set, else five seconds.
func (d Deps) pollInterval() time.Duration {
	if d.Poll > 0 {
		return d.Poll
	}
	return defaultLandPoll
}

// land runs the whole land under the land lock of the base: the diffstat, the
// checkout guard, the merge test and the landed-tree check. A merge task stops
// before the lock: its landing is not built yet, so no ref moves and the
// worktree stays for a later part.
func (t *taskState) land(ctx context.Context, d Deps, note func(kind, line string) error) error {
	if t.req.MergeSHA != "" {
		err := errors.New("merge landing is not built yet; worktree kept")
		return t.fail(ctx, d, err.Error(), outside(err))
	}
	release, err := d.acquireLandLock(ctx, t.base, t.id, d.landLockTTL())
	if err != nil {
		return t.fail(ctx, d, stopReason(err), err)
	}
	defer release()

	if err := d.recordDiffstat(t.id, t.repo, t.base, t.branch, t.p); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("record diffstat: %v", err), outside(err))
	}
	if err := d.guardCheckout(ctx, t.id, t.repo, t.dir); err != nil {
		return t.fail(ctx, d, stopReason(err), outside(err))
	}

	verified, ok, err := lastCheckpoint(d.Ledger, t.id)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the verified sha: %v", err), outside(err))
	}
	verifiedSHA := verified.SHA
	emptyVerified := !ok || verifiedSHA == ""
	if emptyVerified {
		verifiedSHA, err = d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
	} else {
		tip, err := d.Git.Head(t.repo, t.branch)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
		if tip != verifiedSHA {
			err := fmt.Errorf("land refused: branch tip %s differs from the verified sha %s", tip, verifiedSHA)
			return t.fail(ctx, d, err.Error(), outside(err))
		}
	}
	baseHead, err := d.Git.Head(t.repo, t.base)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the base head: %v", err), outside(err))
	}
	fork, err := d.Git.MergeBase(t.repo, t.base, verifiedSHA)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the merge base: %v", err), outside(err))
	}

	message := fmt.Sprintf("%s (%s)", t.req.Title, t.id)
	testedTree := ""
	if baseHead == fork {
		var landErr error
		if emptyVerified {
			landErr = d.Git.Land(t.repo, t.branch, t.base, message)
		} else {
			landErr = d.Git.LandVerified(t.repo, t.branch, t.base, message, verifiedSHA)
		}
		if landErr != nil {
			return t.fail(ctx, d, fmt.Sprintf("land failed: %v", landErr), landCause(landErr))
		}
	} else {
		testedTree, err = t.landMerge(ctx, d, note, message, verifiedSHA, baseHead)
		if err != nil {
			return err
		}
	}
	mainSHA, err := d.Git.Head(t.repo, t.base)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the landed sha: %v", err), outside(err))
	}
	if testedTree != "" {
		landedTree, err := d.Git.TreeOf(t.repo, mainSHA)
		if err != nil {
			return t.fail(ctx, d, fmt.Sprintf("read the landed tree: %v", err), outside(err))
		}
		if landedTree != testedTree {
			return t.fail(ctx, d, errLandTreeMismatch.Error(), outside(errLandTreeMismatch))
		}
	}
	if err := note("merge", fmt.Sprintf("landed %s into %s as %s; verified %s", t.branch, t.base, mainSHA, verifiedSHA)); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	return nil
}

// landMerge tests the verified commit on the base with mergeTestAt, lands it
// and returns the tested tree; errors are finalized.
func (t *taskState) landMerge(ctx context.Context, d Deps, note func(kind, line string) error, message, verifiedSHA, baseHead string) (string, error) {
	tree, g, cleanup, err := t.mergeTestAt(ctx, d, note, verifiedSHA, baseHead)
	defer cleanup()
	if err != nil {
		return "", err
	}
	if g.testErr != nil {
		saved, saveErr := writeGateLog(d.ReportDir, t.id, g.out)
		line := landFailLine(t.base, shortSHA(baseHead), g.cmd, g.out, saved, d.ReportDir, saveErr)
		if err := note("test", line); err != nil {
			return "", t.fail(ctx, d, err.Error(), err)
		}
		return "", t.fail(ctx, d, fmt.Sprintf("tests fail on the merge with %s at %s", t.base, shortSHA(baseHead)), outside(g.testErr))
	}
	if err := note("test", fmt.Sprintf("land: %s moved to %s; the tests passed on the merge", t.base, shortSHA(baseHead))); err != nil {
		return "", t.fail(ctx, d, err.Error(), err)
	}

	now, err := d.Git.Head(t.repo, t.base)
	if err != nil {
		return "", t.fail(ctx, d, fmt.Sprintf("read the base head: %v", err), outside(err))
	}
	if now != baseHead {
		err := fmt.Errorf("land refused: %s moved during the merge test", t.base)
		return "", t.fail(ctx, d, err.Error(), outside(err))
	}
	if err := d.Git.LandVerified(t.repo, t.branch, t.base, message, verifiedSHA); err != nil {
		return "", t.fail(ctx, d, fmt.Sprintf("land failed: %v", err), landCause(err))
	}
	return tree, nil
}

// mergeTestAt tests verifiedSHA squashed onto the commit at in the task's land
// worktree on its land branch, and returns the staged tree with the test
// result. It writes no test line and decides no stop for a red test: the
// caller does. A failure to add the worktree or to squash is finalized here.
// cleanup removes the land worktree, is never nil, and the caller defers it
// right after the call.
func (t *taskState) mergeTestAt(ctx context.Context, d Deps, note func(kind, line string) error, verifiedSHA, at string) (tree string, g gate, cleanup func(), err error) {
	landDir := t.dir + ".land"
	branch := landBranch(t.id)
	cleanup = func() {}
	removeLandWorktree(d, t.repo, landDir, branch, note)
	if err := d.Git.AddLandWorktree(t.repo, landDir, branch, at); err != nil {
		return "", gate{}, cleanup, t.fail(ctx, d, fmt.Sprintf("add the land worktree: %v", err), outside(err))
	}
	cleanup = func() { removeLandWorktree(d, t.repo, landDir, branch, note) }

	tree, err = d.Git.SquashInto(landDir, verifiedSHA)
	if err != nil {
		return "", gate{}, cleanup, t.fail(ctx, d, fmt.Sprintf("land failed: %v", err), landCause(err))
	}

	testCtx, cancel := context.WithTimeout(ctx, d.workerTimeout())
	defer cancel()
	rc := requiredCheck{cmd: t.p.RequiredTests.Cmd, pass: t.p.RequiredTests.Pass, names: t.req.RequiredTests}
	return tree, d.testsAt(testCtx, landDir, t.p.TestCmd, t.req.ExtraTestCmd, rc), cleanup, nil
}

// landBranch is the branch the land worktree of a task is checked out on.
func landBranch(id string) string { return "anjir2-land/" + id }

// removeLandWorktree removes the land worktree at dir and its branch. A
// failure is one warning event, never a stop.
func removeLandWorktree(d Deps, repo, dir, branch string, note func(kind, line string) error) {
	if err := d.Git.RemoveLandWorktree(repo, dir, branch); err != nil {
		_ = note("watchdog", fmt.Sprintf("warning: land worktree not removed: %v", err))
	}
}

// shortSHA is the first seven characters of a sha, or the whole short sha.
func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// cutLine cuts line to max runes, ending it with "..." when it was longer.
func cutLine(line string, max int) string {
	runes := []rune(line)
	if len(runes) <= max {
		return line
	}
	return string(runes[:max-3]) + "..."
}

// errLandTreeMismatch is the stop of a land whose commit holds another tree
// than the one the merge test passed.
var errLandTreeMismatch = errors.New("the landed tree differs from the tested merge")
