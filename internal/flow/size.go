package flow

import (
	"context"
	"fmt"
)

// sizePrefix opens the stop line of a ticket over its [size] cap.
const sizePrefix = "size: "

// sizeCheck counts the ticket's changed lines, code and tests, without the
// project's [size] exclude globs, and stops the task when the count is over
// the cap. A cap of 0 is off and reads nothing. A request that carries the
// decision letting the ticket go over the cap is not stopped, and one dispatch
// line records the decision.
func (t *taskState) sizeCheck(ctx context.Context, d Deps) error {
	limit := t.p.TicketLineCap()
	if limit == 0 {
		return nil
	}
	files, err := d.Git.ChangedLinesByFile(t.dir, t.base)
	if err != nil {
		return t.fail(ctx, d, sizePrefix+"the ticket's changed-line count failed: "+err.Error(), outside(err))
	}
	total := 0
	for path, lines := range files {
		if t.p.SizeExcluded(path) {
			continue
		}
		total += lines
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
		return t.fail(ctx, d, fmt.Sprintf("%s%d changed lines (code and tests) over the ticket cap %d; split the ticket by testable behaviour", sizePrefix, total, limit), nil)
	}
	return nil
}
