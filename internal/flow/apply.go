package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// applyLockKey is the repo-wide apply lock. The ledger is the repo's own, so
// the key is per repo: one apply runs at a time.
const applyLockKey = "apply"

// applyWritingPrefix starts the dispatch line an apply records just before it
// writes the tested tree into the main checkout.
const applyWritingPrefix = "apply: writing onto "

// applyReady runs the apply stage of a ready task, from the refusals to done:
// it refuses a task it cannot apply, takes the repo's apply lock, checks that
// the main checkout is clean, claims the task and writes the verified change
// into the main checkout's working tree. It makes no commit.
func (d Deps) applyReady(ctx context.Context, repo string, p config.Project, task ledger.Task, r Request, worktree string, clientPID int, dryRun bool, opts ContinueOptions) (string, error) {
	lastRun := d.lastRunOn()
	id := task.ID
	refuse := func(reason string) (string, error) {
		return id, errors.New(continueRefused + reason)
	}
	missing := fmt.Sprintf("the worktree %s of ready task %s is missing; close it", worktree, id)
	if opts.Reviewer != (Lane{}) {
		return refuse("a ready task takes no reviewer lane change")
	}
	if p.Land.Mode != config.LandApply {
		return refuse(fmt.Sprintf("task %s is ready for apply mode, but [land] mode is not apply; set mode = \"apply\" again or close it", id))
	}
	if worktree == "" {
		return refuse(missing)
	}
	if _, err := os.Stat(worktree); err != nil {
		if os.IsNotExist(err) {
			return refuse(missing)
		}
		return refuse(fmt.Sprintf("read the worktree %s: %v", worktree, err))
	}
	start, err := readApplyStart(d.ReportDir, id)
	if err != nil {
		return refuse(err.Error())
	}
	head, branch, err := d.Git.CheckoutHead(repo)
	if err != nil {
		return refuse(fmt.Sprintf("read the main checkout: %v", err))
	}
	name := branch
	if name == "" {
		name = "detached HEAD"
	}
	if dryRun {
		clean, err := d.Git.Clean(repo)
		if err != nil {
			return refuse(fmt.Sprintf("read the main checkout: %v", err))
		}
		line := fmt.Sprintf("continue %s: apply onto %s at %s", id, name, shortSHA(head))
		if head == start.fork {
			if lastRun {
				line += "; the head is the fork, one run on this computer before the write"
			} else {
				line += "; the head is the fork, no re-test"
			}
		} else {
			line += fmt.Sprintf("; re-test on %s at %s", name, shortSHA(head))
		}
		if !clean {
			line += fmt.Sprintf("; the main checkout is not clean, %s stays ready", id)
		}
		return line, nil
	}
	ok, err := d.Ledger.Claim(applyLockKey, id, d.landLockTTL())
	if err != nil {
		return refuse(fmt.Sprintf("claim the apply lock: %v", err))
	}
	if !ok {
		if d.landHolder(applyLockKey) == id {
			return fmt.Sprintf("continue %s: the apply lock is held by %s itself, from an apply that ended without releasing it or one that runs now; it expires at most %s after it was taken; %s stays ready", id, id, d.landLockTTL(), id), nil
		}
		return fmt.Sprintf("continue %s: an apply runs (%s); %s stays ready", id, d.landHolder(applyLockKey), id), nil
	}
	defer func() { _, _ = d.Ledger.ReleaseClaim(applyLockKey, id) }()
	clean, err := d.Git.Clean(repo)
	if err != nil {
		return refuse(fmt.Sprintf("read the main checkout: %v", err))
	}
	if !clean {
		return fmt.Sprintf("continue %s: the main checkout is not clean; %s stays ready", id, id), nil
	}
	// The first head read came before the lock; the run must write onto the
	// head it re-reads under it.
	head, branch, err = d.Git.CheckoutHead(repo)
	if err != nil {
		return refuse(fmt.Sprintf("read the main checkout: %v", err))
	}
	name = branch
	if name == "" {
		name = "detached HEAD"
	}
	claimed, err := d.Ledger.ClaimClientPID(id, clientPID, d.pid())
	if err != nil {
		return refuse(fmt.Sprintf("claim the task: %v", err))
	}
	if !claimed {
		return refuse("another client took the task")
	}
	t := &taskState{id: id, repo: repo, base: branch, branch: task.Branch, dir: worktree, req: r, p: p, runs: newRunBook(d.Ledger)}
	if err := t.noter(d)("dispatch", fmt.Sprintf("apply: onto %s at %s", name, shortSHA(head))); err != nil {
		return id, t.fail(ctx, d, err.Error(), err)
	}
	if err := d.Ledger.SetStatus(id, "working"); err != nil {
		return id, t.fail(ctx, d, fmt.Sprintf("set status working: %v", err), outside(err))
	}
	return t.applyWrite(ctx, d, start, head, name, lastRun)
}

