package briefcheck

import "strings"

// DiffBlock returns the body of the brief's first fenced block that opens with
// a line of exactly "```diff", up to the next line of exactly "```", each line
// ending in a newline. A brief with no such block, or with one that is never
// closed, has none.
func DiffBlock(text []byte) (string, bool) {
	var b strings.Builder
	in := false
	for _, line := range strings.Split(string(text), "\n") {
		switch {
		case !in && line == "```diff":
			in = true
		case in && line == "```":
			return b.String(), true
		case in:
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return "", false
}
