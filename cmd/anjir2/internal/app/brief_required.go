package app

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefLaneRequired refuses a reviewed run whose brief round has no lane,
// unless the run has no round (--brief-fixed or --no-brief-round) or a stored
// pass applies. A --brief-only run never reads a pass, so its round, which is
// all it runs, is never skipped. A failed read of the pass refuses the run
// with its error.
func briefLaneRequired(l *ledger.Ledger, req flow.Request, reason error) error {
	if req.Tier != flow.TierReviewed || req.BriefFixed != "" || req.NoBriefRound {
		return nil
	}
	id, err := flow.BriefPass(l, req)
	if err != nil {
		return err
	}
	if id != "" {
		return nil
	}
	return fmt.Errorf("run: the reviewed tier needs a brief round and it has no reviewer: %w; give the brief-reviewer seat a lane on another model, or wait for quota", reason)
}

// briefSeatLaneResolve resolves the brief-reviewer seat's lane and its
// alternatives, and returns a no-lane error as reason without printing it;
// any other error comes back as err. A lane the request already holds is kept,
// as briefSeatLane keeps it.
func (a *App) briefSeatLaneResolve(ctx context.Context, l *ledger.Ledger, p config.Project, worker flow.Lane, reviewerSeat string, given flow.Lane) (flow.Lane, []flow.Lane, error, error) {
	bseat, ok := p.Seat(briefReviewerSeat)
	if !ok {
		return given, nil, nil, nil
	}
	home, err := reviewerClaudeHome(l, reviewerSeat)
	if err != nil {
		return given, nil, nil, err
	}
	skip, err := briefSkip(l, p, worker)
	if err != nil {
		return given, nil, nil, err
	}
	bl, err := a.seatCandidates(ctx, l, p, bseat, p.Role(config.RoleReviewer), "", given, nil, &skip.lane, time.Now(), home)
	if err != nil && !noLaneLeft(err) {
		return given, nil, nil, err
	}
	lane, actor := given, given.Actor
	if err == nil && given == (flow.Lane{}) {
		lane, actor, err = a.fillFrom(true, func() (flow.Lane, string, error) {
			return a.fillLaneFallback(ctx, l, p, bl.preset, bseat.Name, "", bl.lanes, bl.lanes, home, bl.none)
		})
		if err == nil && (lane.Harness == "" || lanekeys.SameModel(skip.lane, lane)) {
			err = &seatRefusal{fmt.Sprintf("seat %q has no lane on a model other than %s's (%s)", bseat.Name, skip.who, skip.label)}
		}
		if err == nil {
			err = checkSeatModels(p, bseat.Name, lane)
		}
		if err == nil {
			err = checkModelTime(p, lane, time.Now())
		}
	}
	if err != nil {
		if !noLaneLeft(err) {
			return given, nil, nil, err
		}
		if given != (flow.Lane{}) {
			return given, nil, nil, nil
		}
		return flow.Lane{}, nil, err, nil
	}
	lane.Actor = actor
	return lane, a.briefAlts(ctx, p, bl.lanes, lane, home), nil, nil
}
