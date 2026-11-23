package flow

import (
	"fmt"
	"sort"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// splitPart is one half of a split review: the changed files it reads, sorted,
// and their changed lines.
type splitPart struct {
	paths []string
	lines int
}

// planSplit cuts the changed files into part A, the files that are not test
// files, and part B, the test files, using the project's tests globs. The
// paths of each part are sorted and its lines are their counts summed. noSplit
// names why no split helps; the parts are filled either way.
func planSplit(files map[string]int, testGlobs []string) (a, b splitPart, noSplit string) {
	if len(testGlobs) == 0 {
		noSplit = "test globs are off"
	}
	for path, lines := range files {
		if config.PathsMatch(testGlobs, []string{path}) {
			b.paths = append(b.paths, path)
			b.lines += lines
			continue
		}
		a.paths = append(a.paths, path)
		a.lines += lines
	}
	sort.Strings(a.paths)
	sort.Strings(b.paths)
	if noSplit != "" {
		return a, b, noSplit
	}
	switch {
	case len(b.paths) == 0:
		return a, b, "no changed file matches the test globs"
	case len(a.paths) == 0:
		return a, b, "every changed file matches the test globs"
	}
	return a, b, ""
}

// splitLine is the lane event line of a split review: the lane, the whole
// changed count that is over the lane's cap, and the two parts.
func splitLine(lane Lane, changed, laneCap int, a, b splitPart) string {
	return fmt.Sprintf("lane review %s split: %d changed lines over cap %d; A %d lines in %d files, B %d lines in %d files",
		laneName(lane.Harness, lane.Model), changed, laneCap, a.lines, len(a.paths), b.lines, len(b.paths))
}

// fitSplit picks the reviewer lane of a split review: the first lane, primary
// then alternatives, that is not in a not_during window, not provider-blocked,
// and whose cap covers the larger part. A cap of 0 covers any part. noSplit
// names why no lane does; ok is false then.
func fitSplit(primary Lane, alts []Lane, caps map[string]int, off func(model string, now time.Time) (string, bool), now time.Time, blocked map[string]laneBlock, a, b splitPart) (lane Lane, noSplit string, ok bool) {
	larger := max(a.lines, b.lines)
	free := false
	for _, l := range append([]Lane{primary}, alts...) {
		if _, isOff := laneWindow(l, off, now); isOff {
			continue
		}
		if _, isBlocked := blocked[laneID(l)]; isBlocked {
			continue
		}
		free = true
		if m := caps[l.Model]; m == 0 || m >= larger {
			return l, "", true
		}
	}
	if !free {
		return Lane{}, "no reviewer lane is free (off or blocked)", false
	}
	return Lane{}, fmt.Sprintf("the larger part has %d changed lines and no free lane's cap covers it", larger), false
}
