package flow

import (
	"context"
	"errors"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// causeBrief is a stop at the brief review: the brief has gaps.
	causeBrief = "brief"
	// causeScope is a stop where only the scope failed after the fix.
	causeScope = "scope"
	// causeOutside is a stop the flow is certain came from outside: a quota or
	// usage limit, a harness or herdr failure, a disk error, a run timeout, or
	// a land failure from git that is not a merge conflict.
	causeOutside = "outside"
	// causeUnset is every other stop: the flow's own verdict, or a cause it
	// cannot name.
	causeUnset = "unset"
)

// StopOutsidePrefix is the prefix of the stop event the app writes for
// `anjir2 stop --outside` (cmd/anjir2/internal/app/stop_task.go). The flow
// reads only this fixed prefix, never the user's reason.
const StopOutsidePrefix = "stop (outside): "

// pendingOutsideStop reports whether the newest stop request of a task is an
// outside one. It walks the events newest first: the first cause event met
// ends the walk, because that stop request was already finalized; the first
// stop event met decides.
func pendingOutsideStop(events []ledger.Event) bool {
	for i := len(events) - 1; i >= 0; i-- {
		switch events[i].Kind {
		case "cause":
			return false
		case "stop":
			return strings.HasPrefix(events[i].Line, StopOutsidePrefix)
		}
	}
	return false
}

// causedError marks a stop the flow can name at the failure site.
type causedError struct {
	cause string
	err   error
}

func (e causedError) Error() string { return e.err.Error() }
func (e causedError) Unwrap() error { return e.err }

// withCause marks err with a cause. A nil error stays nil.
func withCause(c string, err error) error {
	if err == nil {
		return nil
	}
	return causedError{cause: c, err: err}
}

// outsideError marks a stop the flow is certain came from outside. The flow
// wraps the error at the failure site it knows, so a verdict or a test output
// that happens to mention a word like "quota" is never read as a cause.
type outsideError struct{ err error }

func (e outsideError) Error() string { return e.err.Error() }
func (e outsideError) Unwrap() error { return e.err }

// outside marks err as an outside cause. A nil error stays nil.
func outside(err error) error {
	if err == nil {
		return nil
	}
	return outsideError{err}
}

// isOutside reports whether err was marked outside.
func isOutside(err error) bool {
	var oe outsideError
	return errors.As(err, &oe)
}

// reportCause classifies a failed report wait: a timeout or a report storage
// failure is outside, a stall is the flow's own verdict unless the wait's
// first action answered a provider error, and a cancelled parent is neither.
func reportCause(err error) error {
	var se stallError
	if errors.As(err, &se) || errors.Is(err, context.Canceled) {
		return err
	}
	return outside(err)
}

// landCause classifies a failed land: a real merge conflict is the flow's own
// verdict, every other git failure is outside.
func landCause(err error) error {
	if errors.Is(err, gitx.ErrMergeConflict) {
		return err
	}
	return outside(err)
}

// stopCause classifies a stop: outside when the flow marked the cause at the
// failure site, or when the cause is a known outside type, unset otherwise.
func stopCause(cause error) string {
	if cause == nil {
		return causeUnset
	}
	var ce causedError
	if errors.As(cause, &ce) {
		return ce.cause
	}
	if errors.Is(cause, context.DeadlineExceeded) || isOutside(cause) {
		return causeOutside
	}
	var moved checkoutMoved
	if errors.As(cause, &moved) {
		return causeOutside
	}
	return causeUnset
}
