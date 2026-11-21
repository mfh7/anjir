package flow

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// applyLockKey is the repo-wide apply lock. The ledger is the repo's own, so
// the key is per repo: one apply runs at a time.
const applyLockKey = "apply"

// applyReady runs the apply stage of a ready task: it refuses a task it cannot
// apply, takes the repo's apply lock, checks that the main checkout is clean
// and claims the task. In this build it ends before the write, so the task
// goes back to ready with one line that says why.
func (d Deps) applyReady(ctx context.Context, repo string, p config.Project, task ledger.Task, r Request, worktree string, clientPID int, dryRun bool, opts ContinueOptions) (string, error) {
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
			line += "; the head is the fork, no re-test"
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
	return t.backToReady(ctx, d, fmt.Sprintf("the write step is not built yet (LANDMODE L4a2b2); %s stays ready", id))
}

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
