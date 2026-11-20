package app

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// errNoSeatLane marks a reviewer seat with no lane of its own: the resolver
// found no harness for it, so it contributes no alternative.
var errNoSeatLane = errors.New("no reviewer seat lane")

// reviewerAlts builds a request's alternative reviewer lanes, in order: the
// reviewer seat's own configured lane first (resolved by the same resolver a
// run uses), then the roster lanes. Lanes on the writer's model, lanes the
// seat's models refuse, lanes equal to the primary by harness and model, and
// duplicates are dropped. For an Anthropic writer the Anthropic lanes go last,
// the rest keeping their order (D-208 Q1). The brief round reads the list too.
func (a *App) reviewerAlts(ctx context.Context, l *ledger.Ledger, p config.Project, worker, primary flow.Lane, reviewerSeat string) ([]flow.Lane, error) {
	var alts []flow.Lane
	seen := []string{laneID(primary)}
	add := func(lane flow.Lane) {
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
		alts = append(alts, lane)
	}
	seatLane, actor, err := a.fillLaneWithActor(ctx, l, p, flow.Lane{}, reviewerSeat, "", nil, func() error { return errNoSeatLane })
	if err != nil && !errors.Is(err, errNoSeatLane) {
		return nil, err
	}
	if err == nil {
		seatLane.Actor = actor
		add(seatLane)
	}
	for _, lane := range lanekeys.OtherLanes(p.Roster, worker) {
		add(flow.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort, Actor: lane.Actor})
	}
	if isAnthropic(worker) {
		sort.SliceStable(alts, func(i, j int) bool { return !isAnthropic(alts[i]) && isAnthropic(alts[j]) })
	}
	return alts, nil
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
