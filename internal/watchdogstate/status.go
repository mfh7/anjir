package watchdogstate

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// The ledger settings the watchdog writes about itself. The board only reads
// them; it never starts, stops or changes a watchdog.
const (
	watchdogHeartbeatKey = "watchdog.heartbeat"
	watchdogLockKey      = "watchdog.lock"
	watchdogModeKey      = "watchdog.mode"
	// WatchdogIntervalKey holds the tick interval of the running watchdog as a
	// Go duration ("10s"); the watchdog process writes it at start, empty for
	// its default.
	WatchdogIntervalKey = "watchdog.interval"
	// watchdogModeDryRun marks a watchdog that writes its rows without
	// touching a pane.
	watchdogModeDryRun = "dry-run"
)

// IdleHeldKey is the ledger setting in which the watchdog records why it holds
// the all-idle nudge: the reason and, for a focused manager pane, the time the
// hold ends. It is empty when nothing is held.
const IdleHeldKey = "watchdog.idle-held"

// ManagerWaitKey is the ledger setting in which the watchdog stores the one
// line that says why the manager is idle while a task is open: a recorded wait,
// a background job, or no reason at all. It is empty when the manager is not
// idle or the idle manager is held (IdleHeldKey). The board and anjir2 status
// only read it.
const ManagerWaitKey = "watchdog.manager-wait"

// SettingReader reads one ledger setting; *ledger.Ledger satisfies it.
type SettingReader interface {
	Setting(key string) (string, bool, error)
}

// WatchdogState is the watchdog as its ledger settings describe it at one
// read. It is the one place the staleness rule lives, so the board and the
// start decision of anjir2 run cannot disagree.
type WatchdogState struct {
	// Last is the heartbeat, zero when the watchdog never recorded one.
	Last time.Time
	// HasHeartbeat is true when the ledger holds a readable heartbeat.
	HasHeartbeat bool
	// Stale is true when the heartbeat is older than the stall threshold: a
	// watchdog that stopped ticking.
	Stale bool
	// DryRun is true when the running watchdog is a dry-run one.
	DryRun bool
	// LockPID is the pid in the lock claim, 0 when there is none.
	LockPID int
	// LockHeld is true when the claim belongs to a live process and has not
	// lapsed.
	LockHeld bool
	// Interval is the watchdog's tick interval as the running watchdog stored it
	// (WatchdogIntervalKey); zero means defaultWatchdogInterval.
	Interval time.Duration
	// IdleHeld is why the watchdog holds the all-idle nudge, empty when it does
	// not (IdleHeldKey).
	IdleHeld string
	// ManagerWait is the manager line while a task is open and the manager is
	// idle (ManagerWaitKey); empty when there is none.
	ManagerWait string
}

// defaultWatchdogInterval is the tick interval of a watchdog started without
// --interval (watchdog/loop defaultInterval); the board cannot import that
// package. A watchdog with its own interval stores it, so this is only the
// default's mirror.
const defaultWatchdogInterval = 30 * time.Second

// HeartbeatInterval is the watchdog's tick interval: the header calls a
// heartbeat fresh below two of these.
func (s WatchdogState) HeartbeatInterval() time.Duration {
	if s.Interval > 0 {
		return s.Interval
	}
	return defaultWatchdogInterval
}

// HeartbeatAge is the heartbeat's age at now and its colour level: "off" (red)
// when no watchdog is running, "--" (yellow) when it has not ticked yet, red
// when the heartbeat is stale, yellow above two intervals, else green.
func (s WatchdogState) HeartbeatAge(now time.Time) (text string, level HeartLevel) {
	switch {
	case !s.LockHeld:
		return "off", HeartRed
	case !s.HasHeartbeat:
		return "--", HeartYellow
	}
	age := max(now.Sub(s.Last), 0)
	switch {
	case s.Stale:
		level = HeartRed
	case age > 2*s.HeartbeatInterval():
		level = HeartYellow
	}
	return ago(age), level
}

// HeartLevel is the colour class of the heartbeat in the header.
type HeartLevel int

// The heartbeat levels: green when fresh.
const (
	HeartGreen HeartLevel = iota
	HeartYellow
	HeartRed
)

// Running reports whether a watchdog watches this repository now: the claim
// watchdog.lock is held by a live process and has not lapsed. A heartbeat alone
// is NOT a running watchdog: a stopped or killed process leaves its last stamp
// behind, and a clean stop now clears it. The heartbeat stays for the status
// line and for the gap notice.
func (s WatchdogState) Running() bool {
	return s.LockHeld
}

// AliveFunc reports whether pid names a live process. The real one asks whether
// the process exists through proc.Alive; tests inject a fake so a dead pid is
// deterministic.
type AliveFunc func(pid int) bool

// ReadWatchdog reads the heartbeat, the mode and the lock from a settings
// store. now and stall decide staleness; a zero or negative stall means the
// default ten minutes. A store error leaves that part of the state empty: the
// board then says "not running" instead of guessing, and a start decision
// fails closed to starting one.
func ReadWatchdog(s SettingReader, now time.Time, stall time.Duration) WatchdogState {
	return ReadWatchdogAlive(s, now, stall, proc.Alive)
}

