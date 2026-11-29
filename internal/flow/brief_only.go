package flow

import (
	"context"
	"fmt"
)

// BriefOnlyClose is the close reason of a brief-only task whose brief round did
// not block.
const BriefOnlyClose = "brief only: the brief round did not block; no writer started"

// endBriefOnly ends a brief-only task after its brief round: the task closes
// with BriefOnlyClose first, then the worktree, branch and scratch folder go.
// A blocking round never gets here: it stopped the task with its gaps.
func (t *taskState) endBriefOnly(ctx context.Context, d Deps) error {
	// The task is still in its brief round's status, which the ledger's
	// CloseTask refuses, so the close event and the status are written here.
	if err := d.Ledger.AddEvent(t.id, "close", BriefOnlyClose); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("record the brief-only close: %v", err), outside(err))
	}
	if err := d.Ledger.SetStatus(t.id, "closed"); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("close the brief-only task: %v", err), outside(err))
	}
	// The task is closed: a failed removal keeps that status (finalize would
	// set it to stopped) and names the tree left behind.
	if err := d.Git.RemoveWorktree(t.repo, t.dir, t.branch); err != nil {
		_ = d.Ledger.AddEvent(t.id, "watchdog", fmt.Sprintf("warning: worktree %s not removed after the brief-only close: %v", t.dir, err))
		return fmt.Errorf("task %s closed, worktree %s not removed: %w", t.id, t.dir, err)
	}
	t.dir = ""
	d.removeScratch(t.repo, t.id)
	return nil
}
