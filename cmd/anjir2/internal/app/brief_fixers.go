package app

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefFixers fills the brief-writer seat's corrector lanes and texts on a
// request whose brief round can block. It returns the request only: a seat
// that fails refuses nothing.
func (a *App) briefFixers(ctx context.Context, l *ledger.Ledger, p config.Project, req flow.Request) flow.Request {
	if req.BriefReviewer == (flow.Lane{}) || req.Tier == flow.TierSpec || req.BriefOnly ||
		req.MergeSHA != "" || req.BriefFixed != "" || req.NoBriefRound {
		return req
	}
	seat, _ := p.Seat(briefWriterSeat)
	own, actor, ownErr := ownFields(l, p, seat, "", flow.Lane{})
	if ownErr == nil && own.Harness == "" && own.Model == "" && !actor && len(seat.Order) == 0 {
		return req
	}
	oldNotified, oldLanes := a.fallbackNotified, a.launchLanes
	a.fallbackNotified = true
	a.launchLanes = nil
	defer func() {
		a.fallbackNotified = oldNotified
		a.launchLanes = oldLanes
	}()

	ownLine := func(reason string) {
		fmt.Fprintf(a.stderr(), "brief correction: seat %q: %s\n", briefWriterSeat, reason)
	}
	var fixers []flow.Lane
	seen := map[string]bool{}
	lane, laneActor, err := a.briefWriterLane(ctx, l, p)
	if ownErr != nil && err == nil {
		err = ownErr
	}
	if lane.Harness != "" && lane.Model != "" {
		seen[laneID(lane)] = true
	}
	why := ""
	if err == nil {
		why = a.harnessMissing(lane.Harness)
	}
	switch {
	case err != nil:
		ownLine(err.Error())
	case why != "":
		ownLine(why)
	default:
		lane.Actor = laneActor
		fixers = append(fixers, lane)
	}

	if sl, err := a.seatCandidates(ctx, l, p, seat, "", "", lane, nil, nil, time.Now(), ""); err == nil {
		for _, c := range sl.lanes {
			if c.Model == "" {
				continue
			}
			next := flow.Lane{Harness: c.Harness, Model: c.Model, Effort: c.Effort}
			id := laneID(next)
			if seen[id] {
				continue
			}
			seen[id] = true
			if _, err := a.pickLane(ctx, l, p, []config.Lane{c}, ""); err != nil {
				continue
			}
			fixers = append(fixers, next)
		}
	}

	req.BriefFixers = fixers
	req.BriefFixProfile = seat.PromptProfile()
	req.BriefFixTextRule = seat.TextRule
	req.BriefFixUserRules = seatUserRulesBlock(p, briefWriterSeat)
	return req
}
