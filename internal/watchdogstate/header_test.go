package watchdogstate

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)

// TestHeartbeatAge: the age text and the level by the state's own interval.
func TestHeartbeatAge(t *testing.T) {
	now := t0
	w := WatchdogState{LockHeld: true, HasHeartbeat: true, Last: now.Add(-45 * time.Second)}
	if text, lv := w.HeartbeatAge(now); text != "45s" || lv != HeartGreen {
		t.Errorf("45s: %q %v", text, lv)
	}
	w.Last = now.Add(-90 * time.Second)
	if text, lv := w.HeartbeatAge(now); text != "1m" || lv != HeartYellow {
		t.Errorf("90s: %q %v", text, lv)
	}
	w.Stale = true
	if _, lv := w.HeartbeatAge(now); lv != HeartRed {
		t.Errorf("stale: %v", lv)
	}
	if text, lv := (WatchdogState{}).HeartbeatAge(now); text != "off" || lv != HeartRed {
		t.Errorf("off: %q %v", text, lv)
	}
}

type settingMap map[string]string

func (m settingMap) Setting(k string) (string, bool, error) { v, ok := m[k]; return v, ok, nil }

// TestReadWatchdogTakesTheStoredInterval: the interval the watchdog stored is
// the snapshot's; a missing, empty or bad value leaves the default.
func TestReadWatchdogTakesTheStoredInterval(t *testing.T) {
	now := t0
	hb := now.Add(-25 * time.Second).Format(time.RFC3339)
	lock := "9999999999:1:tok"
	alive := func(int) bool { return true }
	st := ReadWatchdogAlive(settingMap{WatchdogIntervalKey: "10s", watchdogHeartbeatKey: hb, watchdogLockKey: lock}, now, 0, alive)
	if st.Interval != 10*time.Second {
		t.Fatalf("Interval = %v, want 10s", st.Interval)
	}
	if text, lv := st.HeartbeatAge(now); text != "25s" || lv != HeartYellow {
		t.Errorf("25s heartbeat with 10s ticks: %q %v, want yellow", text, lv)
	}
	for _, v := range []string{"", "soon", "-5s"} {
		st = ReadWatchdogAlive(settingMap{WatchdogIntervalKey: v, watchdogHeartbeatKey: hb, watchdogLockKey: lock}, now, 0, alive)
		if st.Interval != 0 || st.HeartbeatInterval() != 30*time.Second {
			t.Errorf("value %q: Interval %v", v, st.Interval)
		}
		if _, lv := st.HeartbeatAge(now); lv != HeartGreen {
			t.Errorf("value %q: 25s with default ticks should be green", v)
		}
	}
}
