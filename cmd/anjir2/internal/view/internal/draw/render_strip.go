package draw

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The count strip is the row under the head rows of a wide frame, where a
// narrow frame draws the seat strip: " NEEDS YOU <n> " in reverse red while n
// rows wait for the user, " NEEDS YOU 0 " dim while tasks run, " NOTHING OPEN "
// in reverse green otherwise. Every count follows the label after three blanks;
// the label never goes, and whole counts drop from the right end.
const (
	stripNeeds  = "\x1b[1;7;31m" // reverse red: the label while something waits
	stripIdle   = "\x1b[1;7;32m" // reverse green: " NOTHING OPEN "
	stripRun    = "\x1b[1;36m"   // bold cyan: running and applying
	stripReady  = "\x1b[1;33m"   // bold yellow: ready
	stripDecide = "\x1b[1;31m"   // bold red: open decisions
)

// countStrip is the strip of a wide frame as parts, cut to width cells: the
// label and the counts of running, applying, ready, open-decision, odd-output
// and landed tasks. The label counts the NEEDS YOU items, the seat waits and the
// open decisions. A working task whose "land" stage is active is applying, every
// other working task is running.
func countStrip(s board.Snapshot, width int) []part {
	return countStripParts(s, "landed today", width, func(c stripCount) bool {
		return !c.optional || c.n > 0
	})
}

// stripCount is one count of the count strip: the number it shows and that
// number as a part, with the style its count gets. optional marks a count the
// wide strip draws only when it is not zero; the narrow strip leaves every
// count at zero out.
type stripCount struct {
	n        int
	part     part
	optional bool
}

// stripCounts are the count strip's counts in screen order: running, applying,
// ready, open decisions, odd output and landed tasks. A working task whose
// "land" stage is active is applying, a routed stop is neither, and every other
// working task is running. odd is the number of ◎ rows the heads-up box draws,
// counted by the same rule as headsUpBox: the open tasks with an odd mark plus
// the seat odd rows. landed is how the landed count names itself after its
// number: "landed today" in a wide strip, "today" in a narrow one.
func stripCounts(s board.Snapshot, landed string) []stripCount {
	working := groupItems(s, board.GroupWorking)
	ready := groupItems(s, board.GroupReady)
	running, applying := 0, 0
	for _, it := range working {
		if routedStop(it) {
			continue
		}
		if landActive(it) {
			applying++
			continue
		}
		running++
	}
	odd := oddCount(s)
	return []stripCount{
		{running, part{fmt.Sprintf("▸ %d running", running), countSGR(running, stripRun)}, false},
		{applying, part{fmt.Sprintf("↻ %d applying", applying), stripRun}, true},
		{len(ready), part{fmt.Sprintf("◆ %d ready", len(ready)), countSGR(len(ready), stripReady)}, false},
		{len(s.Questions), part{decisionItem(len(s.Questions)), countSGR(len(s.Questions), stripDecide)}, false},
		{odd, part{fmt.Sprintf("◎ %d odd output", odd), countSGR(odd, ticketYellow)}, false},
		{s.LandedToday, part{fmt.Sprintf("✓ %d %s", s.LandedToday, landed), green}, true},
	}
}

// oddCount is the number of ◎ rows the heads-up box draws: the open tasks with
// an odd mark, plus the seat odd rows. An idle board draws no task odd row, as
// headsUpBox skips them there, so the count and the box always agree.
func oddCount(s board.Snapshot) int {
	n := len(s.SeatOdd)
	if tasks, idle := taskItems(s); !idle {
		for _, it := range tasks {
			if it.Odd.Kind != "" {
				n++
			}
		}
	}
	return n
}

// stripLabel is the strip's label: " NEEDS YOU <n> " in reverse red while n
// rows wait for the user, " NEEDS YOU 0 " dim while tasks run or wait to land,
// " NOTHING OPEN " in reverse green otherwise.
func stripLabel(s board.Snapshot) part {
	if n := needsCount(s); n > 0 {
		return part{fmt.Sprintf(" NEEDS YOU %d ", n), stripNeeds}
	}
	if len(groupItems(s, board.GroupWorking)) > 0 || len(groupItems(s, board.GroupReady)) > 0 {
		return part{" NEEDS YOU 0 ", dim}
	}
	return part{" NOTHING OPEN ", stripIdle}
}

// countStripParts is a strip as parts, cut to width cells: the label, then the
// counts keep accepts, three blanks apart. The label never goes, and whole
// counts drop from the right end.
func countStripParts(s board.Snapshot, landed string, width int, keep func(stripCount) bool) []part {
	parts := []part{stripLabel(s)}
	w := partsWidth(parts)
	for _, c := range stripCounts(s, landed) {
		if !keep(c) {
			continue
		}
		n := 3 + partsWidth([]part{c.part})
		if w+n > width {
			break
		}
		w += n
		parts = append(parts, part{"   ", ""}, c.part)
	}
	return parts
}

// needsCount is the number of rows that wait for the user: the NEEDS YOU items,
// the seat waits and the open decisions.
func needsCount(s board.Snapshot) int {
	n := len(s.Questions)
	for _, g := range s.Groups {
		if g.Name == board.GroupNeeds {
			n += len(g.Items) + len(g.Waits)
		}
	}
	return n
}

// groupItems is the items of the named group; nil when the board has no such
// group.
func groupItems(s board.Snapshot, name string) []board.Item {
	for _, g := range s.Groups {
		if g.Name == name {
			return g.Items
		}
	}
	return nil
}

// landActive reports whether the task's "land" stage is active, so that its
// apply is running.
func landActive(it board.Item) bool {
	for _, st := range it.Stages {
		if st.Name == "land" {
			return st.State == board.StateActive
		}
	}
	return false
}

// decisionItem is the open-decision count: one line per decision, plural when
// the count is not one.
func decisionItem(q int) string {
	text := fmt.Sprintf("? %d open decision", q)
	if q != 1 {
		text += "s"
	}
	return text
}

// countSGR is the style of one count: its colour while the count is not zero,
// dim when it is.
func countSGR(n int, sgr string) string {
	if n == 0 {
		return dim
	}
	return sgr
}
