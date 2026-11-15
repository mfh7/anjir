package flow

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// finalize is the single failure exit for every error after the task is
// created: it records an escalate event with reason, ends every open run with
// the status stopped and the exit reason runReason, marks the task stopped,
// closes a launched pane, removes the task's scratch folder and keeps any
// worktree in place for inspection. It always returns a non-nil error: the
// original cause joined with a summary and any finalization failures, so a
// cancelled parent still surfaces context.Canceled to the caller.
func (d Deps) finalize(ctx context.Context, repo, id string, runs *runBook, dir, pane, reason, runReason string, cause error) error {
	if cause == nil {
		cause = errors.New(reason)
	}
	errs := []error{cause, fmt.Errorf("task %s stopped: %s", id, reason)}
	ctx = context.WithoutCancel(ctx) // finalization must run even if the parent is done
	line := reason
	if dir != "" {
		line = fmt.Sprintf("%s; worktree kept at %s", reason, dir)
	}
	// The cause is recorded before the escalate: a stop always says whether it
	// came from outside, even when the escalate row cannot be written.
	if err := d.Ledger.AddEvent(id, "cause", stopCause(cause)); err != nil {
		errs = append(errs, outside(fmt.Errorf("record cause event: %w", err)))
	}
	// The scratch folder goes only once the escalate row is written: a stop
	// without its escalate keeps the folder for inspection.
	escalated := true
	if err := d.Ledger.AddEvent(id, "escalate", line); err != nil {
		escalated = false
		errs = append(errs, outside(fmt.Errorf("record escalate event: %w", err)))
	}
	if runs != nil {
		if err := runs.endAll("stopped", runReason); err != nil {
			errs = append(errs, outside(fmt.Errorf("end run: %w", err)))
		}
	}
	if err := d.Ledger.SetStatus(id, "stopped"); err != nil {
		errs = append(errs, outside(fmt.Errorf("set status stopped: %w", err)))
	}
	if pane != "" && !d.KeepPanes { // KeepPanes leaves the pane for anjir2 clean
		if err := d.Herdr.ClosePane(ctx, pane); err != nil {
			errs = append(errs, outside(fmt.Errorf("close pane: %w", err)))
		}
	}
	if escalated {
		d.removeScratch(repo, id)
	}
	return errors.Join(errs...)
}

// reportFailure names why a report wait failed, for the escalate line and
// the returned error: a cancelled parent, a worker timeout, or a report
// storage problem.
func reportFailure(ctx context.Context, timeout time.Duration, err error) string {
	var se stallError
	switch {
	case ctx.Err() != nil:
		return "cancelled while waiting for the worker report"
	case errors.As(err, &se):
		return se.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("worker timeout after %s", timeout)
	default:
		return fmt.Sprintf("waiting for the worker report failed: %v", err)
	}
}
