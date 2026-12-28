package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

// returnReviewLane puts the lanes the launch passed over for their quota
// (Request.ReviewerBefore) back in front of the stored reviewer, as far as they
// are usable now: outside their not_during window, with no provider block and
// with quota (Deps.LaneReturn). The first one becomes the reviewer; the others
// and the stored reviewer lead the alternatives, so the round weighs its lanes
// in the launch's order. A named lane or a cap waiver keeps the stored lane. The
// stored request does not change: a continue decides again.
func (t *taskState) returnReviewLane(ctx context.Context, d Deps) error {
	if d.LaneReturn == nil || t.req.ReviewerOverCap != "" || t.req.ReviewerNamed != "" {
		return nil
	}
	back, left := d.lanesBack(ctx, t.id, t.req, t.req.ReviewerBefore, t.p.ModelOff)
	if len(back) == 0 {
		return nil
	}
	old := t.req.Reviewer
	old.Actor = t.req.ReviewerActor
	if err := t.noter(d)("lane", returnLine("review", old, back[0], left)); err != nil {
		return t.fail(ctx, d, err.Error(), err)
	}
	alts := append(slices.Clone(back[1:]), old)
	for _, alt := range t.req.ReviewerAlts {
		if !slices.ContainsFunc(back, func(l Lane) bool { return laneID(l) == laneID(alt) }) {
			alts = append(alts, alt)
		}
	}
	t.req.Reviewer, t.req.ReviewerActor, t.req.ReviewerAlts = back[0], back[0].Actor, alts
	return nil
}

// lanesBack returns the lanes that are usable now, in order, with the actor r
// names for each, and the percent left of the first one. A nil off reads no
// not_during window.
func (d Deps) lanesBack(ctx context.Context, id string, r Request, lanes []Lane, off func(model string, now time.Time) (string, bool)) (back []Lane, left int) {
	if d.LaneReturn == nil {
		return nil, 0
	}
	for _, lane := range lanes {
		if _, isOff := laneWindow(lane, off, d.clock()); isOff {
			continue
		}
		if blocks, _, _, _ := d.laneBlocks(ctx, id, []Lane{lane}, ""); len(blocks) > 0 {
			continue
		}
		percent, ok := d.LaneReturn(ctx, id, lane)
		if !ok {
			continue
		}
		if len(back) == 0 {
			left = percent
		}
		lane.Actor = actorOfLane(r, lane)
		back = append(back, lane)
	}
	return back, left
}

// returnLine is the lane event line of a round that goes back to an earlier lane.
func returnLine(kind string, from, to Lane, left int) string {
	return fmt.Sprintf("lane %s %s -> %s: quota is back (%d percent left)",
		kind, laneName(from.Harness, from.Model), laneName(to.Harness, to.Model), left)
}

// SameModelLanes returns the request's reviewer lanes that run the model of
// lane, in the launch's order: the lanes it passed over, its reviewer, then the
// alternatives. Only these may verify a fix, because the model that judged the
// work verifies it. Without a model name the harness decides, so two harnesses
// never count as one model. lane itself is one of them when the request lists it.
func SameModelLanes(r Request, lane Lane) []Lane {
	primary := r.Reviewer
	primary.Actor = r.ReviewerActor
	var same []Lane
	for _, l := range slices.Concat(r.ReviewerBefore, []Lane{primary}, r.ReviewerAlts) {
		if l.Model == lane.Model && (l.Model != "" || l.Harness == lane.Harness) && laneIndexOf(same, l) < 0 {
			same = append(same, l)
		}
	}
	return same
}

// verifyLanes sets the lanes of a verification on s: the usable earlier lanes
// of the model, then the judging lane, then the later lanes of the model; an
// earlier lane that is not usable now is left out. It reads the launch's order
// from the stored request, because a round that moved keeps only its own lane.
// Caps and not_during windows choose a review's model, never a verification's
// lane. It reports false when there is no stored request, when the judging lane
// is not among the request's lanes, or when no second lane is left.
func (d Deps) verifyLanes(ctx context.Context, s *reviewStep) (bool, error) {
	encoded, _, ok, err := d.Ledger.TaskRequest(s.id)
	if err != nil || !ok {
		return false, err
	}
	var stored Request
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		return false, err
	}
	old := s.req.Reviewer
	old.Actor = s.req.ReviewerActor
	same := SameModelLanes(stored, old)
	at := laneIndexOf(same, old)
	if at < 0 {
		return false, nil
	}
	back, left := d.lanesBack(ctx, s.id, stored, same[:at], nil)
	if len(back) > 0 {
		if err := s.note("lane", returnLine("verification", old, back[0], left)); err != nil {
			return false, err
		}
	}
	lanes := slices.Concat(back, []Lane{old}, same[at+1:])
	if len(lanes) < 2 {
		return false, nil
	}
	s.req.Reviewer, s.req.ReviewerActor, s.req.ReviewerAlts = lanes[0], lanes[0].Actor, lanes[1:]
	s.caps, s.off = nil, nil
	return true, nil
}
