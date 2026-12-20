package inputline

import "strings"

// Plain returns the visible text of a screen read with
// `herdr pane read --format ansi`: every line's escape sequences removed with
// the package's own screenCells walk, so a tab becomes a space and the other
// control characters are dropped, lines kept in order and joined with "\n".
// An unterminated escape consumes the rest of its line, as in State. Empty
// input gives "".
func Plain(screen string) string {
	lines := strings.Split(screen, "\n")
	var b strings.Builder
	for i, line := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, c := range screenCells(line) {
			b.WriteRune(c.r)
		}
	}
	return b.String()
}
