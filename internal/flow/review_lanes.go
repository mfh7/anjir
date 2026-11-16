package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// laneOut ends a code-review round whose reviewer hit a provider block: the
// run is over and reviewLanes picks the next lane. It is never a stop.
type laneOut struct {
	lane  Lane
	label string
	err   error // the wait's own error, for a stop with no lane left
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
// lane runs at most once. s ends holding the lane that reviewed, for the
// checkpoint and the verification (D-223).
func (d Deps) reviewLanes(ctx context.Context, s *reviewStep, run func(reviewStep) (verdict, error), kind string) (verdict, error) {
	tried := []Lane{s.req.Reviewer}
	for {
		v, err := run(*s)
		var out laneOut
		if !errors.As(err, &out) {
			return v, err
		}
		next, ok := d.nextReviewLane(*s, tried)
		if !ok && len(s.req.ReviewerAlts) == 0 {
			reason := reportFailure(ctx, d.workerTimeout(), out.err)
			return verdict{}, d.stopReview(ctx, *s, seat{}, reason, reason, reportCause(out.err))
		}
		if !ok {
			names := make([]string, len(tried))
			for i, l := range tried {
				names[i] = laneName(l.Harness, l.Model)
			}
			reason := fmt.Sprintf("provider error: %s; no reviewer lane left (tried: %s); worktree kept", out.label, strings.Join(names, ", "))
			return verdict{}, d.stopReview(ctx, *s, seat{}, reason, reason, outside(errors.New(reason)))
		}
		line := fmt.Sprintf("lane %s %s -> %s: provider blocked (%s)", kind,
			laneName(out.lane.Harness, out.lane.Model), laneName(next.Harness, next.Model), out.label)
		if err := s.note("lane", line); err != nil {
			return verdict{}, d.stopReview(ctx, *s, seat{}, err.Error(), err.Error(), err)
		}
		s.req.Reviewer, s.req.ReviewerActor = next, next.Actor
		tried = append(tried, next)
	}
}

// nextReviewLane picks the first untried alternative that is not inside a
// not_during window and whose model cap covers the changed lines.
func (d Deps) nextReviewLane(s reviewStep, tried []Lane) (Lane, bool) {
	var rest []Lane
	for _, alt := range s.req.ReviewerAlts {
		seen := false
		for _, t := range tried {
			seen = seen || laneID(t) == laneID(alt)
		}
		if !seen {
			rest = append(rest, alt)
		}
	}
	if len(rest) == 0 {
		return Lane{}, false
	}
	now := d.clock()
	changed := 0
	if len(s.caps) > 0 {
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