// ReadWatchdogAlive is ReadWatchdog with the liveness check injected. A nil
// alive means the real process check.
func ReadWatchdogAlive(s SettingReader, now time.Time, stall time.Duration, alive AliveFunc) WatchdogState {
	if alive == nil {
		alive = proc.Alive
	}
	var st WatchdogState
	if value, ok, err := s.Setting(watchdogHeartbeatKey); err == nil && ok {
		if last, perr := time.Parse(time.RFC3339, value); perr == nil && !last.IsZero() {
			st.Last = last
			st.HasHeartbeat = true
			st.Stale = HeartbeatStale(now, last, stall)
		}
	}
	if value, ok, err := s.Setting(WatchdogIntervalKey); err == nil && ok {
		if d, perr := time.ParseDuration(value); perr == nil && d > 0 {
			st.Interval = d
		}
	}
	if value, ok, err := s.Setting(IdleHeldKey); err == nil && ok {
		st.IdleHeld = value
	}
	if value, ok, err := s.Setting(ManagerWaitKey); err == nil && ok {
		st.ManagerWait = value
	}
	if value, ok, err := s.Setting(watchdogModeKey); err == nil && ok && value == watchdogModeDryRun {
		st.DryRun = true
	}
	if value, ok, err := s.Setting(watchdogLockKey); err == nil && ok {
		st.LockPID, st.LockHeld = lockOwner(value, now, alive)
	}
	return st
}

// lockOwner reads the pid and the liveness of a lock claim. The stored value
// is "<unix expiry>:<pid>:<token>"; a claim that has lapsed, whose process is
// gone, or whose owner cannot be parsed is not held, so the start decision
// starts a watchdog (fail toward watching: the lock makes a second one exit
// harmlessly if it is wrong).
func lockOwner(value string, now time.Time, alive AliveFunc) (int, bool) {
	expiryText, owner, ok := strings.Cut(value, ":")
	if !ok {
		return 0, false
	}
	expiry, err := strconv.ParseInt(expiryText, 10, 64)
	if err != nil {
		return 0, false
	}
	pidText, _, _ := strings.Cut(owner, ":")
	pid, err := strconv.Atoi(pidText)
	if err != nil {
		return 0, false
	}
	if now.Unix() > expiry {
		return pid, false
	}
	return pid, alive(pid)
}

// Watchdog is the board's status line about the watchdog.
type Watchdog struct {
	// Line is the rendered line, e.g. "watchdog: running (heartbeat 12s ago)".
	Line string
	// Stale marks a watchdog that died while tasks may exist: when a task
	// waits for the user, the line is also drawn in red right above the first
	// task row, where a dead watchdog is visible.
	Stale bool
}

// Status renders the status line of the state at now. It claims "running" only
// when the lock is held, the same evidence the start decision uses, so the
// board and the starter cannot disagree. A heartbeat without a lock is a
// watchdog that stopped or crashed: the line says "not running" (a stale one
// still says so loudly, because runs were not watched for a while).
func (s WatchdogState) Status(now time.Time) Watchdog {
	switch {
	case s.HasHeartbeat && s.Stale:
		return Watchdog{
			Stale: true,
			Line:  fmt.Sprintf("watchdog: stale (heartbeat %s ago) - runs are not watched", ago(now.Sub(s.Last))),
		}
	case s.LockHeld && s.HasHeartbeat:
		line := fmt.Sprintf("watchdog: running (heartbeat %s ago)", ago(now.Sub(s.Last)))
		if s.DryRun {
			line += " (dry-run)"
		}
		return Watchdog{Line: line}
	case s.LockHeld:
		// A watchdog that has claimed the lock but not ticked yet.
		return Watchdog{Line: "watchdog: running (no heartbeat yet)"}
	}
	return Watchdog{Line: "watchdog: not running"}
}

// HeartbeatStale reports whether a watchdog that last completed a tick at last
// has been silent for longer than stallAfter. A zero last is unknown, not
// stale: a watchdog that never ran has no gap to report. A zero or negative
// stallAfter means the default ten minutes. Exactly stallAfter is not stale.
func HeartbeatStale(now, last time.Time, stallAfter time.Duration) bool {
	if last.IsZero() {
		return false
	}
	return now.Sub(last) > StallAfterOr(stallAfter)
}

// StallAfterOr returns d, or ten minutes when d is zero or negative.
func StallAfterOr(d time.Duration) time.Duration {
	if d > 0 {
		return d
	}
	return 10 * time.Minute
}

// ago renders how long ago a heartbeat was: seconds under a minute, whole
// minutes under an hour, hours above.
func ago(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d/time.Second))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	default:
		return fmt.Sprintf("%dh%02dm", int(d/time.Hour), int(d/time.Minute)%60)
	}
}
