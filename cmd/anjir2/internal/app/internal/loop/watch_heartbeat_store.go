package loop

import (
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// HeartbeatKey is the ledger setting the watchdog's heartbeat lives in.
const HeartbeatKey = "watchdog.heartbeat"

// HeartbeatSetting is the real HeartbeatStore: it keeps the time of the last
// completed tick in the ledger setting "watchdog.heartbeat" as an RFC3339 UTC
// stamp, so a restarted watchdog can see how long it was gone.
type HeartbeatSetting struct{ l *ledger.Ledger }

// NewHeartbeatSetting returns the heartbeat store over the ledger l.
func NewHeartbeatSetting(l *ledger.Ledger) HeartbeatSetting {
	return HeartbeatSetting{l: l}
}

// Set stores the tick time.
func (h HeartbeatSetting) Set(t time.Time) error {
	if err := h.l.SetSetting(HeartbeatKey, t.UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("heartbeat: %w", err)
	}
	return nil
}

// Get reads the last tick time. The bool is false when there is none.
func (h HeartbeatSetting) Get() (time.Time, bool, error) {
	value, ok, err := h.l.Setting(HeartbeatKey)
	if err != nil || !ok {
		return time.Time{}, false, err
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("heartbeat %q: %w", value, err)
	}
	return t, true, nil
}
