package briefcheck

import (
	"fmt"
	"strconv"
	"strings"
)

// sizeHeading is the heading of a brief's size section.
const sizeHeading = "## Size"

// estimateStart is what the line after the size heading starts with.
const estimateStart = "Estimate: "

// estimateUnit is what follows the number: the estimate names changed lines.
const estimateUnit = "changed lines"

// maxEstimateDigits is the most digits an estimate may hold; a longer number
// reads as no estimate.
const maxEstimateDigits = 9

// SizeEstimate reads N from the first non-blank line after "## Size" when that
// line starts "Estimate: N changed lines"; ok is false otherwise. The heading
// is the whole line, with a trailing \r dropped, the same rule
// isQuestionsHeading uses; a malformed or missing estimate reads as no
// estimate, which is what a missing section reads as.
func SizeEstimate(text []byte) (n int, ok bool) {
	lines := splitLines(text)
	start := -1
	for i, line := range lines {
		if strings.TrimSuffix(line, "\r") == sizeHeading {
			start = i
			break
		}
	}
	if start < 0 {
		return 0, false
	}
	for _, line := range lines[start+1:] {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		return parseEstimate(line)
	}
	return 0, false
}

// parseEstimate reads the N of a line that starts "Estimate: N changed lines",
// where N is a decimal of at most maxEstimateDigits digits.
func parseEstimate(line string) (int, bool) {
	rest, ok := strings.CutPrefix(line, estimateStart)
	if !ok {
		return 0, false
	}
	number, tail, found := strings.Cut(rest, " ")
	if !found || number == "" || len(number) > maxEstimateDigits {
		return 0, false
	}
	if !strings.HasPrefix(tail, estimateUnit) {
		return 0, false
	}
	for _, r := range number {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(number)
	if err != nil {
		return 0, false
	}
	return n, true
}

// SizeLine is the report line of a brief's size against cap: a skip when cap
// is 0, a FAIL when the section is missing or N > cap, else an ok line.
func SizeLine(text []byte, cap int) Line {
	if cap == 0 {
		return Line{Tag: tagSkip, Text: "size: the ticket cap is off"}
	}
	n, ok := SizeEstimate(text)
	if !ok {
		return Line{Tag: tagFail, Text: `size: no "` + sizeHeading + `" section with "` +
			estimateStart + `N ` + estimateUnit + `"; every brief estimates its changed lines, code and tests`}
	}
	if n > cap {
		return Line{Tag: tagFail, Text: fmt.Sprintf(
			"size: the estimate of %d changed lines is over the ticket cap %d; split the ticket by testable behaviour",
			n, cap)}
	}
	return Line{Tag: tagOK, Text: fmt.Sprintf("size: estimate %d of %d changed lines", n, cap)}
}
