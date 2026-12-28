package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
)

// laneCapNotice prints the one warning when the changed-line count cannot be
// read; a test replaces it.
var laneCapNotice = func(line string) { fmt.Fprintln(os.Stderr, line) }

// pickReviewLane returns the lane a review round runs in, and the event line
// when the choice is not a plain keep; false means no lane fits.
func pickReviewLane(primary Lane, alts []Lane, caps map[string]int, changed int, overCap string, off func(model string, now time.Time) (string, bool), now time.Time) (Lane, string, bool) {
	primaryWindow, primaryOff := laneWindow(primary, off, now)
	if !primaryOff {
		if m := caps[primary.Model]; overCap != "" && m > 0 && m < changed {
			return primary, fmt.Sprintf("lane review %s kept over cap %d (%d lines) by %s",
				laneName(primary.Harness, primary.Model), m, changed, overCap), true
		}
		if caps[primary.Model] == 0 || caps[primary.Model] >= changed {
			return primary, "", true
		}
	}
	for _, alt := range alts {
		if _, isOff := laneWindow(alt, off, now); isOff {
			continue
		}
		if caps[alt.Model] == 0 || caps[alt.Model] >= changed {
			if primaryOff {
				return alt, fmt.Sprintf("lane review %s -> %s: not during %s",
					laneName(primary.Harness, primary.Model), laneName(alt.Harness, alt.Model), primaryWindow), true
			}
			return alt, fmt.Sprintf("lane review %s -> %s: %d changed lines over cap %d",
				laneName(primary.Harness, primary.Model), laneName(alt.Harness, alt.Model), changed, caps[primary.Model]), true
		}
	}
	return Lane{}, "", false
}

// laneWindow reports a lane's not_during window at now; a nil off means none.
func laneWindow(l Lane, off func(model string, now time.Time) (string, bool), now time.Time) (string, bool) {
	if off == nil {
		return "", false
	}
	return off(l.Model, now)
}

