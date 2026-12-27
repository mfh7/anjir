package flow

import (
	"context"
	"fmt"
	"time"
)

// sizePrefix opens the stop line of a ticket over its [size] cap.
const sizePrefix = "size: "

// noBriefRoundLines is the changed-line limit of a --no-brief-round task, in
// one file; no project setting changes it.
const noBriefRoundLines = 10

// sizeCheck counts the ticket's changed lines, code and tests, without the
// project's [size] exclude globs, and stops the task when the count is over
// the cap. A cap of 0 is off and reads nothing, unless the run carries
// --no-brief-round: that limit is 10 changed lines in one file, over every
// changed path, and neither [size] exclude nor --size-ok lifts it. A request
// that carries the decision letting the ticket go over the cap is not stopped,
// and one dispatch line records the decision. A merge task counts the paths
// its merge resolves; the library's own count is <P1>..HEAD, so an upstream
// hunk inside a selected file counts too. Every other task counts every path
// the branch changed.
func (t *taskState) sizeCheck(ctx context.Context, d Deps) error {
	limit := t.p.TicketLineCap()
	if limit == 0 && !t.req.NoBriefRound {
		return nil
	}
	files, err := d.measuredLinesByFile(t.dir, t.base, t.req.mergeIdentity())
	if err != nil {
		return t.fail(ctx, d, sizePrefix+"the ticket's changed-line count failed: "+err.Error(), outside(err))
	}
	if t.req.NoBriefRound {
		total := 0
		for _, lines := range files {
			total += lines
		}
		paths, err := d.scopedPaths(t.dir, t.base, t.req.mergeIdentity())
		if err != nil {
			return t.fail(ctx, d, sizePrefix+"the ticket's changed-path count failed: "+err.Error(), outside(err))
		}
		changed := make(map[string]struct{}, len(files)+len(paths))
		for path := range files {
			changed[path] = struct{}{}
		}
		for _, path := range paths {
			changed[path] = struct{}{}
		}
		if total > noBriefRoundLines || len(changed) > 1 {
			return t.fail(ctx, d, fmt.Sprintf("no brief round: %d changed lines in %d file(s), over the limit of --no-brief-round, %d lines in one file; launch it again without the flag, with --supersedes %s",
				total, len(changed), noBriefRoundLines, t.id), nil)
		}
	}
	if limit == 0 {
		return nil
	}
	total := 0
	testLines := 0
	for path, lines := range files {
		if t.p.SizeExcluded(path) {
			continue
		}
		total += lines
		if t.p.IsTest(path) {
			testLines += lines
		}
	}
	if total > limit {
		// A recorded answer of the user or of a delegate keeps the change: the
		// run goes on, and the dispatch line records which decision let it
		// (D-1031 P5 a).
		if t.req.SizeOK != "" {
			return t.noter(d)("dispatch", fmt.Sprintf("%s%d changed lines (code and tests) over the ticket cap %d, kept by %s",
				sizePrefix, total, limit, t.req.SizeOK))
		}
		// The cause is the flow's own verdict: unset, and the worktree and
		// branch are kept for the split.
		return t.fail(ctx, d, fmt.Sprintf("%s%d changed lines (code and tests) over the ticket cap %d: %d in test files, %d in other files; split the ticket by testable behaviour, or if it cannot be split, get a yes to a decision whose question starts with \"size: continue %s:\" and run anjir2 continue %s --size-ok D-n%s",
			sizePrefix, total, limit, testLines, total-testLines, t.id, t.id, t.noLanePart(files)), nil)
	}
	return nil
}

// noLanePart says, for the size stop of a reviewed task, that no reviewer
// lane's cap covers the diff, whole or split into its code and test files, so
// the size yes alone would stop the task again at the review. It is "" on
// another tier, when no cap is weighed and when a lane fits. It counts every
// changed path, [size] exclude included, as the lane pick does, and weighs the
// caps only: a lane that is off or blocked now may be free when the task goes
// on. It names no caps, because the ledger cuts a long event line at its end,
// where the worktree note stands.
func (t *taskState) noLanePart(files map[string]int) string {
	caps := t.p.ModelCaps()
	if t.req.tier() != TierReviewed || len(caps) == 0 || t.req.ReviewerOverCap != "" {
		return ""
	}
	changed := 0
	for _, lines := range files {
		changed += lines
	}
	if _, _, ok := pickReviewLane(t.req.Reviewer, t.req.ReviewerAlts, caps, changed, "", nil, time.Time{}); ok {
		return ""
	}
	a, b, why := planSplit(files, t.p.TestFileGlobs())
	if why == "" {
		var ok bool
		if _, why, ok = fitSplit(t.req.Reviewer, t.req.ReviewerAlts, caps, nil, time.Time{}, nil, a, b); ok {
			return ""
		}
	}
	return fmt.Sprintf("; that yes alone is not enough: no reviewer lane fits %d changed lines%s; name one that does in the same continue, with --reviewer-harness, --reviewer-model and --decision",
		changed, noSplitPart(why))
}

// measuredLinesByFile counts the changed lines of each path the size check
// judges: the resolution set of a merge task, every changed path otherwise. A
// missing merge and any read failure are errors, never an empty count.
func (d Deps) measuredLinesByFile(dir, base string, m mergeIdentity) (map[string]int, error) {
	if m.sha != "" {
		return d.Git.ResolutionLinesByFile(dir, m.base, m.sha)
	}
	return d.Git.ChangedLinesByFile(dir, base)
}
