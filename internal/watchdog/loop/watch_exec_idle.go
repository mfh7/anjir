package loop

import (
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/watchdog"
)

// managerNudgedIdleKey is the ledger setting that remembers the all-idle period
// the manager was nudged in: the period start, RFC3339 UTC. The executor stores
// it when that nudge is carried out. The observer reads it, so a watchdog
// restart does not nudge the same period again, and empties it as soon as
// somebody works.
const managerNudgedIdleKey = "manager.nudged-idle"

// markNudged stores what a manager nudge was for, so the observer does not
// nudge for it again: manager.nudged-after for a finished task and
// manager.nudged-idle for an all-idle period. An action with neither stores
// nothing.
func (e *Executor) markNudged(action watchdog.Action) error {
	if action.FinishedID != "" {
		if err := e.Settings.SetSetting(managerNudgedAfterKey, action.FinishedID); err != nil {
			return fmt.Errorf("store %s: %w", managerNudgedAfterKey, err)
		}
	}
	if !action.IdlePeriod.IsZero() {
		value := action.IdlePeriod.UTC().Format(time.RFC3339)
		if err := e.Settings.SetSetting(managerNudgedIdleKey, value); err != nil {
			return fmt.Errorf("store %s: %w", managerNudgedIdleKey, err)
		}
	}
	return nil
}