// offReason names the lanes whose model is inside a not_during window at now,
// for a no-fit stop.
func offReason(primary Lane, alts []Lane, off func(model string, now time.Time) (string, bool), now time.Time) string {
	var parts []string
	for _, l := range append([]Lane{primary}, alts...) {
		if window, ok := laneWindow(l, off, now); ok {
			parts = append(parts, fmt.Sprintf("%s not during %s", laneName(l.Harness, l.Model), window))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "; " + strings.Join(parts, ", ")
}

// pickReviewLane sets the reviewer lane of the review round about to start;
// a cap is checked only there, never for a fix's verification (D-223). A lane
// whose provider blocked it less than laneBlockTTL ago is skipped, with one
// "lane" event for each skip.
func (t *taskState) pickReviewLane(ctx context.Context, d Deps) error {
	// A pick starts from a single read; only a split tried below replaces it.
	t.split = nil
	caps := t.p.ModelCaps()
	now := d.clock()
	off := t.p.ModelOff
	if len(caps) == 0 && t.req.ReviewerOverCap == "" && !anyLaneOff(t.req.Reviewer, t.req.ReviewerAlts, off, now) {
		return nil
	}
	// A block of the primary is the review round's business (reviewLanes); the
	// pick only keeps a blocked alternative out of the alternatives it weighs.
	blocks, _, _, _ := d.laneBlocks(ctx, t.id, t.req.ReviewerAlts, t.req.ReviewerNamed)
	blocked, alts := partitionLanes(t.req.ReviewerAlts, blocks)
	note := t.noter(d)
	// The pick belongs to the code review, so its skip lines name that round.
	skip := func(b laneBlock) error { return note("lane", skipLine("review", b)) }
	changed, err := d.Git.ChangedLines(t.dir, t.base)
	if err != nil {
		window, primaryOff := laneWindow(t.req.Reviewer, off, now)
		if !primaryOff {
			laneCapNotice(fmt.Sprintf("anjir2: count the changed lines of %s: %v; keeping the stored reviewer lane", t.id, err))
			return nil
		}
		laneCapNotice(fmt.Sprintf("anjir2: count the changed lines of %s: %v; the stored reviewer lane is not during %s", t.id, err, window))
		for i, alt := range t.req.ReviewerAlts {
			if _, isBlocked := blocks[laneID(alt)]; isBlocked {
				continue
			}
			if _, altOff := laneWindow(alt, off, now); altOff {
				continue
			}
			if caps[alt.Model] != 0 {
				continue
			}
			if err := noteSkipsBetween(t.req.ReviewerAlts, -1, i, blocks, skip); err != nil {
				return err
			}
			line := fmt.Sprintf("lane review %s -> %s: not during %s",
				laneName(t.req.Reviewer.Harness, t.req.Reviewer.Model), laneName(alt.Harness, alt.Model), window)
			if err := note("lane", line); err != nil {
				return err
			}
			t.req.Reviewer, t.req.ReviewerActor = alt, alt.Actor
			return nil
		}
		cause := fmt.Errorf("no reviewer lane fits: the changed-line count failed (%v) and %s is not during %s%s",
			err, laneName(t.req.Reviewer.Harness, t.req.Reviewer.Model), window, skippedSuffix(blocked))
		return t.fail(ctx, d, cause.Error(), outside(cause))
	}
	lane, line, ok := pickReviewLane(t.req.Reviewer, alts, caps, changed, t.req.ReviewerOverCap, off, now)
	if !ok {
		reason := fmt.Sprintf("no reviewer lane fits %d changed lines (caps: %s)%s%s", changed, capsText(caps), offReason(t.req.Reviewer, alts, off, now), skippedSuffix(blocked))
		if len(caps) > 0 && t.req.ReviewerOverCap == "" {
			split, noSplit, err := t.splitPick(ctx, d, changed, caps, off, now, blocks)
			if err != nil {
				return err
			}
			if split {
				return nil
			}
			reason += "; no split: " + noSplit
		}
		cause := errors.New(reason)
		return t.fail(ctx, d, cause.Error(), outside(cause))
	}
	if line != "" {
		if lane != t.req.Reviewer {
			if err := noteSkipsBetween(t.req.ReviewerAlts, -1, laneIndexOf(t.req.ReviewerAlts, lane), blocks, skip); err != nil {
				return err
			}
		}
		if err := note("lane", line); err != nil {
			return err
		}
	}
	if lane != t.req.Reviewer {
		t.req.Reviewer = lane
		t.req.ReviewerActor = lane.Actor
	}
	return nil
}

// anyLaneOff reports whether the primary or an alternative is inside a
// not_during window at now.
func anyLaneOff(primary Lane, alts []Lane, off func(model string, now time.Time) (string, bool), now time.Time) bool {
	if _, ok := laneWindow(primary, off, now); ok {
		return true
	}
	for _, alt := range alts {
		if _, ok := laneWindow(alt, off, now); ok {
			return true
		}
	}
	return false
}

// actorOfLane returns the actor of the lane whose harness and model match:
// the request's reviewer first, then its alternatives, then the lanes the
// launch passed over. "" when none matches,
// so an unknown lane records no actor, never another seat's actor.
func actorOfLane(r Request, lane Lane) string {
	if laneID(r.Reviewer) == laneID(lane) {
		return r.ReviewerActor
	}
	for _, alt := range slices.Concat(r.ReviewerAlts, r.ReviewerBefore) {
		if laneID(alt) == laneID(lane) {
			return alt.Actor
		}
	}
	return ""
}

// laneID is a lane's identity for cap and actor lookups: harness and model.
func laneID(l Lane) string {
	return l.Harness + "/" + l.Model
}

// capsText renders the model caps sorted by id, for a stop line.
func capsText(caps map[string]int) string {
	ids := make([]string, 0, len(caps))
	for id := range caps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("%s=%d", id, caps[id])
	}
	return strings.Join(parts, ", ")
}
