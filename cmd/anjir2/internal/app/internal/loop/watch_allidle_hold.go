package loop

import (
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// focusHoldLimit is how long a focused manager pane holds the all-idle nudge,
// counted from the start of the all-idle period (D-190, D-192).
const focusHoldLimit = 30 * time.Minute

// openDecisionSource is the ledger read the open-decision hold needs. The
// ledger satisfies it; a settings store without it never holds on a decision.
type openDecisionSource interface {
	OpenDecisionIDs() ([]int64, error)
}

// holdReason says why a tick that is otherwise all idle is held. It is empty
// when nothing holds it. An open decision holds with no time limit and wins; a
// manager wait-until mark holds until its time; a focused manager pane holds
// until focusHoldLimit after the period start. ok is false when the open
// decisions or the mark could not be read.
func (o *Observer) holdReason(now, start time.Time, warnings *[]string) (reason string, ok bool) {
	a := o.idle
	if src, has := a.settings.(openDecisionSource); has {
		ids, err := src.OpenDecisionIDs()
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("open decisions: %v", err))
			return "", false
		}
		if len(ids) > 0 {
			return fmt.Sprintf("D-%d open (waiting for the user)", ids[0]), true
		}
	}
	if seat := a.managerSeat; seat != "" {
		value, _, err := a.settings.Setting(board.WaitUntilKey(seat))
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("manager wait-until: %v", err))
			return "", false
		}
		if until, text, ok := board.ParseWaitUntil(value); ok && now.Before(until) {
			return board.WaitUntilLine(until, text), true
		}
	}
	if o.managerRead.focused {
		if until := start.Add(focusHoldLimit); now.Before(until) {
			return fmt.Sprintf("manager pane focused (until %s)", until.Format("15:04")), true
		}
	}
	return "", true
}

// observeDecisionOpen reports whether a decision waits for the user. A read
// error is a warning and no hold; a store without the read never holds.
func (o *Observer) observeDecisionOpen(warnings *[]string) bool {
	if o.idle == nil || o.idle.settings == nil {
		return false
	}
	src, has := o.idle.settings.(openDecisionSource)
	if !has {
		return false
	}
	ids, err := src.OpenDecisionIDs()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("open decisions: %v", err))
		return false
	}
	return len(ids) > 0
}

// observeWaitUntil reports whether the manager recorded a wait-until mark that
// is still in the future. A read error is a warning and no hold.
func (o *Observer) observeWaitUntil(now time.Time, warnings *[]string) bool {
	if o.idle == nil || o.idle.settings == nil || o.idle.managerSeat == "" {
		return false
	}
	value, _, err := o.idle.settings.Setting(board.WaitUntilKey(o.idle.managerSeat))
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("manager wait-until: %v", err))
		return false
	}
	until, _, ok := board.ParseWaitUntil(value)
	return ok && now.Before(until)
}

// recordHold stores the reason in watchdogstate.IdleHeldKey, empty when nothing is
// held, and writes only when the value changes. A failure is a warning.
func (a *allIdle) recordHold(reason string, warnings *[]string) {
	cur, _, err := a.settings.Setting(watchdogstate.IdleHeldKey)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("idle-held: %v", err))
		return
	}
	if cur == reason {
		return
	}
	if err := a.settings.SetSetting(watchdogstate.IdleHeldKey, reason); err != nil {
		*warnings = append(*warnings, fmt.Sprintf("idle-held: %v", err))
	}
}
