// Package seathold is the one rule for a seat that is being refreshed: from
// the wrap request until its continue line, a line to that seat waits.
package seathold

import "time"

// The bounds of a hold and of a send to a seat.
const (
	// HoldMax bounds a hold after the state's since, so a crashed refresher
	// cannot hold a seat for longer.
	HoldMax = 15 * time.Minute
	// MaxSend bounds every send to a seat, from its hold read to its last byte.
	MaxSend = 15 * time.Second
	// WrapGrace delays the wrap text after the state write, past MaxSend.
	WrapGrace = 20 * time.Second
	// HoldRenew is how far the refresher moves HoldUntilKey each time it finds
	// a postponed /clear; the hold lapses this long after the refresher stops.
	HoldRenew = 5 * time.Minute
)

// The refresh state values that hold a seat.
const (
	StateWrapRequested = "wrap-requested"
	StateCleared       = "cleared"
)

// Settings reads one ledger setting. *ledger.Ledger satisfies it.
type Settings interface {
	Setting(key string) (string, bool, error)
}

// StateKey is the ledger setting that holds a seat's refresh state.
func StateKey(seat string) string { return "refresh." + seat + ".state" }

// SinceKey is the ledger setting that holds the time of a seat's last state change.
func SinceKey(seat string) string { return "refresh." + seat + ".since" }

// ResumedKey is the ledger setting that holds the /clear time the continue
// line was sent for.
func ResumedKey(seat string) string { return "refresh." + seat + ".resumed" }

// HoldUntilKey is the ledger setting that keeps a wrap-requested seat held
// past HoldMax while the user postpones its /clear by leaving text unsent in
// its input line (D-1477); the refresher renews it, by HoldRenew.
func HoldUntilKey(seat string) string { return "refresh." + seat + ".hold-until" }

// Keys returns the ledger settings of a seat's refresh state: the state, its
// time, the /clear time the continue line was sent for and the postponed hold.
func Keys(seat string) []string {
	return []string{StateKey(seat), SinceKey(seat), ResumedKey(seat), HoldUntilKey(seat)}
}

// Held reports whether messages to seat wait: from the wrap request until the
// continue line, bounded by HoldMax after the state's since; a wrap-requested
// seat whose /clear the user postpones stays held until HoldUntilKey.
func Held(s Settings, seat string, now time.Time) (bool, error) {
	values := map[string]string{}
	for _, k := range Keys(seat) {
		v, ok, err := s.Setting(k)
		if err != nil {
			return false, err
		}
		if ok {
			values[k] = v
		}
	}
	return HeldFrom(values, seat, now), nil
}

// HeldFrom is Held over the refresh values of one settings snapshot. An unset
// or unknown state, and a missing or unparsable since, are not held.
func HeldFrom(values map[string]string, seat string, now time.Time) bool {
	sinceRaw := values[SinceKey(seat)]
	since, err := time.Parse(time.RFC3339Nano, sinceRaw)
	if err != nil {
		return false
	}
	if now.Sub(since) >= HoldMax {
		until, err := time.Parse(time.RFC3339Nano, values[HoldUntilKey(seat)])
		return err == nil && now.Before(until) && values[StateKey(seat)] == StateWrapRequested
	}
	switch values[StateKey(seat)] {
	case StateWrapRequested:
		return true
	case StateCleared:
		resumed, err := time.Parse(time.RFC3339Nano, values[ResumedKey(seat)])
		return err != nil || !resumed.Equal(since)
	}
	return false
}
