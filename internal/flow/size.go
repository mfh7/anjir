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
// line records the decision. A merge task counts the paths its merge resolves;
// the library's own count is <P1>..HEAD, so an upstream hunk inside a selected
// file counts too. Every other task counts every path the branch changed.
func (t *taskState) sizeCheck(ctx context.Context, d Deps) error {
	limit := t.p.TicketLineCap()
	if limit == 0 {
		return nil
	}
	files, err := d.measuredLinesByFile(t.dir, t.base, t.req.mergeIdentity())
	if err != nil {
		return t.fail(ctx, d, sizePrefix+"the ticket's changed-line count failed: "+err.Error(), outside(err))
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
		return t.fail(ctx, d, fmt.Sprintf("%s%d changed lines (code and tests) over the ticket cap %d: %d in test files, %d in other files; split the ticket by testable behaviour, or if it cannot be split, get a yes to a decision whose question starts with \"size: continue %s:\" and run anjir2 continue %s --size-ok D-n",
			sizePrefix, total, limit, testLines, total-testLines, t.id, t.id), nil)
	}
	return nil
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
