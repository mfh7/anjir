package watchdogstate

import (
	"os"
	"strconv"
	"testing"
	"time"
)

// settings is a map-backed SettingReader.
type settings map[string]string

func (s settings) Setting(key string) (string, bool, error) {
	v, ok := s[key]
	return v, ok, nil
}

// lockValue is a lock claim the way the lock stores it.
func lockValue(expiry time.Time, pid int) string {
	return strconv.FormatInt(expiry.Unix(), 10) + ":" + strconv.Itoa(pid) + ":token"
}

// livePID is the one pid the status-line tests treat as alive, so a dead pid
// and a live one are deterministic without depending on a real process id.
const livePID = 4242

// aliveInTest answers alive only for livePID.
func aliveInTest(pid int) bool { return pid == livePID }

// TestWatchdogStatusLine is the states of the status line. A fresh heartbeat
// alone no longer makes a watchdog running (a clean stop clears it; a crash
// leaves it), so only a held lock does: the same evidence the start decision
// of anjir2 run uses.
func TestWatchdogStatusLine(t *testing.T) {
	now := at(14, 5, 9)
	fresh := now.Add(-12 * time.Second).Format(time.RFC3339)
	live := lockValue(now.Add(time.Hour), livePID)
	tests := []struct {
		name    string
		values  settings
		running bool
		stale   bool
		line    string
	}{
		{
			name:    "running",
			values:  settings{watchdogHeartbeatKey: fresh, watchdogLockKey: live},
			running: true,
			line:    "watchdog: running (heartbeat 12s ago)",
		},
		{
			name: "running dry-run",
			values: settings{
				watchdogHeartbeatKey: fresh,
				watchdogModeKey:      "dry-run",
				watchdogLockKey:      live,
			},
			running: true,
			line:    "watchdog: running (heartbeat 12s ago) (dry-run)",
		},
		{
			name:   "stale heartbeat",
			values: settings{watchdogHeartbeatKey: now.Add(-14 * time.Minute).Format(time.RFC3339)},
			stale:  true,
			line:   "watchdog: stale (heartbeat 14m ago) - runs are not watched",
		},
		{
			name:   "not running",
			values: settings{},
			line:   "watchdog: not running",
		},
		{
			name:    "lock held, no heartbeat yet",
			values:  settings{watchdogLockKey: live},
			running: true,
			line:    "watchdog: running (no heartbeat yet)",
		},
		{
			// The live bug of 2026-11-11: a clean stop released the lock but the
			// heartbeat made the run believe a watchdog was still there. A fresh
			// heartbeat without the lock is not running.
			name:   "fresh heartbeat without a lock",
			values: settings{watchdogHeartbeatKey: fresh},
			line:   "watchdog: not running",
		},
		{
			name:   "lock of a dead pid",
			values: settings{watchdogLockKey: lockValue(now.Add(time.Hour), 4194304)},
			line:   "watchdog: not running",
		},
		{
			name:   "lapsed lock",
			values: settings{watchdogLockKey: lockValue(now.Add(-time.Hour), livePID)},
			line:   "watchdog: not running",
		},
		{
			name:   "unparsable owner",
			values: settings{watchdogLockKey: strconv.FormatInt(now.Add(time.Hour).Unix(), 10) + ":not-a-pid:token"},
			line:   "watchdog: not running",
		},
		{
			name:   "unreadable heartbeat",
			values: settings{watchdogHeartbeatKey: "yesterday"},
			line:   "watchdog: not running",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := ReadWatchdogAlive(tt.values, now, 10*time.Minute, aliveInTest)
			if got := st.Running(); got != tt.running {
				t.Errorf("Running() = %v, want %v", got, tt.running)
			}
			status := st.Status(now)
			if status.Line != tt.line {
				t.Errorf("line = %q, want %q", status.Line, tt.line)
			}
			if status.Stale != tt.stale {
				t.Errorf("Stale = %v, want %v", status.Stale, tt.stale)
			}
		})
	}
}

// TestReadWatchdogDefaultProbe checks the default liveness probe behind
// ReadWatchdog: an unexpired lock of this process is held and one of a pid no
// process has is not.
func TestReadWatchdogDefaultProbe(t *testing.T) {
	now := at(12, 0, 0)
	stall := 10 * time.Minute
	live := ReadWatchdog(settings{watchdogLockKey: lockValue(now.Add(time.Hour), os.Getpid())}, now, stall)
	if !live.LockHeld || !live.Running() {
		t.Fatalf("ReadWatchdog(lock of this process) = %+v, want held", live)
	}
	dead := ReadWatchdog(settings{watchdogLockKey: lockValue(now.Add(time.Hour), 1<<30)}, now, stall)
	if dead.LockHeld || dead.Running() {
		t.Fatalf("ReadWatchdog(lock of pid 1<<30) = %+v, want not held", dead)
	}
}

// TestHeartbeatStale pins the staleness rule the board and the start decision
// share: fresh is not stale, an old stamp is, unknown is not, exactly the bound
// is not, and a zero or negative bound means ten minutes.
func TestHeartbeatStale(t *testing.T) {
	now := at(12, 0, 0)
	tests := []struct {
		name  string
		last  time.Time
		stall time.Duration
		want  bool
	}{
		{"fresh", now.Add(-time.Minute), 10 * time.Minute, false},
		{"stale", now.Add(-11 * time.Minute), 10 * time.Minute, true},
		{"zero is unknown", time.Time{}, 10 * time.Minute, false},
		{"exactly equal is not stale", now.Add(-10 * time.Minute), 10 * time.Minute, false},
		{"one nanosecond over is stale", now.Add(-10*time.Minute - time.Nanosecond), 10 * time.Minute, true},
		{"zero bound means ten minutes", now.Add(-9 * time.Minute), 0, false},
		{"negative bound stale", now.Add(-11 * time.Minute), -time.Minute, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HeartbeatStale(now, tt.last, tt.stall); got != tt.want {
				t.Errorf("HeartbeatStale(%v, %v, %v) = %v, want %v", now, tt.last, tt.stall, got, tt.want)
			}
		})
	}
}

// TestAgo: the status line's age is seconds under a minute, minutes under an
// hour, and hours above.
func TestAgo(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{12 * time.Second, "12s"},
		{14 * time.Minute, "14m"},
		{2*time.Hour + 3*time.Minute, "2h03m"},
		{-time.Minute, "0s"},
	}
	for _, tt := range tests {
		if got := ago(tt.d); got != tt.want {
			t.Errorf("ago(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

// at builds a clock time on the test day, UTC.
func at(h, m, s int) time.Time {
	return time.Date(2026, 11, 10, h, m, s, 0, time.UTC)
}
