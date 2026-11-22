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
// label and the counts of running, applying, ready, open-decision and landed
// tasks. n counts the NEEDS YOU items, the seat waits and the open decisions. A
// working task whose "land" stage is active is applying, every other working
// task is running.
func countStrip(s board.Snapshot, width int) []part {
	working := groupItems(s, board.GroupWorking)
	ready := groupItems(s, board.GroupReady)
	running, applying := 0, 0
	for _, it := range working {
		if landActive(it) {
			applying++
			continue
		}
		running++
	}
	label, labelSGR := " NOTHING OPEN ", stripIdle
	if n := needsCount(s); n > 0 {
		label, labelSGR = fmt.Sprintf(" NEEDS YOU %d ", n), stripNeeds
	} else if len(working) > 0 || len(ready) > 0 {
		label, labelSGR = " NEEDS YOU 0 ", dim
	}
	items := []part{
		{fmt.Sprintf("▸ %d running", running), countSGR(running, stripRun)},
	}
	if applying > 0 {
		items = append(items, part{fmt.Sprintf("↻ %d applying", applying), stripRun})
	}
	items = append(items,
		part{fmt.Sprintf("◆ %d ready", len(ready)), countSGR(len(ready), stripReady)},
		part{decisionItem(len(s.Questions)), countSGR(len(s.Questions), stripDecide)},
	)
	if s.LandedToday > 0 {
		items = append(items, part{fmt.Sprintf("✓ %d landed today", s.LandedToday), green})
	}
	parts := []part{{label, labelSGR}}
	w := partsWidth(parts)
	for _, it := range items {
		n := 3 + partsWidth([]part{it})
		if w+n > width {
			break
		}
		w += n
		parts = append(parts, part{"   ", ""}, it)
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
