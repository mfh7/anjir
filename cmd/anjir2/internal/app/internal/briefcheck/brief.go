// Package briefcheck checks a brief before its launch: the mechanical part of
// the brief review, run by `anjir2 brief check`. It reads the brief's text and
// the repository; it runs no command the brief names and writes nothing.
package briefcheck

import (
	"fmt"
	"strings"
)

// goalHeading is the first heading of the contract and the heading that marks
// a brief of the current format.
const goalHeading = "## Goal"

// oldQuestionsHeading is the heading of the earlier brief format. A brief
// already OK'd under it keeps its gates.
const oldQuestionsHeading = "## Brief questions"

// contractHeadings are the five headings a brief must hold, each with text,
// in the order their findings are reported.
var contractHeadings = []string{
	goalHeading,
	"## Behaviour and boundaries",
	"## Scope",
	"## Required tests",
	"## Acceptance",
}

// proseTarget is the most prose lines a brief may hold before the prose check
// warns.
const proseTarget = 40

// Check runs the mechanical checks of a brief and returns the report, the
// launch the brief's one `anjir2 run` line names, and ok: ok is true only when
// that line was read whole and its flags parsed, so the checks that read the
// repository have a line to work with. Those checks run in the app layer, after
// this one. The lines come in a fixed order: contract, prose, launch, tmp,
// scope, tests, pins, acceptance.
func Check(text []byte, parse Parser) (Report, Launch, bool) {
	lines := splitLines(text)
	rep := Report{SHA: sum(text)}
	rep.Lines = append(rep.Lines, checkContract(lines)...)
	rep.Lines = append(rep.Lines, checkProse(lines)...)
	read, l, ok := readLaunch(lines, parse)
	rep.Lines = append(rep.Lines, read...)
	rep.Lines = append(rep.Lines, TmpLines(lines)...)
	return rep, l, ok
}

// splitLines splits a brief on newlines. Every line is kept whole: a long line
// is one line, never cut at a length.
func splitLines(text []byte) []string {
	return strings.Split(string(text), "\n")
}

// isFence reports whether line opens or closes a fenced code block: its
// whitespace-stripped form starts with three backticks.
func isFence(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "```")
}

// checkContract checks the five contract sections: each heading is a whole
// line outside fenced blocks, and each holds at least one non-blank line before
// the next `## ` heading. A heading repeated outside fences uses its first
// occurrence. When all five hold text, the check is one ok line.
func checkContract(lines []string) []Line {
	headingAt := make(map[int]bool)
	first := make(map[string]int)
	inFence := false
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if isFence(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			headingAt[i] = true
			if _, ok := first[line]; !ok {
				first[line] = i
			}
		}
	}
	var out []Line
	for _, heading := range contractHeadings {
		start, ok := first[heading]
		if !ok {
			out = append(out, Line{Tag: tagFail, Text: `contract: no "` + heading + `" section`})
			continue
		}
		empty := true
		for i := start + 1; i < len(lines); i++ {
			if headingAt[i] {
				break
			}
			if strings.TrimSpace(lines[i]) != "" {
				empty = false
				break
			}
		}
		if empty {
			out = append(out, Line{Tag: tagFail, Text: `contract: "` + heading + `" section is empty`})
		}
	}
	if len(out) == 0 {
		return []Line{{Tag: tagOK, Text: "contract: 5 sections"}}
	}
	return out
}

// checkProse counts the prose of a brief: lines outside fenced blocks that are
// not blank and do not start with `#`. Over the target it is one warning, never
// a finding.
func checkProse(lines []string) []Line {
	n := countProse(lines)
	if n > proseTarget {
		return []Line{{Tag: tagWarn, Text: fmt.Sprintf(
			"prose: %d lines outside code blocks, over the %d-line target", n, proseTarget)}}
	}
	return []Line{{Tag: tagOK, Text: fmt.Sprintf("prose: %d lines", n)}}
}

// countProse counts the prose lines of a brief. Fence lines themselves are not
// prose, and an unclosed block runs to the end of the text.
func countProse(lines []string) int {
	n := 0
	inFence := false
	for _, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if isFence(line) {
			inFence = !inFence
			continue
		}
		if inFence || strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		n++
	}
	return n
}

// IsBrief reports whether text is a brief: some line of it is the `## Goal`
// heading or the earlier `## Brief questions` heading, the whole line with a
// trailing \r dropped.
func IsBrief(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		heading := strings.TrimSuffix(line, "\r")
		if heading == goalHeading || heading == oldQuestionsHeading {
			return true
		}
	}
	return false
}