// applyWrite writes the verified change into the working tree of the main
// checkout and ends the task done: no index change, no commit, no branch, no
// push. An apply onto a head that is not the task's fork re-tests the change
// on that head first, and a red test there stops the task. With lastRun on,
// the fork gets a last test run on this computer too.
func (t *taskState) applyWrite(ctx context.Context, d Deps, start applyStart, head, name string, lastRun bool) (string, error) {
	note := t.noter(d)
	verified, err := t.verifiedSHA(ctx, d)
	if err != nil {
		return t.id, err
	}
	var tree string
	last := lastRun && head == start.fork
	if head == start.fork && !lastRun {
		tree, err = d.Git.TreeOf(t.repo, verified)
		if err != nil {
			return t.id, t.fail(ctx, d, fmt.Sprintf("read the tested tree: %v", err), outside(err))
		}
	} else {
		var g gate
		var cleanup func()
		tree, g, cleanup, err = t.mergeTestAt(ctx, d, note, verified, head)
		defer cleanup()
		if err != nil {
			return t.id, err
		}
		if g.testErr != nil {
			_, _ = writeGateLog(d.ReportDir, t.id, g.out)
			line := fmt.Sprintf("apply: tests fail on %s at %s: %s", name, shortSHA(head), g.cmd)
			stop := fmt.Sprintf("tests fail on %s at %s", name, shortSHA(head))
			if last {
				line = fmt.Sprintf("apply: last run on this computer failed on %s at %s: %s", name, shortSHA(head), g.cmd)
				stop = fmt.Sprintf("last run on this computer failed: tests fail on %s at %s", name, shortSHA(head))
			}
			if err := note("test", cutLine(line, maxGateLine)); err != nil {
				return t.id, t.fail(ctx, d, err.Error(), err)
			}
			return t.id, t.fail(ctx, d, stop, outside(g.testErr))
		}
		pass := fmt.Sprintf("apply: %s at %s is not the fork; the tests passed on the merge", name, shortSHA(head))
		if last {
			pass = fmt.Sprintf("apply: last run on this computer at %s %s; the tests passed on the merge", name, shortSHA(head))
		}
		if err := note("test", pass); err != nil {
			return t.id, t.fail(ctx, d, err.Error(), err)
		}
		now, nowBranch, err := d.Git.CheckoutHead(t.repo)
		if err != nil {
			return t.id, t.fail(ctx, d, fmt.Sprintf("read the main checkout: %v", err), outside(err))
		}
		if now != head || nowBranch != t.base {
			return t.backToReady(ctx, d, fmt.Sprintf("%s moved during the test; %s stays ready", name, t.id))
		}
	}
	clean, err := d.Git.Clean(t.repo)
	if err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("read the main checkout: %v", err), outside(err))
	}
	if !clean {
		return t.backToReady(ctx, d, fmt.Sprintf("the main checkout is not clean; %s stays ready", t.id))
	}
	if err := note("dispatch", fmt.Sprintf("%s%s at %s", applyWritingPrefix, name, shortSHA(head))); err != nil {
		return t.id, t.fail(ctx, d, err.Error(), err)
	}
	files, err := d.Git.ApplyTree(t.repo, head, tree)
	if err != nil {
		switch {
		case errors.Is(err, gitx.ErrApplyConflict):
			return t.id, t.fail(ctx, d, fmt.Sprintf("apply refused: git apply found conflicts in %s; nothing was written", conflictPaths(err)), err)
		case errors.Is(err, gitx.ErrNothingToLand):
			return t.id, t.fail(ctx, d, fmt.Sprintf("apply refused: nothing to apply, the tested tree equals %s at %s", name, shortSHA(head)), err)
		}
		return t.id, t.fail(ctx, d, fmt.Sprintf("apply failed: %v", err), outside(err))
	}
	got, err := d.Git.WorkTreeTree(t.repo)
	if err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("read the applied tree: %v; the applied files stay in the main checkout", err), outside(err))
	}
	if got != tree {
		return t.id, t.fail(ctx, d, errApplyTreeMismatch.Error(), errApplyTreeMismatch)
	}
	// The list is kept before the applied event: a guard of a parallel task that
	// reads the event also reads the list it belongs to. A list that cannot be
	// written stops the task here, with the files left where they are.
	if err := writeAppliedList(d.ReportDir, t.id, files); err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("record the applied files: %v; the applied files stay in the main checkout", err), outside(err))
	}
	if err := note("merge", fmt.Sprintf("applied %s onto %s at %s: %d files, not committed", t.id, name, shortSHA(head), len(files))); err != nil {
		return t.id, t.fail(ctx, d, err.Error(), err)
	}
	if err := t.finishApplied(ctx, d); err != nil {
		return t.id, err
	}
	return fmt.Sprintf("continue %s: applied onto %s at %s: %d files, not committed", t.id, name, shortSHA(head), len(files)), nil
}

