package app

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// watchdogSection is the board's watchdog line with its newline; it carries
// the heartbeat age the board header no longer shows.
func (a *App) watchdogSection(l *ledger.Ledger, p config.Project, now time.Time) string {
	var st watchdogstate.WatchdogState
	if l != nil {
		stall := time.Duration(p.StallAfterMinutes) * time.Minute
		if a.opts.StallAfter > 0 {
			stall = a.opts.StallAfter
		}
		st = watchdogstate.ReadWatchdog(l, now, stall)
	}
	return st.Status(now).Line + "\n"
}
