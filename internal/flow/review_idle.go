package flow

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// leaveIdleLane ends the reviewer run of a lane whose reviewer stayed idle
// twice and closes its pane; the round then returns a laneOut and reviewLanes
// picks the next lane. The run ends "stopped"/"stalled", which is neither a
// provider block nor a clear of one, so nothing is stored for the lane.
func (d Deps) leaveIdleLane(ctx context.Context, s reviewStep, rev seat, se stallError, werr error) error {
	fail := func(reason string, cause error) error {
		return d.stopReview(ctx, s, rev, reason, reason, cause)
	}
	if err := s.runs.end(rev.run, "stopped", "stalled"); err != nil {
		return fail(fmt.Sprintf("end reviewer run: %v", err), outside(err))
	}
	if !d.KeepPanes {
		if err := d.Herdr.ClosePane(ctx, rev.pane); err != nil {
			return fail(fmt.Sprintf("close reviewer pane: %v", err), outside(err))
		}
	}
	return laneOut{lane: s.req.Reviewer, idle: se.after, err: werr}
}

// idleSwitchLine is the lane event line of a round that moves to the next lane
// because its reviewer stayed idle twice.
func idleSwitchLine(kind string, from, to Lane, after time.Duration) string {
	return fmt.Sprintf("lane %s %s -> %s: reviewer idle twice (stall after %s)",
		kind, laneName(from.Harness, from.Model), laneName(to.Harness, to.Model), after)
}

// stopIdleNoLaneLeft stops a review round whose reviewer stayed idle twice on
// every lane it tried. The reason names each tried lane, the reason no split
// helped when the round weighed one, and the lanes a recent provider block
// skipped; the stop itself is an outside cause, like the odd-output stop: a
// reviewer that goes quiet is not the change's fault.
func (d Deps) stopIdleNoLaneLeft(ctx context.Context, s reviewStep, after time.Duration, tried, skipped []Lane, noSplit string) error {
	reason := fmt.Sprintf("stalled: reviewer idle for %s after the interrupt%s; no reviewer lane left (tried: %s); worktree kept", after, noSplitPart(noSplit), laneNames(tried))
	reason += skippedSuffix(skipped)
	return d.stopReview(ctx, s, seat{}, reason, reason, outside(errors.New(reason)))
}
