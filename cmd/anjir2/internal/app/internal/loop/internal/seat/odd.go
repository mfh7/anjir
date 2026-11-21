package seat

// The seat panes of the odd check (D-563, DEGEN1c1). The loop watchdog runs one
// odd detector on the run panes, and from DEGEN1c1 the same detector runs on the
// manager and the architect pane too. This file names the seat panes to read and
// nothing else: the detector and the reads live in package loop, which may
// import this package. The action on a sighting is DEGEN1c2; this part has no
// effect of its own.

import "fmt"

// SeatPane is one seat pane the odd check reads: the seat's name and the pane
// its setting names.
type SeatPane struct {
	Seat string
	Pane string
}

// SeatPanes returns the seats whose pane setting is set and not empty, in the
// order of the seats, the manager first. A failed setting read is one warning
// and leaves that seat out. A nil Seats, or one without settings, returns nil.
// It reads settings only, never the pane itself.
func (o *Seats) SeatPanes(warnings *[]string) []SeatPane {
	if o == nil || o.settings == nil {
		return nil
	}
	var out []SeatPane
	for _, s := range o.seats {
		pane, ok, err := o.settings.Setting(s.PaneKey)
		if err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s odd check: %v", s.Name, err))
			continue
		}
		if !ok || pane == "" {
			continue
		}
		out = append(out, SeatPane{Seat: s.Name, Pane: pane})
	}
	return out
}
