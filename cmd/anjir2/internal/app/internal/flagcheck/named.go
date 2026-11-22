package flagcheck

import (
	"path"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// Named checks that every path and test name the launch line's flags carry is
// also named in the brief's text outside that line: the flags should not name
// what the brief never explains. A path is named by its full value or by its
// base name at a path boundary; a test name as a whole word.
func Named(text []byte, l briefcheck.Launch) []briefcheck.Line {
	body := withoutLine(text, l.Line)
	var out []briefcheck.Line
	for _, p := range l.Scope {
		if !namedPath(body, p) {
			out = append(out, namedMiss("--scope", p))
		}
	}
	for _, p := range l.New {
		if !namedPath(body, p) {
			out = append(out, namedMiss("--new", p))
		}
	}
	for _, name := range l.RequiredTests {
		if !occurWord(body, name, wordBoundary) {
			out = append(out, namedMiss("--require-tests", name))
		}
	}
	return out
}

// namedMiss is the finding of one flag value the brief never names.
func namedMiss(flag, value string) briefcheck.Line {
	return briefcheck.Line{Tag: briefcheck.TagFail, Text: "launch: " + flag + " " + value +
		" is not named elsewhere in the brief"}
}

// withoutLine returns text without line n, 1-based, which is the launch line; a
// line number outside the text leaves it whole.
func withoutLine(text []byte, n int) string {
	lines := strings.Split(string(text), "\n")
	if n >= 1 && n <= len(lines) {
		lines = append(lines[:n-1], lines[n:]...)
	}
	return strings.Join(lines, "\n")
}

// namedPath reports whether p is named in body: as it stands, or by its base
// name standing at a path boundary. A base name counts because a brief often
// names the file, not the directory above it.
func namedPath(body, p string) bool {
	if strings.Contains(body, p) {
		return true
	}
	return occurWord(body, path.Base(p), pathBoundary)
}

// occurWord reports whether w occurs in s with every neighbour byte satisfying
// bound; the start and the end of s count as boundaries.
func occurWord(s, w string, bound func(byte) bool) bool {
	if w == "" {
		return false
	}
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		at := i + j
		before := at == 0 || bound(s[at-1])
		after := at+len(w) == len(s) || bound(s[at+len(w)])
		if before && after {
			return true
		}
		i = at + 1
	}
}

// wordBoundary reports whether c may sit next to a whole-word test name: a
// byte outside a name.
func wordBoundary(c byte) bool {
	return !wordByte(c)
}

// pathBoundary reports whether c may sit next to a base name: a byte outside a
// name that also ends a file name, so "app" does not count inside "app.go".
func pathBoundary(c byte) bool {
	return !wordByte(c) && c != '.' && c != '-'
}

// wordByte reports whether c may sit in a Go name: a letter, a digit or "_".
func wordByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
