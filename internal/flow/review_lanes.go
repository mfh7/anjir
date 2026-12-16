package flow

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// laneOut ends a code-review round whose reviewer hit a provider block or
// stayed idle twice: the run is over and reviewLanes picks the next lane. It is
// never a stop.
type laneOut struct {
	lane  Lane
	label string
	err   error // the wait's own error, for a stop with no lane left
	// idle is the stall bound when the round left the lane because its reviewer
	// stayed idle twice (leaveIdleLane); zero for a provider block.
	idle time.Duration
}

func (e laneOut) Error() string {
	return fmt.Sprintf("reviewer %s blocked: %s", laneName(e.lane.Harness, e.lane.Model), e.label)
}

// leaveBlockedLane ends the blocked reviewer run and closes its pane; the round
// then returns a laneOut, with no cause event and no escalation.
func (d Deps) leaveBlockedLane(ctx context.Context, s reviewStep, rev seat, pb providerBlock, werr error) error {
	fail := func(reason string, cause error) error {
		return d.stopReview(ctx, s, rev, reason, reason, cause)
	}
	if err := s.runs.end(rev.run, "stopped", "provider blocked: "+pb.label); err != nil {
		return fail(fmt.Sprintf("end reviewer run: %v", err), outside(err))
	}
	if !d.KeepPanes {
		if err := d.Herdr.ClosePane(ctx, rev.pane); err != nil {
			return fail(fmt.Sprintf("close reviewer pane: %v", err), outside(err))
		}
	}
	return laneOut{lane: s.req.Reviewer, label: pb.label, err: werr}
}

// reviewLanes runs a review round and, while the reviewer's provider is
// blocked, repeats it on the next lane of the request's alternatives. Each
// lane runs at most once, and a lane whose provider blocked it less than
// laneBlockTTL ago is skipped with one lane event, in both kinds of round. s
// ends holding the lane that reviewed, for the checkpoint and the verification
// (D-223).
func (d Deps) reviewLanes(ctx context.Context, s *reviewStep, run func(reviewStep) (verdict, error), kind string) (verdict, error) {
	// One start state for the round: a lane that left without a check sets no baseline.
	s.readOnly = &readOnlyBase{}
	defer func() { s.readOnly = nil }()
	lanes := append([]Lane{s.req.Reviewer}, s.req.ReviewerAlts...)
	blocks, namedBlock, namedBlocked, cleared := d.laneBlocks(ctx, s.id, lanes, s.req.ReviewerNamed)
	blocked, _ := partitionLanes(lanes, blocks)
	var tried []Lane
	label := ""
	// exclude is the next-lane search's exclusion list: the lanes that ran and
	// the lanes a recent provider block skipped.
	exclude := func() []Lane { return append(append([]Lane{}, tried...), blocked...) }
	skip := func(b laneBlock) error { return s.note("lane", skipLine(kind, b)) }
	fail := func(err error) error {
		return d.stopReview(ctx, *s, seat{}, err.Error(), err.Error(), err)
	}
	// A cleared block is gone: one lane event per cleared lane, before any
	// skip, switch, named line or run. No other round writes these.
	for _, c := range cleared {
		if err := s.note("lane", clearedLine(kind, c)); err != nil {
			return verdict{}, fail(err)
		}
	}
	// The lane the command line named starts even inside its block; one lane
	// event says so, once per round.
	namedNoted := false
	noteNamed := func() error {
		if namedNoted || !namedBlocked || laneID(s.req.Reviewer) != s.req.ReviewerNamed {
			return nil
		}
		namedNoted = true
		return s.note("lane", namedLine(kind, namedBlock, s.req.ReviewerNamedBy))
	}

	// A primary whose provider blocked it less than laneBlockTTL ago never
	// starts: the round moves to the next lane, as it does after a live block.
	if b, isBlocked := blocks[laneID(s.req.Reviewer)]; isBlocked {
		if err := skip(b); err != nil {
			return verdict{}, fail(err)
		}
		label = b.label
		next, ok := d.nextReviewLane(*s, exclude())
		var split *reviewSplit
		var splitText, noSplit string
		if !ok {
			next, split, splitText, noSplit, ok = d.switchSplit(*s, exclude())
		}
		if !ok {
			return verdict{}, d.stopNoLaneLeft(ctx, *s, label, tried, blocked, blocks, noSplit)
		}
		from := laneIndexOf(s.req.ReviewerAlts, s.req.Reviewer)
		if err := noteSkipsBetween(s.req.ReviewerAlts, from, laneIndexOf(s.req.ReviewerAlts, next), blocks, skip); err != nil {
			return verdict{}, fail(err)
		}
		if err := s.note("lane", switchLine(kind, s.req.Reviewer, next, b.label)); err != nil {
			return verdict{}, fail(err)
		}
		if splitText != "" {
			if err := s.note("lane", splitText); err != nil {
				return verdict{}, fail(err)
			}
		}
		s.req.Reviewer, s.req.ReviewerActor = next, next.Actor
		if split != nil {
			s.split = split
		}
	}

	tried = append(tried, s.req.Reviewer)
	for {
		if err := noteNamed(); err != nil {
			return verdict{}, fail(err)
		}
		v, err := run(*s)
		var out laneOut
		if !errors.As(err, &out) {
			return v, err
		}
		if out.label != "" {
			label = out.label
		}
		next, ok := d.nextReviewLane(*s, exclude())
		if !ok && len(s.req.ReviewerAlts) == 0 && len(blocked) == 0 {
			reason := reportFailure(ctx, d.workerTimeout(), out.err)
			return verdict{}, d.stopReview(ctx, *s, seat{}, reason, reason, reportCause(out.err))
		}
		var split *reviewSplit
		var splitText, noSplit string
		if !ok {
			next, split, splitText, noSplit, ok = d.switchSplit(*s, exclude())
		}
		if !ok {
			if out.idle > 0 {
				return verdict{}, d.stopIdleNoLaneLeft(ctx, *s, out.idle, tried, blocked, noSplit)
			}
			return verdict{}, d.stopNoLaneLeft(ctx, *s, label, tried, blocked, blocks, noSplit)
		}
		from := laneIndexOf(s.req.ReviewerAlts, s.req.Reviewer)
		if err := noteSkipsBetween(s.req.ReviewerAlts, from, laneIndexOf(s.req.ReviewerAlts, next), blocks, skip); err != nil {
			return verdict{}, fail(err)
		}
		line := switchLine(kind, out.lane, next, out.label)
		if out.idle > 0 {
			line = idleSwitchLine(kind, out.lane, next, out.idle)
		}
		if err := s.note("lane", line); err != nil {
			return verdict{}, fail(err)
		}
		if splitText != "" {
			if err := s.note("lane", splitText); err != nil {
				return verdict{}, fail(err)
			}
		}
		s.req.Reviewer, s.req.ReviewerActor = next, next.Actor
		if split != nil {
			s.split = split
		}
		tried = append(tried, next)
	}
}

