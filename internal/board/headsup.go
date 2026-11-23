package board

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// SeatOdd is the odd behaviour the loop watchdog last saw in a seat's pane: a
// row about a seat, not about a run, so it names no task. The watchdog notices
// the seat, may send one Escape, and writes what it did. No event ends a row,
// so the board shows it for seatOddShowFor after it was written.
type SeatOdd struct {
	// Seat is the seat the row names, e.g. "manager".
	Seat string
	// Pane is the seat's pane, e.g. "w8:p1".
	Pane string
	// Kind is the mark's kind: O1 degenerate output, O2 cycling screen or O3
	// frozen behind a timer.
	Kind string
	// What is the text the mark carries for its kind.
	What string
	// Outcome is what the watchdog did about it, in the row's own words:
	// "interrupted", "frozen screen: notice only", "interrupt failed: <err>" and
	// the refusals between them.
	Outcome string
}

// Line forms the seat odd row reads. The board imports none of the writer's
// packages, so the text is copied here; each constant names its writer.
const (
	// seatOddIn and seatOddPaneSeparator split the row seat/odd_act.go:75 writes
	// after the mark of loop/watch_odd_seat.go:113:
	// "odd-output <pane> <kind>: <what> in the <seat> pane; <outcome>".
	seatOddIn            = " in the "
	seatOddPaneSeparator = " pane; "
)

// applyLockKey is the repo-wide apply lock internal/flow/apply.go:17 claims. The
// key is per repo, because the ledger is the repo's own.
const applyLockKey = "apply"

// seatOddShowFor is how long a seat odd row shows. No event ends a row, and
// the loop writes a fresh one every few minutes while the seat stays frozen, so
// the window is longer than one sighting's hold.
const seatOddShowFor = 10 * time.Minute

// seatOddOf reads a taskless seat odd row with its markers still on:
// "odd-output <pane> <kind>: <what> in the <seat> pane; <outcome>". ok is false
// for every other line: a run's mark (it carries " [run:<id>]"), a dry run
// (its row ends with the dry-run marker), a row without a seat, and a kind the
// loop does not write.
//
// The outcome is everything after the first " pane; " that follows
// " in the <seat>", so an "interrupt failed: <err>" outcome stays whole even
// when the error holds a "; ".
func seatOddOf(line string) (SeatOdd, bool) {
	if strings.Contains(line, runMarkerOpen) || strings.HasSuffix(line, dryRunMarker) {
		return SeatOdd{}, false
	}
	m, ok := oddMarkLine(line)
	if !ok {
		return SeatOdd{}, false
	}
	head, outcome, ok := strings.Cut(m.What, seatOddPaneSeparator)
	if !ok {
		return SeatOdd{}, false
	}
	i := strings.LastIndex(head, seatOddIn)
	if i < 0 {
		return SeatOdd{}, false
	}
	seat, what := head[i+len(seatOddIn):], head[:i]
	if seat == "" || what == "" {
		return SeatOdd{}, false
	}
	return SeatOdd{Seat: seat, Pane: m.Pane, Kind: m.Kind, What: what, Outcome: outcome}, true
}

// loadSeatOdd reads the newest real seat odd row of each seat within
// seatOddShowFor. A read error shows no row. Rows come back oldest first, so
// the last row of a seat wins; the seats come out manager first, then
// architect, then any other by name.
func loadSeatOdd(l *ledger.Ledger, roles Roles, now time.Time) []SeatOdd {
	lines, err := l.EventLinesSince("watchdog", oddOutputPrefix, now.Add(-seatOddShowFor))
	if err != nil {
		return nil
	}
	newest := make(map[string]SeatOdd, len(lines))
	for _, line := range lines {
		o, ok := seatOddOf(line)
		if !ok {
			continue
		}
		newest[o.Seat] = o
	}
	out := make([]SeatOdd, 0, len(newest))
	for _, o := range newest {
		out = append(out, o)
	}
	slices.SortStableFunc(out, func(a, b SeatOdd) int {
		if c := cmp.Compare(seatRank(roles, a.Seat), seatRank(roles, b.Seat)); c != 0 {
			return c
		}
		return strings.Compare(a.Seat, b.Seat)
	})
	return out
}

// seatRank orders the seats of SeatOdd: the manager first, the architect
// second, every other seat last.
func seatRank(roles Roles, seat string) int {
	switch seat {
	case roles.Manager:
		return 0
	case roles.Architect:
		return 1
	}
	return 2
}

// loadApplyLock is the owner of the repo's apply lock while its claim holds;
// "" when the lock is free or the read fails.
func loadApplyLock(l *ledger.Ledger, now time.Time) string {
	value, ok, err := l.Setting(applyLockKey)
	if err != nil || !ok {
		return ""
	}
	return applyLockOwner(value, now)
}

// applyLockOwner is the owner in a claim value "<unix expiry>:<owner>" while
// the expiry is in the future; "" for a lapsed claim and for a value that does
// not parse, as Claim's own statement treats it (loop/watch_apply.go:240-250).
func applyLockOwner(value string, now time.Time) string {
	head, owner, ok := strings.Cut(value, ":")
	if !ok {
		return ""
	}
	expiry, err := strconv.ParseInt(head, 10, 64)
	if err != nil || expiry <= now.Unix() {
		return ""
	}
	return owner
}
