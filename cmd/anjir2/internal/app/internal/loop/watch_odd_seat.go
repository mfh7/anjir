package loop

// The odd check of the seat panes (D-563, D-565, DEGEN1c1) and its action
// (DEGEN1c2). The observer runs the same detector on the manager and the
// architect pane that it runs on every run pane (package odd), with the same reads:
// the pane state every tick, and its tail only while the pane works. What it
// finds is reported in TickResult.SeatOdd, and each sighting is handed to the
// seat observer, which notices it and, for O1 and O2, may send an Escape
// (odd_act.go).

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/odd"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// SeatOddSighting is one odd behaviour that counted on one seat pane on this
// tick: the seat, its pane and the kind (odd.Degenerate, odd.Cycling or
// odd.Frozen). actSeatOdd turns each sighting into one seat.OddNotice.
type SeatOddSighting struct {
	Seat string
	Pane string
	Kind string
}

// seatOddMemory is the detector's memory of one seat pane, held per seat name.
// A seat whose setting names another pane starts a fresh memory, since a new
// pane is a new screen. It lives in memory only, like the run memory.
type seatOddMemory struct {
	pane string
	odd  odd.State
}

// observeSeatOdd runs the odd detector on every seat pane whose setting is set
// and returns the seat panes whose odd behaviour counted on this tick. A zero
// now, a nil seat observer or a nil PaneSource returns nil and reads nothing. A
// State or Tail error is one warning per tick.
func (o *Observer) observeSeatOdd(ctx context.Context, now time.Time, warnings *[]string) []SeatOddSighting {
	if now.IsZero() || o.seats == nil || o.panes == nil {
		return nil
	}
	panes := o.seats.SeatPanes(warnings)
	if len(panes) == 0 {
		o.seatOdd = nil
		return nil
	}
	if o.seatOdd == nil {
		o.seatOdd = map[string]*seatOddMemory{}
	}
	live := make(map[string]bool, len(panes))
	var out []SeatOddSighting
	for _, sp := range panes {
		live[sp.Seat] = true
		// The status rules are the run pane's: a failed read, an absent pane or
		// an empty status is unknown, and only a working pane is asked for a tail.
		status := "unknown"
		ps, err := o.panes.State(ctx, sp.Pane)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("seat %s pane %s: %v", sp.Seat, sp.Pane, err))
		} else if ps.Exists && ps.Status != "" {
			status = ps.Status
		}
		var tail string
		var tailErr error
		if status == "working" {
			tail, tailErr = o.panes.Tail(ctx, sp.Pane, tailLines)
			if tailErr != nil {
				*warnings = append(*warnings, fmt.Sprintf("seat %s pane %s: %v", sp.Seat, sp.Pane, tailErr))
			}
		}
		mem := o.seatOdd[sp.Seat]
		if mem == nil || mem.pane != sp.Pane {
			mem = &seatOddMemory{pane: sp.Pane}
			o.seatOdd[sp.Seat] = mem
		}
		if kind := mem.odd.Observe(now, status, tail, tailErr == nil); kind != "" {
			out = append(out, SeatOddSighting{Seat: sp.Seat, Pane: sp.Pane, Kind: kind})
		}
	}
	// A seat whose pane setting was cleared keeps no memory.
	for name := range o.seatOdd {
		if !live[name] {
			delete(o.seatOdd, name)
		}
	}
	return out
}

// actSeatOdd hands each odd sighting of this tick to the seat observer, which
// runs the notify command, writes the odd row and may send an Escape
// (DEGEN1c2). The loop builds the row's mark, since the seat package may not
// import the watchdog package that names it. A sighting with an unknown kind is
// skipped, so no row exists that a reader could not match, and O3 is marked as
// the notice-only kind (D-623).
func (o *Observer) actSeatOdd(ctx context.Context, now time.Time, sightings []SeatOddSighting, warnings *[]string) {
	if len(sightings) == 0 {
		return
	}
	notices := make([]seat.OddNotice, 0, len(sightings))
	for _, s := range sightings {
		what, known := oddWhat(s.Kind)
		if !known {
			continue
		}
		notices = append(notices, seat.OddNotice{
			Seat:         s.Seat,
			Pane:         s.Pane,
			Kind:         s.Kind,
			What:         what,
			Mark:         watchdog.EventOdd + " " + s.Pane + " " + s.Kind + ": " + what,
			MayInterrupt: s.Kind != odd.Frozen,
		})
	}
	o.seats.ActOdd(ctx, now, notices, warnings)
}
