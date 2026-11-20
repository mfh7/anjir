package app

import (
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// idleHeldSection is the one line `anjir2 status` shows while the watchdog
// holds the all-idle nudge, with its newline, or "" when it holds nothing or
// the setting cannot be read.
func idleHeldSection(l *ledger.Ledger) string {
	if l == nil {
		return ""
	}
	value, ok, err := l.Setting(watchdogstate.IdleHeldKey)
	if err != nil || !ok {
		return ""
	}
	if line := board.IdleHeldLine(value); line != "" {
		return line + "\n"
	}
	return ""
}
