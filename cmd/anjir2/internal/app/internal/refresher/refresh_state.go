package refresher

import (
	"fmt"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// Ledger settings the refresher reads and writes. The refresh.<seat>.* keys
// are per seat (manager, architect). refresh.window is the window of both
// seats; refresh.<seat>.window (windowKey) replaces it for one seat.
// refresh.<seat>.claude-home (homeKey) is the Claude home one seat is measured
// under; unset, empty or not absolute falls back to claude.home.
const (
	refreshSwitchKey    = "refresh"
	refreshGateKey      = "refresh.gate"
	refreshWindowKey    = "refresh.window"
	claudeHomeKey       = "claude.home"
	refreshStateNormal  = "normal"
	refreshStateWrap    = seathold.StateWrapRequested
	refreshStateCleared = seathold.StateCleared
	refreshStateStuck   = "stuck"
)

// refreshConfig is the refresher's settings as read at one tick.
type refreshConfig struct {
	on       bool
	gate     int               // percent, 5 to 90
	window   int               // tokens from refresh.window; 0 means the ctxmeter table
	seat     map[string]int    // tokens from refresh.<seat>.window, by seat; only valid values are kept
	seatHome map[string]string // the resolved Claude home of each seat, from seathold.ClaudeHome; readConfig sets every windowSeats entry
	home     string            // the shared Claude home: one sample of claude.home, or the default home
	// badSwitch is the warning text when refresh is neither on nor off.
	badSwitch string
}

// defaultSeatWindow is the context window the manager and architect seats are
// measured with when no window setting, no project entry and no models table
// row give one (D-2279).
const defaultSeatWindow = 1000000

// windowFor is the context window, in tokens, to measure a seat with: the
// seat's own window when it is set and valid, else refresh.window when valid,
// else 0 (the ctxmeter table). A 0 here is not the 1M default: measureSeat
// applies defaultSeatWindow only when the measurer answers ErrUnknownWindow,
// so a table row or a project window still wins.
func (c refreshConfig) windowFor(seat string) int {
	if w, ok := c.seat[seat]; ok {
		return w
	}
	return c.window
}

// homeFor is the Claude home to measure a seat's transcript under and check its
// SessionStart hook in: the seat's home as readConfig resolved it with the
// shared resolver seathold.ClaudeHome — the seat's own refresh.<seat>.claude-home
// when it is set to an absolute path, else the repository's claude.home, else
// the default home. A seat missing from the snapshot keeps c.home.
func (c refreshConfig) homeFor(seat string) string {
	if h, ok := c.seatHome[seat]; ok {
		return h
	}
	return c.home
}

// seatState is one seat's refresh state: its name and the time it was set.
type seatState struct {
	state string
	since time.Time
}

// blockedKey is the ledger setting that holds the time a seat's refresh first
// found its input line busy; empty when it is not blocked.
func blockedKey(seat string) string { return "refresh." + seat + ".blocked-since" }

// wrapTypedKey is the ledger setting that holds the since of the wrap request
// whose text was typed; empty when it was not typed yet.
func wrapTypedKey(seat string) string { return "refresh." + seat + ".wrap-typed" }

// clearHandoffKey is the ledger setting that holds the handoff time a fresh
// hold from stuck accepted, so its /clear needs no new handoff.
func clearHandoffKey(seat string) string { return "refresh." + seat + ".clear-handoff" }

// ConfirmedKey is the ledger setting that holds the time the SessionStart hook
// confirmed a /clear of the seat, UTC, RFC3339Nano. The hook writes it; the
// refresher reads it.
func ConfirmedKey(seat string) string { return "refresh." + seat + ".confirmed" }

// HandoffKey is the ledger setting that holds the handoff text of a seat.
func HandoffKey(seat string) string { return "handoff." + seat }

// HandoffAtKey is the ledger setting that holds the time the handoff was
// written, UTC, RFC3339Nano.
func HandoffAtKey(seat string) string { return "handoff." + seat + ".at" }

// windowKey is the ledger setting that holds a seat's context window in tokens.
func windowKey(seat string) string { return "refresh." + seat + ".window" }

// homeKey is the ledger setting that holds a seat's own Claude home, the folder
// its transcripts live in. Unset, empty or not absolute: claude.home. It is the
// shared key of seathold.ClaudeHome, the resolver both home readers use.
func homeKey(seat string) string { return seathold.ClaudeHomeKey(seat) }

// windowSeats are the seats that have their own refresh.<seat>.window.
var windowSeats = []string{"manager", "architect"}

// SettingKeys are the refresher's keys that a user sets with anjir2 set: the
// switch, the gate, the window and each seat's window and Claude home.
func SettingKeys() []string {
	keys := []string{refreshSwitchKey, refreshGateKey, refreshWindowKey}
	for _, seat := range windowSeats {
		keys = append(keys, windowKey(seat), homeKey(seat))
	}
	return keys
}

// readConfig reads the refresher's settings from the ledger. An unset or
// invalid value takes its default; only a ledger error is returned.
//
// refresh is on when unset or "on", off for "off", and off with a warning for
// any other value. refresh.gate outside 5 to 90, or not a number, is 20.
// refresh.window is a positive integer, or 0 (the ctxmeter table).
// refresh.manager.window and refresh.architect.window are positive integers
// that replace refresh.window for their seat; a value that is not a positive
// integer is ignored, so the global window applies to that seat.
// refresh.<seat>.claude-home gives one seat its own Claude home when it is
// non-empty and absolute. claude.home is the shared fallback when it is
// non-empty and absolute; else the default home. An empty or relative value of
// either key is ignored. claude.home is read once per tick and the same sample
// is the fallback of every seat. Both keys are resolved with seathold, the
// resolver the seat observer uses too, so the two readers find the same
// transcript.
func (r *Refresher) readConfig() (refreshConfig, error) {
	cfg := refreshConfig{on: true, gate: defaultGatePct, home: r.defaultHome, seat: map[string]int{}, seatHome: map[string]string{}}
	sw, ok, err := r.ledger.Setting(refreshSwitchKey)
	if err != nil {
		return cfg, err
	}
	if ok {
		switch sw {
		case "on":
		case "off":
			cfg.on = false
		default:
			cfg.on = false
			cfg.badSwitch = fmt.Sprintf("refresh: the refresh setting must be on or off, got %q; refresh is off", sw)
		}
	}
	gate, ok, err := r.ledger.Setting(refreshGateKey)
	if err != nil {
		return cfg, err
	}
	if ok {
		if g, err := strconv.Atoi(gate); err == nil && g >= minGatePct && g <= maxGatePct {
			cfg.gate = g
		}
	}
	win, ok, err := r.ledger.Setting(refreshWindowKey)
	if err != nil {
		return cfg, err
	}
	if ok {
		if w, valid := validWindow(win); valid {
			cfg.window = w
		}
	}
	home, err := seathold.ClaudeHomeFallback(r.ledger, r.defaultHome)
	if err != nil {
		return cfg, err
	}
	cfg.home = home
	for _, seat := range windowSeats {
		raw, ok, err := r.ledger.Setting(windowKey(seat))
		if err != nil {
			return cfg, err
		}
		if ok {
			if w, valid := validWindow(raw); valid {
				cfg.seat[seat] = w
			}
		}
		h, err := seathold.ClaudeHome(r.ledger, seat, home)
		if err != nil {
			return cfg, err
		}
		cfg.seatHome[seat] = h
	}
	return cfg, nil
}

// validWindow parses a context window setting: a positive integer in tokens.
func validWindow(raw string) (int, bool) {
	w, err := strconv.Atoi(raw)
	return w, err == nil && w > 0
}

// loadState reads a seat's refresh state. A missing state is normal; a missing
// or unparsable time is the zero time.
func (r *Refresher) loadState(seat string) (seatState, error) {
	st := seatState{state: refreshStateNormal}
	v, ok, err := r.ledger.Setting(seathold.StateKey(seat))
	if err != nil {
		return st, err
	}
	if ok {
		switch v {
		case refreshStateWrap, refreshStateCleared, refreshStateStuck:
			st.state = v
		}
	}
	raw, ok, err := r.ledger.Setting(seathold.SinceKey(seat))
	if err != nil {
		return st, err
	}
	if ok {
		if t, perr := time.Parse(time.RFC3339Nano, raw); perr == nil {
			st.since = t
		}
	}
	return st, nil
}

// setState stores a seat's state, its time and the cleared blocked time in one
// write; a failed write changes nothing, so the old state keeps its own since.
func (r *Refresher) setState(seat, state string, now time.Time) error {
	delete(r.blockedNotified, seat)
	set := map[string]string{
		seathold.StateKey(seat): state,
		seathold.SinceKey(seat): now.UTC().Format(time.RFC3339Nano),
		blockedKey(seat):        "",
	}
	if err := r.ledger.ReplaceSettings(set, []string{clearHandoffKey(seat)}); err != nil {
		return fmt.Errorf("refresh %s seat: store state: %w", seat, err)
	}
	return nil
}

// handoffAccepted reports whether the stored handoff is the one a fresh hold
// from stuck accepted, so the /clear may use it.
func (r *Refresher) handoffAccepted(seat string) (bool, error) {
	raw, ok, err := r.ledger.Setting(clearHandoffKey(seat))
	if err != nil || !ok {
		return false, err
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if perr != nil {
		return false, nil
	}
	handoff, ok, err := r.handoffTime(seat)
	if err != nil || !ok {
		return false, err
	}
	return at.Equal(handoff), nil
}

// handoffNewer reports whether the seat's handoff time is after t. A missing
// or unparsable time is not newer.
func (r *Refresher) handoffNewer(seat string, t time.Time) (bool, error) {
	at, ok, err := r.handoffTime(seat)
	if err != nil || !ok {
		return false, err
	}
	return at.After(t), nil
}

// handoffTime returns the seat's handoff time, and whether a valid one is
// stored. A missing or unparsable time is not ok.
func (r *Refresher) handoffTime(seat string) (time.Time, bool, error) {
	raw, ok, err := r.ledger.Setting(HandoffAtKey(seat))
	if err != nil || !ok {
		return time.Time{}, false, err
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if perr != nil {
		return time.Time{}, false, nil
	}
	return at, true, nil
}

// confirmedAfter reports whether the SessionStart hook confirmed a /clear of
// the seat after t.
func (r *Refresher) confirmedAfter(seat string, t time.Time) (bool, error) {
	at, ok, err := r.confirmedTime(seat)
	if err != nil || !ok {
		return false, err
	}
	return at.After(t), nil
}

// confirmedAtOrAfter reports whether the SessionStart hook confirmed a /clear of
// the seat at t or after it.
func (r *Refresher) confirmedAtOrAfter(seat string, t time.Time) (bool, error) {
	at, ok, err := r.confirmedTime(seat)
	if err != nil || !ok {
		return false, err
	}
	return !at.Before(t), nil
}

// confirmedTime returns the time the SessionStart hook confirmed the seat's
// /clear, and whether a valid one is stored. A missing or unparsable time is not ok.
func (r *Refresher) confirmedTime(seat string) (time.Time, bool, error) {
	raw, ok, err := r.ledger.Setting(ConfirmedKey(seat))
	if err != nil || !ok {
		return time.Time{}, false, err
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if perr != nil {
		return time.Time{}, false, nil
	}
	return at, true, nil
}

// resumedFor reports whether the continue prompt was already sent for the /clear
// at t: the stored resumed time equals t.
func (r *Refresher) resumedFor(seat string, t time.Time) (bool, error) {
	raw, ok, err := r.ledger.Setting(seathold.ResumedKey(seat))
	if err != nil || !ok {
		return false, err
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if perr != nil {
		return false, nil
	}
	return at.Equal(t), nil
}

// blockedSince returns when the seat's input line was first found busy, and
// whether it is recorded.
func (r *Refresher) blockedSince(seat string) (time.Time, bool, error) {
	raw, ok, err := r.ledger.Setting(blockedKey(seat))
	if err != nil || !ok || raw == "" {
		return time.Time{}, false, err
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if perr != nil {
		return time.Time{}, false, nil
	}
	return at, true, nil
}

// clearBlocked ends a seat's wait for a free input line: it clears the
// recorded time and forgets that the blocked notice was sent.
func (r *Refresher) clearBlocked(seat string) error {
	delete(r.blockedNotified, seat)
	_, ok, err := r.blockedSince(seat)
	if err != nil || !ok {
		return err
	}
	if err := r.ledger.SetSetting(blockedKey(seat), ""); err != nil {
		return fmt.Errorf("refresh %s seat: clear blocked time: %w", seat, err)
	}
	return nil
}
