package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// errApplyCrash stops a task whose client died in the middle of an apply: the
// continue cannot tell how far that apply got, so the stop is outside.
var errApplyCrash = errors.New("the client crashed during an apply")

// applyEventState reads a task's events newest first and reports whether an
// apply is open (its writing line has nothing after it) and whether the newest
// apply event says it is applied. The first merge event decides applied: its
// line is "applied <id> onto " for this task, any other merge line leaves
// neither. The first dispatch holding applyWritingPrefix decides open, unless a
// newer "continue:" dispatch follows it. A "continue:" dispatch never hides an
// applied line, and applied wins over open, so an applied task reads no main
// checkout.
func applyEventState(events []ledger.Event, id string) (open, applied bool) {
	appliedPrefix := "applied " + id + " onto "
	decided := false
	continued := false
	writing := false
	for i := len(events) - 1; i >= 0; i-- {
		event := events[i]
		switch event.Kind {
		case "merge":
			if !decided {
				decided = true
				applied = strings.HasPrefix(event.Line, appliedPrefix)
			}
		case "dispatch":
			if strings.HasPrefix(event.Line, "continue:") {
				continued = true
				continue
			}
			if !writing && strings.HasPrefix(event.Line, applyWritingPrefix) {
				writing = true
				open = !continued
			}
		}
	}
	if applied {
		return false, true
	}
	return open, false
}

// applyWriteRefusal names an apply that may have written into a main checkout
// that is not clean, and the two ways out of it.
func applyWriteRefusal(id string) string {
	return fmt.Sprintf("an apply of %s may have written into the main checkout, which is not clean; check git status there, then discard those files and continue %s, or keep them and close %s", id, id, id)
}

// planApplyContinue decides a continue of a task that carries an apply mark. It
// answers false when today's plan stands: no apply mark, or an open write into
// a clean main checkout, where none of this apply is in the main checkout. A
// stopped task is read only when its newest cause is an outside one, so every
// other stop keeps its own refusal.
func planApplyContinue(in ContinueInput, crash bool) (ContinuePlan, bool) {
	open, applied := applyEventState(in.Events, in.Task.ID)
	if !open && !applied {
		return ContinuePlan{}, false
	}
	if !crash {
		if cause, ok := lastCause(in.Events); !ok || cause != causeOutside {
			return ContinuePlan{}, false
		}
	}
	if applied {
		// The work is already in the main checkout: only the cleanup is left,
		// so the worktree, clean, run and checkpoint checks do not apply.
		if in.Continues >= continueLimit {
			return ContinuePlan{Reason: fmt.Sprintf("continue is limited to %d; this task already used %d", continueLimit, in.Continues)}, true
		}
		return ContinuePlan{Next: NextApplyCleanup, AfterCrash: crash}, true
	}
	if in.MainDirty {
		return ContinuePlan{Reason: applyWriteRefusal(in.Task.ID), ApplyCrash: crash}, true
	}
	return ContinuePlan{}, false
}

// stopApplyCrash stops a task whose client died during an apply: it claims the
// task, releases the apply lock that client left held for it, and fails with the
// refusal text and an outside cause. The user then discards the files the apply
// may have written or closes the task.
func (d Deps) stopApplyCrash(ctx context.Context, t *taskState, clientPID int) error {
	claimed, err := d.Ledger.ClaimClientPID(t.id, clientPID, d.pid())
	if err != nil {
		return fmt.Errorf("%sclaim the task: %w", continueRefused, err)
	}
	if !claimed {
		return errors.New(continueRefused + "another client took the task")
	}
	_, _ = d.Ledger.ReleaseClaim(applyLockKey, t.id)
	return t.fail(ctx, d, applyWriteRefusal(t.id), outside(errApplyCrash))
}
