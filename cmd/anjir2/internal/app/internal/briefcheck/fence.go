package briefcheck

import (
	"strings"
	"unicode"
)

// fence tracks a fenced code block while a scan walks the lines of a brief.
// A block opened with a diff or patch info string closes only on a diff close:
// a line of three or more backticks at column 0 with nothing after it but
// spaces, tabs or a CR. Every other block closes on any line whose
// whitespace-stripped form starts with three backticks, and opens the same way.
type fence struct {
	open bool
	diff bool
}

// step reads one line and reports whether the line is a fence line: the opener
// or the closer of the block. While a diff or patch block is open, every line
// that is not a diff close stays content, including an indented close and a
// column-0 line with three backticks and a suffix.
func (f *fence) step(line string) bool {
	if f.open {
		if f.diff {
			if !isDiffClose(line) {
				return false
			}
		} else if !hasFencePrefix(line) {
			return false
		}
		f.open = false
		f.diff = false
		return true
	}
	if !hasFencePrefix(line) {
		return false
	}
	f.open = true
	f.diff = isDiffFence(line)
	return true
}

// hasFencePrefix reports whether line's whitespace-stripped form starts with
// three backticks.
func hasFencePrefix(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}

// isDiffClose reports whether line closes a diff or patch block: after a
// trailing CR, spaces and tabs are trimmed, it starts at column 0 and is three
// or more backticks and nothing else.
func isDiffClose(line string) bool {
	s := strings.TrimRight(line, " \t\r")
	if !strings.HasPrefix(s, "```") {
		return false
	}
	return strings.Trim(s, "`") == ""
}

// isDiffFence reports whether a fence line names a diff or patch block, whose
// body is not a command.
func isDiffFence(line string) bool {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "```"))
	if i := strings.IndexFunc(rest, unicode.IsSpace); i >= 0 {
		rest = rest[:i]
	}
	return rest == "diff" || rest == "patch"
}
