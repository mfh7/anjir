package draw

import (
	"fmt"
	"strings"
)

// footerGap is the fewest blanks between two key hints of the wide footer and
// between the hints and the tag.
const footerGap = 3

// footerKeyItems are the key hints of the wide footer, in the mockup's order:
// the list's keys, the landed history and the way back.
var footerKeyItems = []string{"↑↓ select", "enter details", "h history", "esc back", "q quit"}

// footerParts is the last row of a wide frame, in dim: the key hints on the
// left, then the board's tag ending at the frame's last drawn cell. A line too
// short for both drops the key hints whole from the right end; the tag stays.
// The parts are at most LineWidth(width) cells, so the line never wraps.
func footerParts(v View, width, height int) []part {
	cw := LineWidth(width)
	tag := []part{{footerTag(v.Pane, width, height), dim}}
	n := len(footerKeyItems)
	for n > 0 && footerHintsWidth(n)+footerGap+partsWidth(tag) > cw {
		n--
	}
	parts := make([]part, 0, n+2)
	if n > 0 {
		parts = append(parts, part{footerHints(n), dim})
	}
	parts = append(parts, part{strings.Repeat(" ", max(cw-footerHintsWidth(n)-partsWidth(tag), 0)), ""})
	return append(parts, tag...)
}

// footerHints is the first n key hints, after one blank, three blanks apart.
func footerHints(n int) string {
	return " " + strings.Join(footerKeyItems[:n], strings.Repeat(" ", footerGap))
}

// footerHintsWidth is the width of footerHints(n) in cells.
func footerHintsWidth(n int) int {
	if n == 0 {
		return 0
	}
	return Cells(footerHints(n))
}

// footerTag is the board's tag: the pane, the frame's width and its height.
// A frame with no pane names the size alone.
func footerTag(pane string, width, height int) string {
	if pane == "" {
		return fmt.Sprintf("board %d×%d", width, height)
	}
	return fmt.Sprintf("board %s · %d×%d", pane, width, height)
}
