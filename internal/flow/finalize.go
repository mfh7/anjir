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
// closes a launched pane, stops the task's leftover processes, looks again and
// records what the second look found as a watchdog event, and keeps any
// worktree in place for inspection. It always returns a non-nil error: the
// original cause joined with a summary and any finalization failures, so a
// cancelled parent still surfaces context.Canceled to the caller.
func (d Deps) finalize(ctx context.Context, repo, id string, runs *runBook, dir, pane, reason, runReason string, cause error) error {
	if cause == nil {
		cause = errors.New(reason)
	}
	errs := []error{cause, fmt.Errorf("task %s stopped: %s", id, reason)}
	// A cancelled run may be an `anjir2 stop --outside`: the client cancels the
	// command context and the app marks its stop event, so the flow reads that
	// mark before it detaches ctx.
	cancelled := errors.Is(ctx.Err(), context.Canceled) || errors.Is(cause, context.Canceled)
	ctx = context.WithoutCancel(ctx) // finalization must run even if the parent is done
	line := reason
	if dir != "" {
		line = fmt.Sprintf("%s; worktree kept at %s", reason, dir)
	}
	// The cause is recorded before the escalate: a stop always says whether it
	// came from outside, even when the escalate row cannot be written. A cause
	// the flow set wins over a pending outside stop; a failed event read keeps
	// the flow's cause.
	word := stopCause(cause)
	if word == causeUnset && cancelled {
		if events, err := d.Ledger.Events(id); err == nil && pendingOutsideStop(events) {
			word = causeOutside
		}
	}
	if err := d.Ledger.AddEvent(id, "cause", word); err != nil {
		errs = append(errs, outside(fmt.Errorf("record cause event: %w", err)))
	}
	if err := d.Ledger.AddEvent(id, "escalate", line); err != nil {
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
	if !d.KeepPanes { // KeepPanes leaves the pane for anjir2 clean
		// The targets are read before the close and signalled after it, so the
		// agent's own exit runs first; the reap is an outside warning.
		p := d.planEnd(ctx, repo, id, dir, pane)
		errs = append(errs, outside(p.warn), outside(p.planErr))
		if pane != "" {
			// The close runs on its own short bound: a hung herdr close must not
			// starve the stop; its timeout is one warning and the stop still runs.
			closeBound, _ := closeReapBound()
			closeCtx, cancel := context.WithTimeout(ctx, closeBound)
			defer cancel()
			if err := d.Herdr.ClosePane(closeCtx, pane); err != nil {
				errs = append(errs, outside(fmt.Errorf("close pane: %w", err)))
			}
		}
		errs = append(errs, outside(d.reapEnd(ctx, id, p)))
	}
	// The scratch folder stays: it is the agents' TMPDIR and holds what a
	// continue needs. Done and close remove it; the watchdog removes a stopped
	// task's folder after stopped_scratch_days days (default 7).
	return errors.Join(errs...)
}

// reportFailure names why a report wait failed, for the escalate line and
// the returned error: a cancelled parent, a worker timeout, or a report
// storage problem. The timeout line names the project key that sets it.
func reportFailure(ctx context.Context, timeout time.Duration, err error) string {
	var se stallError
	switch {
	case ctx.Err() != nil:
		return "cancelled while waiting for the worker report"
	case errors.As(err, &se):
		return se.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Sprintf("worker timeout after %s (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)", timeout)
	default:
		return fmt.Sprintf("waiting for the worker report failed: %v", err)
	}
}
