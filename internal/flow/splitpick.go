package flow

import (
	"context"
	"fmt"
	"time"
)

// splitPick cuts the diff into part A, the code files, and part B, the test
// files, and picks the first lane whose cap covers the larger part. The split
// lane line is recorded, and the request moves to the picked lane, so both
// parts then run there. noSplit names why no split helps.
func (t *taskState) splitPick(ctx context.Context, d Deps, changed int, caps map[string]int, off func(model string, now time.Time) (string, bool), now time.Time, blocks map[string]laneBlock) (split bool, noSplit string, err error) {
	files, err := d.Git.ChangedLinesByFile(t.dir, t.base)
	if err != nil {
		return false, fmt.Sprintf("count the changed lines per file: %v", err), nil
	}
	a, b, why := planSplit(files, t.p.TestFileGlobs())
	if why != "" {
		return false, why, nil
	}
	// The primary's block is read here too: fitSplit has to skip it, and the
	// alternatives' map from the cap pick is not ours to extend.
	primary, _, _, _ := d.laneBlocks(ctx, t.id, []Lane{t.req.Reviewer}, t.req.ReviewerNamed)
	merged := make(map[string]laneBlock, len(blocks)+len(primary))
	for id, block := range blocks {
		merged[id] = block
	}
	for id, block := range primary {
		merged[id] = block
	}
	lane, why, ok := fitSplit(t.req.Reviewer, t.req.ReviewerAlts, caps, off, now, merged, a, b)
	if !ok {
		return false, why, nil
	}
	note := t.noter(d)
	skip := func(b laneBlock) error { return note("lane", skipLine("review", b)) }
	if block, blocked := primary[laneID(t.req.Reviewer)]; blocked && laneID(lane) != laneID(t.req.Reviewer) {
		if err := skip(block); err != nil {
			return false, "", err
		}
	}
	if err := noteSkipsBetween(t.req.ReviewerAlts, -1, laneIndexOf(t.req.ReviewerAlts, lane), blocks, skip); err != nil {
		return false, "", err
	}
	line := fmt.Sprintf("lane review %s split: %d changed lines over cap %d; A %d lines in %d files, B %d lines in %d files",
		laneName(lane.Harness, lane.Model), changed, caps[lane.Model], a.lines, len(a.paths), b.lines, len(b.paths))
	if err := note("lane", line); err != nil {
		return false, "", err
	}
	if laneID(lane) != laneID(t.req.Reviewer) {
		t.req.Reviewer, t.req.ReviewerActor = lane, lane.Actor
	}
	t.split = &reviewSplit{a: a, b: b, larger: max(a.lines, b.lines)}
	return true, "", nil
}
