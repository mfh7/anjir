package briefcheck

import "strings"

const requiredTestsHeading = "## Required tests"

// sectionLines returns the lines after the first heading line named heading,
// through the line before the next `## ` heading outside fenced blocks. A
// trailing \r is dropped, a heading inside a fenced block does not open or end
// a section, and a repeated heading uses its first occurrence, as checkContract
// reads them. The bool reports whether the heading was found.
func sectionLines(lines []string, heading string) ([]string, bool) {
	inFence := false
	start := -1
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if isFence(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if line == heading {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, false
	}
	var out []string
	inFence = false
	for _, raw := range lines[start+1:] {
		line := strings.TrimSuffix(raw, "\r")
		if isFence(line) {
			inFence = !inFence
			out = append(out, line)
			continue
		}
		if !inFence && strings.HasPrefix(line, "## ") {
			break
		}
		out = append(out, line)
	}
	return out, true
}

// NewTests returns the names the Required tests section declares new: one per
// bullet line that reads "- " + name + spaces + "(new)" or "(new,". Lines
// inside fenced blocks declare nothing.
func NewTests(text []byte) map[string]bool {
	out := make(map[string]bool)
	lines, ok := sectionLines(splitLines(text), requiredTestsHeading)
	if !ok {
		return out
	}
	inFence := false
	for _, line := range lines {
		if isFence(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if name, ok := newDeclaration(line); ok {
			out[name] = true
		}
	}
	return out
}

// newDeclaration returns the name line declares new, if the line is a bullet
// of the form "- " + name + one or more spaces + "(new)" or "(new,".
func newDeclaration(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "- ") {
		return "", false
	}
	s = s[2:]
	end := 0
	for end < len(s) && nameByte(s[end]) {
		end++
	}
	if end == 0 {
		return "", false
	}
	first := s[0]
	if !(first == '_' || first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z') {
		return "", false
	}
	after := s[end:]
	trimmed := strings.TrimLeft(after, " ")
	if len(trimmed) == len(after) {
		return "", false
	}
	if !strings.HasPrefix(trimmed, "(new)") && !strings.HasPrefix(trimmed, "(new,") {
		return "", false
	}
	return s[:end], true
}
