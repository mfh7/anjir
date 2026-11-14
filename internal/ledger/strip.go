package ledger

import "strings"

// StripMarkers removes the bookkeeping markers a watchdog row carries:
// " [run:<id>]", " [fp:<hex>]" and " [dry-run]". It leaves every other byte of
// the line alone, so a report or a summary can print the line a person wrote.
// It lives here, next to the rows that carry the markers, so every reader of a
// stored row (the summary, the report, the watchdog itself) strips them with
// this one implementation.
func StripMarkers(line string) string {
	var b strings.Builder
	rest := line
	for {
		i := strings.Index(rest, " [")
		if i < 0 {
			b.WriteString(rest)
			return b.String()
		}
		start := i + len(" [")
		if _, n, ok := markerAt(rest[start:]); ok {
			b.WriteString(rest[:i])
			rest = rest[start+n:]
			continue
		}
		b.WriteString(rest[:start])
		rest = rest[start:]
	}
}

// markerAt reports whether s starts with the body of a marker (the text after
// " [") and returns the marker and its length. A marker ends at ']'.
func markerAt(s string) (string, int, bool) {
	for _, prefix := range []string{"dry-run]", "run:", "fp:"} {
		if !strings.HasPrefix(s, prefix) {
			continue
		}
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return "", 0, false
		}
		return s[:end+1], end + 1, true
	}
	return "", 0, false
}
