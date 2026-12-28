package flow

import (
	"context"
	"fmt"
	"slices"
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
	var back []Lane
	left := 0
	for _, lane := range t.req.ReviewerBefore {
		if _, off := laneWindow(lane, t.p.ModelOff, d.clock()); off {
			continue
		}
		if blocks, _, _, _ := d.laneBlocks(ctx, t.id, []Lane{lane}, ""); len(blocks) > 0 {
			continue
		}
		percent, ok := d.LaneReturn(ctx, lane)
		if !ok {
			continue
		}
		if len(back) == 0 {
			left = percent
		}
		lane.Actor = actorOfLane(t.req, lane)
		back = append(back, lane)
	}
	if len(back) == 0 {
		return nil
	}
	old := t.req.Reviewer
	old.Actor = t.req.ReviewerActor
	line := fmt.Sprintf("lane review %s -> %s: quota is back (%d percent left)",
		laneName(old.Harness, old.Model), laneName(back[0].Harness, back[0].Model), left)
	if err := t.noter(d)("lane", line); err != nil {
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
