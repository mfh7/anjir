package view

import "github.com/mfh7/anjir/v2/internal/board"

// idleHeldRows is the single line that says the all-idle nudge is held and why.
// It is empty when the watchdog holds nothing.
func idleHeldRows(s board.Snapshot) []row {
	line := board.IdleHeldLine(s.WatchdogState.IdleHeld)
	if line == "" {
		return nil
	}
	return []row{{parts: []part{{line, ""}}}}
}
