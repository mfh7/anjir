package seat

// The odd-output notice and the guarded Escape of a seat pane (DEGEN1c2: D-565
// option (c), D-610, D-622, D-623, D-629). For each odd sighting the loop
// reports on a seat pane, the observer runs the project's notify_cmd once and
// writes one taskless watchdog row that names the seat, the kind and the
// outcome. Then, for O1 and O2 only, it sends an Escape, and only when the
// watchdog is not in dry-run mode, the seat is not held for a refresh, and the
// pane's input line, read right before the key, is empty or holds only dim text
// (U-3). A read that fails is not empty, so it gets no key. O3 on a seat is a
// notice only (D-623). No continue prompt is typed (D-622), a seat is never
// stopped, and the board does not change (D-626).

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// OddPanes is what the odd action reads and sends: the screen of the input-line
// guard and the Escape. *herdr.Owned satisfies it: its Interrupt passes the
// owner check of D-11, and ReadANSI comes from the embedded *Client.
type OddPanes interface {
	ReadANSI(ctx context.Context, pane string, lines int) (string, error)
	Interrupt(ctx context.Context, pane string) error
}

// OddNotice is one odd sighting the loop hands to ActOdd: the seat and the pane
// it was seen in, the kind (O1, O2 or O3), the text of the kind, the mark the
// row carries, and whether the kind may be interrupted at all. The loop builds
// the mark, since this package may not import the watchdog package that names
// the row.
type OddNotice struct {
	Seat, Pane, Kind, What, Mark string
	MayInterrupt                 bool
}

// WithOdd turns on the odd action. panes reads the input line and sends the
// Escape, guard decides whether the input line is clear, and dryRunMarker is the
// watchdog's dry-run marker in dry-run mode and "" live: the marker ends every
// odd row. A nil guard is InputClear, the real rule.
func (o *Seats) WithOdd(panes OddPanes, guard InputGuard, dryRunMarker string) {
	if guard == nil {
		guard = InputClear
	}
	o.oddPanes = panes
	o.oddGuard = guard
	o.oddDryMarker = dryRunMarker
}

// ActOdd notices each odd sighting of a seat pane and, for O1 and O2, sends the
// Escape when the decision allows one. It never fails the tick: a failed notify
// run, row write or key is a row or a warning, and the later notices still run.
// A notice without a seat or a pane does nothing.
func (o *Seats) ActOdd(ctx context.Context, now time.Time, notices []OddNotice, warnings *[]string) {
	if o == nil {
		return
	}
	for _, n := range notices {
		if n.Seat == "" || n.Pane == "" {
			continue
		}
		o.actOneOdd(ctx, now, n, warnings)
	}
}

// actOneOdd runs the notice of one sighting, then its key decision, then its
// row. The notice runs first, so the screen is read after it (G3, G5).
func (o *Seats) actOneOdd(ctx context.Context, now time.Time, n OddNotice, warnings *[]string) {
	o.notifyOdd(ctx, n, warnings)
	outcome := o.oddOutcome(ctx, now, n)
	line := n.Mark + " in the " + n.Seat + " pane; " + outcome + o.oddDryMarker
	if err := o.writeTasklessRow("watchdog", line); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s odd row: %v", n.Seat, err))
	}
}

// notifyOdd runs the notify command once for one sighting, with the seat and the
// message in its environment. The message names the seat, the kind and the text
// of the kind, never the screen. A failed run writes one taskless row, the same
// text the blocked notice writes. An empty command or a nil runner runs nothing.
func (o *Seats) notifyOdd(ctx context.Context, n OddNotice, warnings *[]string) {
	if strings.TrimSpace(o.notifyCmd) == "" || o.notifyRun == nil {
		return
	}
	msg := fmt.Sprintf("anjir2: odd output in the %s pane (%s: %s)", n.Seat, n.Kind, n.What)
	env := []string{"ANJIR2_NOTIFY_SEAT=" + n.Seat, "ANJIR2_NOTIFY_MESSAGE=" + msg}
	if err := o.runNotify(ctx, msg, env); err != nil {
		line := fmt.Sprintf("notify: %s command failed: %s", n.Seat, truncateRunes(err.Error(), notifyErrRunes))
		if err := o.writeTasklessRow("watchdog", line); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s notify row: %v", n.Seat, err))
		}
	}
}

// oddOutcome decides what the odd action does about one sighting and returns the
// outcome text of its row. The rules are checked in order and the first that
// applies wins, so a dry-run watchdog reads no screen and sends no key.
func (o *Seats) oddOutcome(ctx context.Context, now time.Time, n OddNotice) string {
	if !n.MayInterrupt {
		return "frozen screen: notice only"
	}
	if o.oddDryMarker != "" {
		return "dry-run: not interrupted"
	}
	if o.oddPanes == nil {
		return "no pane client: not interrupted"
	}
	if o.settings == nil {
		return "refresh state unreadable: not interrupted"
	}
	held, err := seathold.Held(o.settings, n.Seat, now)
	if err != nil {
		return "refresh state unreadable: not interrupted"
	}
	if held {
		return "seat held for a refresh: not interrupted"
	}
	screen, err := o.oddPanes.ReadANSI(ctx, n.Pane, guardLines)
	if err != nil {
		return "input line unreadable: not interrupted"
	}
	guard := o.oddGuard
	if guard == nil {
		guard = InputClear
	}
	if !guard(screen) {
		return "input line not empty: not interrupted"
	}
	if err := o.oddPanes.Interrupt(ctx, n.Pane); err != nil {
		return "interrupt failed: " + truncateRunes(err.Error(), notifyErrRunes)
	}
	return "interrupted"
}
