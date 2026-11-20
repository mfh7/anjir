package loop

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The staleness rule lives in internal/watchdogstate, with the status line it
// serves, so the watchdog loop, the start decision of anjir2 run and the board
// cannot disagree about what a stale heartbeat is. These are the app's names
// for it.

// HeartbeatStore remembers when the watchdog last completed a tick. The real
// store keeps the ledger setting "watchdog.heartbeat" as an RFC3339 UTC stamp;
// tests use a fake.
type HeartbeatStore interface {
	Set(t time.Time) error
	Get() (time.Time, bool, error)
}

// HeartbeatStale reports whether a watchdog that last completed a tick at last
// has been silent for longer than stallAfter. A zero last is unknown, not
// stale: a watchdog that never ran has no gap to report. A zero or negative
// stallAfter means the default 10 minutes. Exactly stallAfter is not stale.
func HeartbeatStale(now, last time.Time, stallAfter time.Duration) bool {
	return watchdogstate.HeartbeatStale(now, last, stallAfter)
}

// stallAfterOr returns d, or 10 minutes when d is zero or negative.
func stallAfterOr(d time.Duration) time.Duration { return watchdogstate.StallAfterOr(d) }

// formatDuration renders a duration for a ledger row or a manager line,
// rounded to the second and never negative.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Second).String()
}
