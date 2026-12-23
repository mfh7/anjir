package flow

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// BriefOnlyClose is the close reason of a brief-only task whose brief round did
// not block.
const BriefOnlyClose = "brief only: the brief round did not block; no writer started"

// endBriefOnly ends a brief-only task after its brief round: the task closes
// with BriefOnlyClose first, then the worktree, branch and scratch folder go.
// It plans by its marks before RemoveWorktree and records one watchdog line
// after it, even when the removal fails; that line never changes the close. A
// blocking round never gets here: it stopped the task with its gaps.
func (t *taskState) endBriefOnly(ctx context.Context, d Deps) error {
	// The task is still in its brief round's status, which the ledger's
	// CloseTask refuses, so the close event and the status are written here.
	if err := d.Ledger.AddEvent(t.id, "close", BriefOnlyClose); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("record the brief-only close: %v", err), outside(err))
	}
	if err := d.Ledger.SetStatus(t.id, "closed"); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("close the brief-only task: %v", err), outside(err))
	}
	// Only a reviewer's OK passes the brief; a skipped round passes nothing.
	// A failed record leaves the task closed: the launch reviews the brief again.
	events, err := d.Ledger.Events(t.id)
	if err == nil && briefPassed(events) {
		err = d.Ledger.SetSetting(BriefPassedKey(t.req.Prompt, t.req.Scope), t.id)
	}
	if err != nil {
		warn := fmt.Sprintf("warning: the passed brief is not recorded, its launch reviews it again: %v", err)
		if aerr := d.Ledger.AddEvent(t.id, "watchdog", warn); aerr != nil {
			briefNotice(fmt.Sprintf("%s (the warning event is not recorded either: %v)", warn, aerr))
		}
	}
	// The task is closed: a failed removal keeps that status (finalize would
	// set it to stopped) and names the tree left behind.
	p := d.planEnd(ctx, t.repo, t.id, t.dir, "")
	removeErr := d.Git.RemoveWorktree(t.repo, t.dir, t.branch)
	_ = d.reapEnd(ctx, t.id, p)
	if removeErr != nil {
		_ = d.Ledger.AddEvent(t.id, "watchdog", fmt.Sprintf("warning: worktree %s not removed after the brief-only close: %v", t.dir, removeErr))
		return fmt.Errorf("task %s closed, worktree %s not removed: %w", t.id, t.dir, removeErr)
	}
	t.dir = ""
	d.removeScratch(t.repo, t.id)
	return nil
}

// briefPassed reports whether the task's brief round ended in a reviewer's OK.
func briefPassed(events []ledger.Event) bool {
	for _, ev := range events {
		if ev.Kind == "verdict" && ev.Line == "brief: OK" {
			return true
		}
	}
	return false
}
