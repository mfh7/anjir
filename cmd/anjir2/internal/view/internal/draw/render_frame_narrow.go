package draw

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The narrow frame of the approved mockup's Narrow and BusyNarrow frames: a
// two-line header, the count strip in its narrow form and a footer of three
// hints. The header's first line is the wide left group and the clock, its
// second the test, the watchdog and the disk. The strip leaves every count at
// zero out and names the landed count "today", and the footer leaves the wide
// "esc back" out and tags the frame with its size alone.

// narrowGap is the number of blanks between two items of a narrow line.
const narrowGap = 2

// narrowHeaderRows are the two header lines of a narrow frame.
func narrowHeaderRows(s board.Snapshot, width int, now time.Time) []row {
	return []row{
		{parts: narrowHeaderLine1(s, width, now)},
		{parts: narrowHeaderLine2(s, width, now)},
	}
}

// narrowHeaderLine1 is the first header line of a narrow frame: the wide left
// group with its state facts, three blanks and the clock, ending at the pane's
// last cell. A line too short for the whole left group, the gap and the clock
// gives up the state facts and then cuts the left group with "…", as the wide
// header does.
func narrowHeaderLine1(s board.Snapshot, width int, now time.Time) []part {
	clock := []part{{clockText(now), dim}}
	rightWidth := partsWidth(clock)
	left := wideLeftFit(s, max(width-wideGap-rightWidth, 0))
	leftWidth := partsWidth(left)
	parts := append(left, part{strings.Repeat(" ", max(width-leftWidth-rightWidth, 0)), ""})
	return append(parts, clock...)
}

// narrowHeaderLine2 is the second header line of a narrow frame: the last test,
// the watchdog and the disk, two blanks apart. A line too short drops whole
// items from the left end, the test first, then the watchdog, then the disk.
// While the watchdog is off the red marker stays and the drop is the test first,
// then the disk. The line keeps one cell short of the pane, like every narrow
// row but the first.
func narrowHeaderLine2(s board.Snapshot, width int, now time.Time) []part {
	var items [][]part
	if item := narrowTestItem(s.Header.Test); item != nil {
		items = append(items, item)
	}
	watchdog := len(items)
	items = append(items, wideWatchdogItem(s.WatchdogState, now))
	if item := narrowDiskItem(s.Header); item != nil {
		items = append(items, item)
	}
	limit := LineWidth(width)
	groups := headerSuffixes(items)
	if !s.WatchdogState.LockHeld {
		groups = narrowOffGroups(items, watchdog)
	}
	for _, group := range groups {
		parts := joinItems(group, narrowGap)
		if partsWidth(parts) <= limit {
			return parts
		}
	}
	return nil
}

// narrowOffGroups is the second header line's item candidates while the
// watchdog is off, widest first: all items, then without the test, then the
// marker alone. The test goes before the disk, and the red marker stays.
func narrowOffGroups(items [][]part, watchdog int) [][][]part {
	groups := [][][]part{items}
	if watchdog > 0 {
		groups = append(groups, items[watchdog:])
	}
	return append(groups, items[watchdog:watchdog+1])
}

// narrowTestItem is "✓ tests pass" or "✗ tests fail" in one colour, or nil when
// no task has landed.
func narrowTestItem(result string) []part {
	switch result {
	case board.TestPass:
		return []part{{"✓ tests pass", green}}
	case board.TestFail:
		return []part{{"✗ tests fail", red}}
	}
	return nil
}

// narrowDiskItem is the free space of a narrow header: the wide item without
// the word "free", which the narrow line has no room for, in the same colour.
func narrowDiskItem(h board.Header) []part {
	parts := wideDiskItem(h)
	if parts == nil {
		return nil
	}
	last := len(parts) - 1
	parts[last].text = strings.TrimSuffix(parts[last].text, " free")
	return parts
}

// joinItems joins groups of parts with gap blanks between them.
func joinItems(groups [][]part, gap int) []part {
	var parts []part
	for i, g := range groups {
		if i > 0 {
			parts = append(parts, part{strings.Repeat(" ", gap), ""})
		}
		parts = append(parts, g...)
	}
	return parts
}

// narrowStripParts is the count strip of a narrow frame as parts, cut to width
// cells: the label and the counts, with every count at zero left out and the
// landed count named "✓ <n> today". Whole counts drop from the right end, as in
// the wide strip.
func narrowStripParts(s board.Snapshot, width int) []part {
	return countStripParts(s, "today", width, func(c stripCount) bool { return c.n > 0 })
}

// narrowFooterItems are the key hints of the narrow footer: the list's keys and
// the way out, without the wide "esc back".
var narrowFooterItems = []string{"↑↓ select", "enter details", "q quit"}

// narrowFooterParts is the last row of a narrow frame, in dim: the key hints on
// the left, then the frame's size ending at LineWidth(width). A line too short
// for both drops whole hints from the right end; the size stays. The parts are
// at most LineWidth(width) cells once the size itself fits, so the line never
// wraps.
func narrowFooterParts(width, height int) []part {
	cw := LineWidth(width)
	tag := []part{{fmt.Sprintf("%d×%d", width, height), dim}}
	n := len(narrowFooterItems)
	for n > 0 && narrowHintsWidth(n)+narrowGap+partsWidth(tag) > cw {
		n--
	}
	parts := make([]part, 0, n+2)
	if n > 0 {
		parts = append(parts, part{narrowHints(n), dim})
	}
	parts = append(parts, part{strings.Repeat(" ", max(cw-narrowHintsWidth(n)-partsWidth(tag), 0)), ""})
	return append(parts, tag...)
}

// narrowHints is the first n key hints of the narrow footer, after one blank,
// two blanks apart.
func narrowHints(n int) string {
	return " " + strings.Join(narrowFooterItems[:n], strings.Repeat(" ", narrowGap))
}

// narrowHintsWidth is the width of narrowHints(n) in cells.
func narrowHintsWidth(n int) int {
	if n == 0 {
		return 0
	}
	return Cells(narrowHints(n))
}