// stopNoLaneLeft stops a review round with no lane left. A round in which no
// lane started says which block skipped each lane and does not spend one of
// the task's continues; a round in which a lane ran keeps today's text. noSplit
// names why no split helped, when the round weighed one.
func (d Deps) stopNoLaneLeft(ctx context.Context, s reviewStep, label string, tried, skipped []Lane, blocks map[string]laneBlock, noSplit string) error {
	reason := noLaneStartedReason(s.req.Reviewer, s.req.ReviewerAlts, blocks, noSplit)
	if len(tried) > 0 {
		reason = fmt.Sprintf("provider error: %s%s; no reviewer lane left (tried: %s); worktree kept", label, noSplitPart(noSplit), laneNames(tried))
		if len(skipped) > 0 {
			reason += "; skipped: " + laneNames(skipped)
		}
	}
	return d.stopReview(ctx, s, seat{}, reason, reason, outside(errors.New(reason)))
}

// nextReviewLane picks the first untried alternative that is not inside a
// not_during window and whose model cap covers the changed lines. A split
// review asks for a lane that covers the larger part, so it reads no count.
func (d Deps) nextReviewLane(s reviewStep, tried []Lane) (Lane, bool) {
	rest := untriedLanes(s.req.ReviewerAlts, tried)
	if len(rest) == 0 {
		return Lane{}, false
	}
	now := d.clock()
	changed := 0
	if s.split != nil {
		changed = s.split.larger
	} else if len(s.caps) > 0 {
		n, err := d.Git.ChangedLines(s.dir, s.base)
		if err != nil {
			laneCapNotice(fmt.Sprintf("anjir2: count the changed lines of %s: %v; only reviewer lanes without a cap are used", s.id, err))
			var uncapped []Lane
			for _, l := range rest {
				if s.caps[l.Model] == 0 {
					if _, off := laneWindow(l, s.off, now); !off {
						uncapped = append(uncapped, l)
					}
				}
			}
			if len(uncapped) == 0 {
				return Lane{}, false
			}
			return uncapped[0], true
		}
		changed = n
	}
	lane, _, ok := pickReviewLane(rest[0], rest[1:], s.caps, changed, "", s.off, now)
	return lane, ok
}
