package flow

import "fmt"

// untriedLanes returns the alternatives, in order, whose lane is not one of
// tried.
func untriedLanes(alts, tried []Lane) []Lane {
	var out []Lane
	for _, alt := range alts {
		seen := false
		for _, t := range tried {
			seen = seen || laneID(t) == laneID(alt)
		}
		if !seen {
			out = append(out, alt)
		}
	}
	return out
}

// switchSplit plans a split review at a lane switch whose untried lanes are all
// over the cap: part A, the code files, and part B, the test files, go to the
// first untried lane outside a not_during window whose cap covers the larger
// part, as the stage-start pick does. A split is weighed only when the round
// has caps, no split is planned yet, no over-cap waiver is in force and one
// untried lane is free; otherwise it reads nothing and reports no split, so the
// caller keeps today's stop text. noSplit names why no split helps.
func (d Deps) switchSplit(s reviewStep, exclude []Lane) (lane Lane, split *reviewSplit, line, noSplit string, ok bool) {
	if len(s.caps) == 0 || s.split != nil || s.req.ReviewerOverCap != "" {
		return Lane{}, nil, "", "", false
	}
	now := d.clock()
	var rest []Lane
	for _, l := range untriedLanes(s.req.ReviewerAlts, exclude) {
		if _, off := laneWindow(l, s.off, now); off {
			continue
		}
		rest = append(rest, l)
	}
	if len(rest) == 0 {
		return Lane{}, nil, "", "", false
	}
	files, err := d.Git.ChangedLinesByFile(s.dir, s.base)
	if err != nil {
		return Lane{}, nil, "", fmt.Sprintf("count the changed lines per file: %v", err), false
	}
	a, b, why := planSplit(files, s.testGlobs)
	if why != "" {
		return Lane{}, nil, "", why, false
	}
	lane, why, ok = fitSplit(rest[0], rest[1:], s.caps, s.off, now, nil, a, b)
	if !ok {
		return Lane{}, nil, "", why, false
	}
	// The per-file counts sum to the whole diff's count, so the split line
	// reads no second ChangedLines.
	line = splitLine(lane, a.lines+b.lines, s.caps[lane.Model], a, b)
	return lane, &reviewSplit{a: a, b: b, larger: max(a.lines, b.lines)}, line, "", true
}

// noSplitPart is the no-split reason as a stop line part; "" when no split was
// weighed.
func noSplitPart(why string) string {
	if why == "" {
		return ""
	}
	return "; no split: " + why
}
