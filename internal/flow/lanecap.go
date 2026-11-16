package flow

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
)

// laneCapNotice prints the one warning when the changed-line count cannot be
// read; a test replaces it.
var laneCapNotice = func(line string) { fmt.Fprintln(os.Stderr, line) }

// pickReviewLane returns the lane a review round runs in, and the event line
// when the choice is not a plain keep. The first lane of primary+alts whose
// model cap is absent or covers the changed count wins. A waiver keeps the
// primary whatever its cap; its line is recorded only when the cap was really
// exceeded. False means no lane fits.
func pickReviewLane(primary Lane, alts []Lane, caps map[string]int, changed int, overCap string) (Lane, string, bool) {
	if m := caps[primary.Model]; overCap != "" && m > 0 && m < changed {
		return primary, fmt.Sprintf("lane review %s kept over cap %d (%d lines) by %s",
			laneName(primary.Harness, primary.Model), m, changed, overCap), true
	}
	if caps[primary.Model] == 0 || caps[primary.Model] >= changed {
		return primary, "", true
	}
	for _, alt := range alts {
		if caps[alt.Model] == 0 || caps[alt.Model] >= changed {
			return alt, fmt.Sprintf("lane review %s -> %s: %d changed lines over cap %d",
				laneName(primary.Harness, primary.Model), laneName(alt.Harness, alt.Model), changed, caps[primary.Model]), true
		}
	}
	return Lane{}, "", false
}

// pickReviewLane sets the reviewer lane of the review round about to start.
// It counts the changed lines, keeps the primary under its model's cap or
// under the waiver, moves to the first alternative that fits, and stops
// outside when none does. A cap is checked only where a review round starts:
// a fix that pushes the diff past the cap does not switch the verifier (D-223).
func (t *taskState) pickReviewLane(ctx context.Context, d Deps) error {
	caps := t.p.ModelCaps()
	if len(caps) == 0 && t.req.ReviewerOverCap == "" {
		return nil
	}
	changed, err := d.Git.ChangedLines(t.dir, t.base)
	if err != nil {
		// A numstat error keeps the stored lane: one warning line, no stop.
		laneCapNotice(fmt.Sprintf("anjir2: count the changed lines of %s: %v; keeping the stored reviewer lane", t.id, err))
		return nil
	}
	lane, line, ok := pickReviewLane(t.req.Reviewer, t.req.ReviewerAlts, caps, changed, t.req.ReviewerOverCap)
	if !ok {
		cause := fmt.Errorf("no reviewer lane fits %d changed lines (caps: %s)", changed, capsText(caps))
		return t.fail(ctx, d, cause.Error(), outside(cause))
	}
	note := t.noter(d)
	if line != "" {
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

// actorOfLane returns the actor of the lane whose harness and model match:
// the request's reviewer first, then its alternatives. "" when none matches,
// so an unknown lane records no actor, never another seat's actor.
func actorOfLane(r Request, lane Lane) string {
	if laneID(r.Reviewer) == laneID(lane) {
		return r.ReviewerActor
	}
	for _, alt := range r.ReviewerAlts {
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
