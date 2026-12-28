package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// errNoSeatLane marks a reviewer seat with no lane of its own: the resolver
// found no harness for it, so it contributes no alternative.
var errNoSeatLane = errors.New("no reviewer seat lane")

// reviewerAlts builds a request's alternative reviewer lanes, in order: the
// reviewer seat's own configured lane first (resolved by the same resolver a
// run uses), then the roster lanes. Lanes on the writer's model, lanes the
// seat's models refuse, lanes equal to the primary by harness and model, and
// duplicates are dropped. A lane whose own login was refused is dropped with one
// line. A lane with no quota left is kept with one line: its quota can come back,
// and a review round that reaches it reads it again (stageQuota). A lane whose
// read fails is kept with a warning. For an Anthropic writer the Anthropic
// roster lanes go last, the rest keeping their order (D-208 Q1).
// A seat that does not fill the reviewer role (a doc reviewer) takes its lanes
// (Seat.Order) whose harness is installed in place of the roster, in the order
// the project wrote them (D-2634).
func (a *App) reviewerAlts(ctx context.Context, l *ledger.Ledger, p config.Project, worker, primary flow.Lane, reviewerSeat string) ([]flow.Lane, error) {
	home, err := reviewerClaudeHome(l, reviewerSeat)
	if err != nil {
		return nil, err
	}
	var alts []flow.Lane
	seen := []string{laneID(primary)}
	// add passes the filters and the dedup, then judges the lane unless the
	// fill read it already: a lane under its ask line is dropped (it would run
	// later under its line without the user's answer), an empty one is kept with
	// one line, an unreadable one with a warning, and one whose own login is
	// refused is dropped with one line. empty says the fill read 0 percent: a
	// second read of a quota_cmd can differ and drop that lane.
	add := func(lane flow.Lane, checked, empty bool) {
		if lanekeys.SameModel(worker, lane) || checkSeatModels(p, reviewerSeat, lane) != nil {
			return
		}
		id := laneID(lane)
		for _, got := range seen {
			if got == id {
				return
			}
		}
		seen = append(seen, id)
		if !checked {
			verdict, reading, readErr := quota.Judge(ctx, a.laneReader(p, home), config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort})
			switch verdict {
			case quota.Empty:
				empty = true
			case quota.Refused:
				fmt.Fprintf(a.stderr(), "quota: dropped reviewer alternative %s: %s\n", id, quota.RefusedText(quota.RefusedStatus(readErr)))
				return
			case quota.Readable:
				if line := a.askLine(p, lane.Model); reading.Percent < line {
					fmt.Fprintf(a.stderr(), "quota: dropped reviewer alternative %s: %d percent, under its ask line %d\n", id, reading.Percent, line)
					return
				}
			case quota.Unreadable:
				fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", id, readErr)
			}
		}
		if empty {
			fmt.Fprintf(a.stderr(), "quota: reviewer alternative %s has %v now; kept, and a review round that reaches it reads its quota again\n", id, errQuotaEmpty)
		}
		alts = append(alts, lane)
	}
	seatLane, actor, err := a.fillLaneFallback(ctx, l, p, flow.Lane{}, reviewerSeat, "", nil, nil, home, func() error { return errNoSeatLane })
	var under *quota.UnderError
	var refused seatModelError
	if err != nil {
		switch {
		case errors.Is(err, errNoSeatLane), errors.As(err, &refused):
			// A saved lane the seat's models list refuses is no alternative; the
			// reviewer named on the command line still runs.
		case errors.Is(err, errQuotaEmpty):
			add(seatLane, true, true)
		case errors.As(err, &under):
			fmt.Fprintf(a.stderr(), "quota: dropped reviewer alternative %s: %s\n", underLaneID(under, seatLane), underReason(under.Lanes[0]))
		default:
			return nil, err
		}
	} else {
		seatLane.Actor = actor
		add(seatLane, true, false)
	}
	rest := lanekeys.OtherLanes(p.Roster, worker)
	seatOrder := reviewerSeat != p.Role(config.RoleReviewer)
	if seatOrder {
		rest = nil
		seat, _ := p.Seat(reviewerSeat)
		for _, o := range seat.Order {
			if a.harnessMissing(o.Harness) == "" {
				rest = append(rest, o)
			}
		}
	}
	for _, lane := range rest {
		add(flow.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort, Actor: lane.Actor}, false, false)
	}
	if isAnthropic(worker) && !seatOrder {
		sort.SliceStable(alts, func(i, j int) bool { return !isAnthropic(alts[i]) && isAnthropic(alts[j]) })
	}
	return alts, nil
}

// reviewerBefore is the lanes the launch passed over for their quota before it
// took primary, in pick order: a later review round may go back to them. The
// writer's model, a model the seat's list refuses and duplicates are left out.
func (a *App) reviewerBefore(p config.Project, worker, primary flow.Lane, seat string) []flow.Lane {
	var out []flow.Lane
	seen := []string{laneID(primary)}
	for _, lane := range a.passedLanes {
		if slices.Contains(seen, laneID(lane)) || lanekeys.SameModel(worker, lane) || checkSeatModels(p, seat, lane) != nil {
			continue
		}
		seen = append(seen, laneID(lane))
		out = append(out, lane)
	}
	return out
}

// isAnthropic reports whether the lane runs an Anthropic model: the claude
// harness, or a model id with an Anthropic prefix.
func isAnthropic(l flow.Lane) bool {
	return l.Harness == "claude" || strings.HasPrefix(l.Model, "anthropic/") || strings.HasPrefix(l.Model, "claude-")
}

// laneID is a lane's identity for the alternatives: harness and model.
func laneID(l flow.Lane) string {
	return l.Harness + "/" + l.Model
}
