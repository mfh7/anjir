package draw

import "strings"

// cellWidth is the number of terminal cells a rune takes. The five emoji of the
// header take two (📦 🏷 🌿 🐕 💾); the variation selector U+FE0F adds none, it
// only makes a terminal draw 🏷 two cells wide; every other rune is one cell.
func cellWidth(r rune) int {
	switch r {
	case '📦', '🏷', '🌿', '🐕', '💾':
		return 2
	case '️':
		return 0
	}
	return 1
}

// Cells is the width of s in terminal cells.
func Cells(s string) int {
	n := 0
	for _, r := range s {
		n += cellWidth(r)
	}
	return n
}

// cutCells keeps the longest prefix of s that is at most n cells wide. A wide
// rune that does not fit is left out whole, with its variation selector.
func cutCells(s string, n int) string {
	var b strings.Builder
	used := 0
	for _, r := range s {
		w := cellWidth(r)
		if used+w > n {
			break
		}
		used += w
		b.WriteRune(r)
	}
	return b.String()
}

// LineWidth is the width a frame line is cut to: one cell less than the pane,
// so no line fills the last column (a full last column leaves the cursor in the
// pending-wrap state, where the erase at the end of the line would wipe the
// last cell). A pane of width 1 or less keeps one cell.
func LineWidth(width int) int {
	return max(width-1, 1)
}
