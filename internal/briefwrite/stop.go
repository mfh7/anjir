package briefwrite

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/check"
)

// closeBound is the deadline of one pane close. It is the value of
// flow.CloseBound (internal/flow/reap.go:19-21), held here because this package
// does not import flow (deps.go:20-22).
const closeBound = 10 * time.Second

// closePane closes pane on a context that ignores the caller's cancel and has
// a deadline closeBound away. The bound holds only for a ClosePane that honours
// its context, as herdr's CLI runner does: herdr gets a context with a 10 s
// deadline, the call in flight at that deadline is killed and its pipes wait at
// most 2 s more, and a later call fails at once. A ClosePane that ignores its
// context is not bounded, and no goroutine forces a return.
func closePane(ctx context.Context, d Deps, pane string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeBound)
	defer cancel()
	return d.Herdr.ClosePane(ctx, pane)
}

// timeoutError is the worker timeout that ended the report wait. Unwrap keeps
// context.DeadlineExceeded reachable.
type timeoutError struct {
	after time.Duration
	err   error
}

func (e timeoutError) Error() string {
	return fmt.Sprintf("worker timeout after %s (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)", e.after)
}

func (e timeoutError) Unwrap() error { return e.err }

// outsideError marks a failure the call is certain came from outside, as the
// flow's outside mark does: an unreadable inbox, and a git, scratch-folder or
// herdr failure in dispatch. Outside means certain, never guessed from the
// text.
type outsideError struct{ err error }

func (e outsideError) Error() string { return e.err.Error() }
func (e outsideError) Unwrap() error { return e.err }

// errWorkerTimeout is the cause of the wait context when the worker timeout
// ends it. Its text is never printed; it is only matched.
var errWorkerTimeout = errors.New("brief write: worker timeout")

// waitFailure classifies a failed report wait by the error first and by the
// first cancellation cause of waitCtx second: an error that is not a context
// error (an inbox that cannot be read) is outside whatever the caller's ctx is;
// a context error goes by the first cause of waitCtx, which context.Cause keeps
// once set.
func waitFailure(waitCtx context.Context, timeout time.Duration, err error) error {
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
		return outsideError{err}
	}
	if errors.Is(context.Cause(waitCtx), errWorkerTimeout) {
		return timeoutError{after: timeout, err: err}
	}
	return err
}

// stopError is the returned stop: one line naming the task and the reason,
// wrapping the failure so its text is not printed twice.
type stopError struct {
	id     string
	reason string
	err    error
}

func (e stopError) Error() string {
	return fmt.Sprintf("task %s stopped: %s", e.id, e.reason)
}

func (e stopError) Unwrap() error { return e.err }

// stopReason names the reason and the cause word of a failed call. A cancel is
// neither outside nor the seat's. The worker timeout, an over-cap draft (spec
// R2.5, D11) and a failure marked outside are outside. A missing, empty or
// unchanged draft is the seat's own failure and, like every other failure (a
// ledger error, a prompt or harness refusal, a failed Move), unset.
func stopReason(err error) (reason, cause string) {
	var te timeoutError
	var oe outsideError
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled", "unset"
	case errors.As(err, &te), errors.As(err, &oe), errors.Is(err, check.ErrDraftOverCap):
		return err.Error(), "outside"
	default:
		return err.Error(), "unset"
	}
}

// stop ends a call that failed after its task row, as the flow stops a task: it
// records the cause and an escalate line, which names the worktree once it
// exists, ends the open run stopped unless it already ended or never started,
// sets the task stopped and closes the pane, once one started, unless
// KeepPanes. The worktree, branch and scratch folder stay for a human to read.
// A failed step is joined and never skips the next one.
func stop(ctx context.Context, d Deps, id string, sr seatRun, failure error) error {
	reason, cause := stopReason(failure)
	errs := []error{stopError{id: id, reason: reason, err: failure}}
	line := reason
	if sr.wtDir != "" {
		line = fmt.Sprintf("%s; worktree kept at %s", reason, sr.wtDir)
	}
	if err := d.Ledger.AddEvent(id, "cause", cause); err != nil {
		errs = append(errs, fmt.Errorf("record cause event: %w", err))
	}
	if err := d.Ledger.AddEvent(id, "escalate", line); err != nil {
		errs = append(errs, fmt.Errorf("record escalate event: %w", err))
	}
	if sr.run != 0 {
		if err := d.Ledger.EndRun(sr.run, "stopped", reason); err != nil {
			errs = append(errs, fmt.Errorf("end run: %w", err))
		}
	}
	if err := d.Ledger.SetStatus(id, "stopped"); err != nil {
		errs = append(errs, fmt.Errorf("set status stopped: %w", err))
	}
	if sr.pane != "" && !d.KeepPanes {
		if err := closePane(ctx, d, sr.pane); err != nil {
			errs = append(errs, fmt.Errorf("close pane: %w", err))
		}
	}
	return errors.Join(errs...)
}
