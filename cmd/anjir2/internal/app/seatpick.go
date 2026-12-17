package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// pickWriterSeat chooses the seat that fills the writer lane of a run, and
// returns the request with its tier raised to the seat's minimum.
//
// The seat is the one --seat names; else, when --scope is given and every
// entry lies inside the paths of exactly one write seat, that seat; else the
// seat of the writer role. A scope that two write seats cover is refused, because the
// choice would be a guess. The changed paths are unknown before the writer
// runs, so the declared scope is the only path list there is.
//
// The brief-writer seat is refused however it was chosen: it is reserved for
// anjir2 brief write (D-2340).
func pickWriterSeat(p config.Project, req flow.Request) (config.Seat, flow.Request, error) {
	name := req.Seat
	if name == "" {
		matches := p.SeatsForScope(req.Scope)
		switch {
		case len(matches) > 1:
			return config.Seat{}, req, fmt.Errorf("the scope matches the paths of seats %s: use --seat <name>", strings.Join(matches, " and "))
		case len(matches) == 1:
			name = matches[0]
		default:
			name = p.Role(config.RoleWriter)
		}
	}
	seat, ok := p.Seat(name)
	if !ok {
		return config.Seat{}, req, fmt.Errorf("unknown seat %q: the seats are %s", name, strings.Join(p.SeatNames(), ", "))
	}
	if name == briefWriterSeat {
		return config.Seat{}, req, fmt.Errorf("seat %q writes briefs only through anjir2 brief write: --seat takes a seat that writes a run's work", name)
	}
	if seat.Does != config.DoesWrite {
		return config.Seat{}, req, fmt.Errorf("seat %q does %s: --seat takes a seat with does = %q", name, doesWord(seat.Does), config.DoesWrite)
	}
	req.Seat = name
	tier := lanekeys.FirstSet(req.Tier, flow.TierOneShot)
	if seat.Tier != "" && config.TierRank(tier) < config.TierRank(seat.Tier) {
		if req.TierForced {
			return config.Seat{}, req, fmt.Errorf("--tier %s is below the minimum tier %s of seat %q: use --tier %s or higher", tier, seat.Tier, name, seat.Tier)
		}
		req.Tier = seat.Tier
		req.TierReason = fmt.Sprintf("seat %s needs at least the %s tier", name, seat.Tier)
	}
	return seat, req, nil
}

// doesWord names what a seat does, for an error line.
func doesWord(does string) string {
	if does == "" {
		return "nothing a run uses"
	}
	return fmt.Sprintf("%q", does)
}
