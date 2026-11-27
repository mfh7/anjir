package draw

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// providersMinWidth is the narrowest right half a wide frame gives the
// providers box. A narrower half stacks the two boxes instead, because the
// model rows would lose the room their state column needs.
const providersMinWidth = 30

// sideSections is the seats box and the providers box of a frame, as the fit
// order's sections. A wide frame draws them as one pair section when its right
// half keeps providersMinWidth cells, the seats box taking its natural width or
// half of the frame, and the two titles appearing only on an exact split.
// When the providers half would wrap an account row, it takes what its account
// rows need (accountsNeed, at most the other half) from the seats box's model
// column (seatsBoxGiving, down to seatsFloor); otherwise the split is as before.
// A narrower half, and every narrow frame, stacks the boxes at the frame's width,
// seats first, with the gap on the first section alone. The pair is one section
// because dropProvidersHalf turns it into the seats box alone, and a frame with
// neither box has no section.
func sideSections(s board.Snapshot, width int, now time.Time) []section {
	wide := width >= wideWidth
	if wide {
		half := (width - 2) / 2
		left := max(half, seatsWidth(s))
		right := width - 2 - left
		giving := false
		if want := min(accountsNeed(s, now), width-2-half); right >= providersMinWidth && want > right && width-2-want >= seatsFloor(s) {
			right = want
			left = width - 2 - right
			giving = true
		}
		if right >= providersMinWidth {
			titled := left == half
			seats := seatsBox(s, left, titled, true)
			if giving {
				seats = seatsBoxGiving(s, left, titled)
			}
			providers := providersBox(s, right, titled, true, now)
			switch {
			case len(seats) > 0 && len(providers) > 0:
				// One section: dropProvidersHalf reads a pair from its rows and
				// turns it into the seats box alone.
				return []section{{rows: boxPair(seats, providers, left, width), step: stepSeats, gap: true}}
			case len(seats) > 0:
				return []section{{rows: seats, step: stepSeats, gap: true}}
			case len(providers) > 0:
				return []section{{rows: providers, step: stepProviders, gap: true}}
			}
			return nil
		}
	}

	seats := seatsBox(s, width, false, wide)
	providers := providersBox(s, width, false, wide, now)
	var secs []section
	if len(seats) > 0 {
		secs = append(secs, section{rows: seats, step: stepSeats})
	}
	if len(providers) > 0 {
		secs = append(secs, section{rows: providers, step: stepProviders})
	}
	for i := range secs {
		secs[i].gap = i == 0
	}
	return secs
}
