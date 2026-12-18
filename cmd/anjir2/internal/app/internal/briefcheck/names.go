package briefcheck

import (
	"strings"
	"unicode"
)

const (
	requiredTestsHeading = "## Required tests"
	acceptanceHeading    = "## Acceptance"
)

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

// AcceptanceNames returns the test-like names in the Acceptance section's
// backtick spans and command fences, in brief order and once each. A fence
// whose info string is diff or patch is skipped. Names required lists are
// skipped too, so the acceptance check does not search them twice.
func AcceptanceNames(text []byte, required []string) []string {
	lines := splitLines(text)
	section, ok := sectionLines(lines, acceptanceHeading)
	if !ok {
		return nil
	}
	skip := make(map[string]bool, len(required))
	for _, name := range required {
		skip[name] = true
	}
	seen := make(map[string]bool)
	var out []string
	add := func(name string) {
		if skip[name] || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	inFence := false
	skipFence := false
	for _, line := range section {
		if isFence(line) {
			if !inFence {
				inFence = true
				skipFence = isDiffFence(line)
			} else {
				inFence = false
				skipFence = false
			}
			continue
		}
		if inFence {
			if !skipFence {
				addNamesFrom(line, add)
			}
			continue
		}
		for _, span := range backtickSpans(line) {
			addNamesFrom(span, add)
		}
	}
	return out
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

// backtickSpans returns the contents of the backtick spans of one line.
func backtickSpans(line string) []string {
	var out []string
	for {
		i := strings.IndexByte(line, '`')
		if i < 0 {
			return out
		}
		rest := line[i+1:]
		j := strings.IndexByte(rest, '`')
		if j < 0 {
			return out
		}
		out = append(out, rest[:j])
		line = rest[j+1:]
	}
}

// addNamesFrom splits s into words on whitespace and quotes, drops any word
// holding a slash or a dot, and adds the name pieces of the rest.
func addNamesFrom(s string, add func(string)) {
	for _, word := range strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == '\'' || r == '"'
	}) {
		if strings.ContainsAny(word, "/.") {
			continue
		}
		for _, piece := range wordRuns(word) {
			if isFilterName(piece) {
				add(piece)
			}
		}
	}
}

// isFilterName reports whether p looks like a test filter name: it starts with
// a letter or "_", holds a lowercase letter, and holds an uppercase letter or
// "_" after its first byte.
func isFilterName(p string) bool {
	if p == "" {
		return false
	}
	first := p[0]
	if !(first == '_' || first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z') {
		return false
	}
	lower, marker := false, false
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c >= 'a' && c <= 'z' {
			lower = true
		}
		if i > 0 && (c == '_' || c >= 'A' && c <= 'Z') {
			marker = true
		}
	}
	return lower && marker
}

// wordRuns returns the maximal runs of name bytes in s, where a name byte is a
// letter, a digit or "_".
func wordRuns(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		ok := i < len(s) && nameByte(s[i])
		switch {
		case ok && start < 0:
			start = i
		case !ok && start >= 0:
			out = append(out, s[start:i])
			start = -1
		}
	}
	return out
}
