package watchdogstate

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

type heldSettings map[string]string

func (h heldSettings) Setting(k string) (string, bool, error) { v, ok := h[k]; return v, ok, nil }

// TestReadWatchdogReadsIdleHeld: the watchdog state carries the idle-held value.
func TestReadWatchdogReadsIdleHeld(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	s := heldSettings{IdleHeldKey: "manager pane focused (until 15:04)"}
	st := ReadWatchdogAlive(s, timeNowForTest(), 0, func(int) bool { return false })
	if st.IdleHeld != s[IdleHeldKey] {
		t.Errorf("IdleHeld = %q", st.IdleHeld)
	}
	if st = ReadWatchdogAlive(heldSettings{}, timeNowForTest(), 0, func(int) bool { return false }); st.IdleHeld != "" {
		t.Errorf("IdleHeld = %q with no setting", st.IdleHeld)
	}
}

func timeNowForTest() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) }
