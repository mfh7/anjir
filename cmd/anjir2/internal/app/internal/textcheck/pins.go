// Package textcheck checks the texts a brief quotes: the old texts of its Pins
// sections against the repository's test files, and the acceptance diff form
// against the base branch. It reads no command and writes nothing.
package textcheck

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/flagcheck"
)

// maxPins is the most quoted texts the pins check reads; a longer section is
// cut there with one warning.
const maxPins = 60

// Repo is what the pins check needs from the repository: the whole-word search
// for a name, the fixed-string search for a text, and the test-file rule. It
// takes and returns repository-relative paths.
type Repo struct {
	Grep      func(name string) ([]string, error)
	GrepFixed func(text string) ([]string, error)
	IsTest    func(path string) bool
}

// Pins checks every text quoted in the brief's Pins sections against the
// repository's test files, in the order the texts appear. A text held by a test
// file inside --scope passes; one held only by files the brief does not name
// outside it is one finding; one no test file holds is a pass, since a pin only
// records an old text. A brief with no Pins section gets one warning.
func Pins(text []byte, l briefcheck.Launch, r Repo) []briefcheck.Line {
	sections, found := pinsSections(text, l.Line)
	if !found {
		return []briefcheck.Line{{Tag: briefcheck.TagWarn,
			Text: `pins: no "## Pins" section: old texts not checked`}}
	}
	texts := pinTexts(sections)
	if len(texts) == 0 {
		return []briefcheck.Line{{Tag: briefcheck.TagSkip,
			Text: `pins: the "## Pins" section quotes no text`}}
	}
	var out []briefcheck.Line
	if len(texts) > maxPins {
		out = append(out, briefcheck.Line{Tag: briefcheck.TagWarn, Text: fmt.Sprintf(
			"pins: %d texts in the Pins section; only the first %d are checked", len(texts), maxPins)})
		texts = texts[:maxPins]
	}
	body := flagcheck.WithoutLine(text, l.Line)
	for _, t := range texts {
		out = append(out, pinLine(t, body, l, r))
	}
	return out
}

// pinsSections returns the blocks whose heading starts with "## Pins", and
// whether the brief holds one at all.
func pinsSections(text []byte, launchLine int) (out []string, found bool) {
	for _, b := range blocks(text, launchLine) {
		if strings.HasPrefix(b.heading, "## Pins") {
			out = append(out, b.read)
			found = true
		}
	}
	return out, found
}

// pinTexts returns the quoted texts of the Pins sections: their backticked and
// double-quoted spans, each once and in order, with the spans under 3 bytes
// skipped.
func pinTexts(sections []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range sections {
		for _, span := range spansOf(s, true) {
			if len(span) < 3 || seen[span] {
				continue
			}
			seen[span] = true
			out = append(out, span)
		}
	}
	return out
}

// pinLine is the one check of one quoted text: the search, then the test files
// it hit.
func pinLine(text, body string, l briefcheck.Launch, r Repo) briefcheck.Line {
	files, err := search(text, r)
	if err != nil {
		return briefcheck.Line{Tag: briefcheck.TagFail, Text: "pins: grep failed: " + err.Error()}
	}
	var tests []string
	for _, f := range files {
		if r.IsTest(f) {
			tests = append(tests, f)
		}
	}
	if len(tests) == 0 {
		return briefcheck.Line{Tag: briefcheck.TagOK,
			Text: fmt.Sprintf("pins: %q is in no test file", text)}
	}
	var outside []string
	named := false
	for _, f := range tests {
		if flagcheck.ScopeHolds(l.Scope, f) {
			continue
		}
		if flagcheck.NamedPath(body, f) {
			named = true
			continue
		}
		outside = append(outside, f)
	}
	if len(outside) > 0 {
		s := fmt.Sprintf("pins: %q is in %s", text, outside[0])
		if rest := len(outside) - 1; rest > 0 {
			s += fmt.Sprintf(", +%d", rest)
		}
		return briefcheck.Line{Tag: briefcheck.TagFail,
			Text: s + ", outside --scope and not named in the brief"}
	}
	s := fmt.Sprintf("pins: %q in %s", text, tests[0])
	if rest := len(tests) - 1; rest > 0 {
		s += fmt.Sprintf(", +%d", rest)
	}
	if named {
		s += " (named)"
	}
	return briefcheck.Line{Tag: briefcheck.TagOK, Text: s}
}

// search reads a quoted text the way its shape asks: a name of letters, digits
// and "_" is searched as a whole word, every other text as a fixed string.
func search(text string, r Repo) ([]string, error) {
	if isName(text) {
		return r.Grep(text)
	}
	return r.GrepFixed(text)
}

// isName reports whether s is one identifier: letters, digits and "_".
func isName(s string) bool {
	for i := 0; i < len(s); i++ {
		if !wordByte(s[i]) {
			return false
		}
	}
	return s != ""
}

// wordByte reports whether c may sit in a name: a letter, a digit or "_".
func wordByte(c byte) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// block is one section of a brief: the "## " heading that opens it, and the
// lines under it joined into one line. The heading itself is not read.
type block struct {
	heading string
	read    string
}

// blocks splits text at each line that starts with "## ": the heading opens
// the next block and is not read. Inside a block the launch line and every
// fenced line are dropped, and the other lines are joined with one space each,
// their leading spaces and tabs removed. The lines before the first heading are
// the brief's opening block; it has no heading, so it is no Pins section.
func blocks(text []byte, launchLine int) []block {
	var out []block
	cur := block{}
	for i, line := range strings.Split(string(text), "\n") {
		if strings.HasPrefix(line, "## ") {
			out = append(out, cur)
			cur = block{heading: line}
			continue
		}
		if i+1 == launchLine {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		part := strings.TrimLeft(line, " \t")
		if cur.read == "" {
			cur.read = part
			continue
		}
		cur.read += " " + part
	}
	return append(out, cur)
}

// Spans returns the backtick spans of the brief outside fences and the launch
// line, block by block, as the diff form check reads them.
func Spans(text []byte, launchLine int) []string {
	var out []string
	for _, b := range blocks(text, launchLine) {
		out = append(out, spansOf(b.read, false)...)
	}
	return out
}

// spansOf reads the quoted spans of a joined block, left to right: a backtick
// opens a span that ends at the next backtick, and outside a backtick span a
// double quote opens one that ends at the next double quote when doubleQuotes
// is set. A span does not nest: a quote inside a backtick span belongs to it.
// An opener with no closer ends the scan.
func spansOf(s string, doubleQuotes bool) []string {
	var out []string
	for i := 0; i < len(s); {
		var closer byte
		switch {
		case s[i] == '`':
			closer = '`'
		case s[i] == '"' && doubleQuotes:
			closer = '"'
		default:
			i++
			continue
		}
		j := strings.IndexByte(s[i+1:], closer)
		if j < 0 {
			return out
		}
		out = append(out, s[i+1:i+1+j])
		i += j + 2
	}
	return out
}