// finishApplied ends an applied task: it removes the worktree and the branch
// unless the worktree is already gone, plans and stops what the task left
// running and records the result as one watchdog line, sets the status done
// and removes the scratch folder. A cleanup failure stops the task with the
// joined error; a reap result never changes the end.
func (t *taskState) finishApplied(ctx context.Context, d Deps) error {
	p := d.planEnd(ctx, t.repo, t.id, t.dir, "")
	var cleanupErr error
	if _, err := os.Stat(t.dir); os.IsNotExist(err) {
		t.dir = "" // gone; finalize must not claim it is kept
	} else if err := d.Git.RemoveWorktree(t.repo, t.dir, t.branch); err != nil {
		cleanupErr = errors.Join(cleanupErr, outside(fmt.Errorf("remove worktree: %w", err)))
	} else {
		t.dir = "" // gone; finalize must not claim it is kept
	}
	_ = d.reapEnd(ctx, t.id, p)
	if err := d.Ledger.SetStatus(t.id, "done"); err != nil {
		cleanupErr = errors.Join(cleanupErr, outside(fmt.Errorf("set status done: %w", err)))
	}
	if cleanupErr != nil {
		return t.fail(ctx, d, fmt.Sprintf("cleanup after the apply failed: %v", cleanupErr), cleanupErr)
	}
	d.removeScratch(t.repo, t.id)
	return nil
}

// conflictPaths names the paths of a refused apply, at most the first five,
// from the error ApplyTree wraps ErrApplyConflict in.
func conflictPaths(err error) string {
	rest := strings.TrimPrefix(err.Error(), gitx.ErrApplyConflict.Error()+": ")
	paths := strings.Split(rest, ", ")
	if len(paths) > 5 {
		return strings.Join(paths[:5], ", ") + ", ..."
	}
	return rest
}

// errApplyTreeMismatch is the stop of an apply whose written working tree
// holds another tree than the one the test passed.
var errApplyTreeMismatch = errors.New("the applied tree differs from the tested tree; the applied files stay in the main checkout")

// backToReady ends an apply that cannot go on: one dispatch event that says
// why, the status back to ready, and the line the caller prints. The worktree,
// the branch and the start state stay for the next continue.
func (t *taskState) backToReady(ctx context.Context, d Deps, why string) (string, error) {
	if err := t.noter(d)("dispatch", "apply: "+why); err != nil {
		return t.id, t.fail(ctx, d, err.Error(), err)
	}
	if err := d.Ledger.SetStatus(t.id, "ready"); err != nil {
		return t.id, t.fail(ctx, d, fmt.Sprintf("set status ready: %v", err), outside(err))
	}
	return "continue " + t.id + ": " + why, nil
}
