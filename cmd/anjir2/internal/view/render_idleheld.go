package view

import "github.com/mfh7/anjir/v2/internal/board"

// idleHeldRows is the single line that says the all-idle nudge is held and why.
// A second line gives the manager's wait or missing reason while a task is
// open. It is empty when the watchdog holds nothing and says nothing.
func idleHeldRows(s board.Snapshot) []row {
	var rows []row
	if line := board.IdleHeldLine(s.WatchdogState.IdleHeld); line != "" {
		rows = append(rows, row{parts: []part{{line, ""}}})
	}
	if line := s.WatchdogState.ManagerWait; line != "" {
		rows = append(rows, row{parts: []part{{line, ""}}})
	}
	return rows
}
