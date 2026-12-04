// Package briefcheck checks a brief before its launch: the mechanical part of
// the brief review, run by `anjir2 brief check`. It reads the brief's text and
// the repository; it runs no command the brief names and writes nothing.
package briefcheck

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// questionsHeading is the heading of the Brief questions section, as the
// shipped manager skill writes it.
const questionsHeading = "## Brief questions"

// maxQuestion is the highest answer number the section may hold.
const maxQuestion = 10

// gapsHeading is the heading of the Gap checks section, as the shipped
// architect skill names it (its item 16).
const gapsHeading = "## Gap checks"

// maxGap is the number of gap patterns the section answers: contract,
// boundaries, reach, ripple and pins.
const maxGap = 5

// answerStart matches the start of an answer: a number of one or two digits,
// then a space, a dot, a closing paren or a colon.
var answerStart = regexp.MustCompile(`^(\d{1,2})[ .):]`)

// Check runs the mechanical checks of a brief and returns the report, the
// launch the brief's one `anjir2 run` line names, and ok: ok is true only when
// that line was read whole and its flags parsed, so the checks that read the
// repository have a line to work with. Those checks run in the app layer, after
// this one. The lines come in a fixed order: questions, gaps, launch, tmp,
// scope, tests, pins, acceptance.
func Check(text []byte, parse Parser) (Report, Launch, bool) {
	lines := splitLines(text)
	rep := Report{SHA: sum(text)}
	rep.Lines = append(rep.Lines, checkQuestions(lines)...)
	rep.Lines = append(rep.Lines, checkGaps(lines)...)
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

// checkQuestions checks the Brief questions section: ten answers, numbered 1
// to 10, each with text.
func checkQuestions(lines []string) []Line {
	return checkSection(lines, questionsHeading, maxQuestion, "questions")
}

// checkGaps checks the Gap checks section: five answers, numbered 1 to 5, each
// with text, counted as checkQuestions counts the Brief questions.
func checkGaps(lines []string) []Line {
	return checkSection(lines, gapsHeading, maxGap, "gaps")
}

// checkSection checks one numbered section: answers 1 to max, each once and
// with text. Every line starts with key.
func checkSection(lines []string, heading string, max int, key string) []Line {
	answers, found := sectionAnswers(lines, heading)
	if !found {
		return []Line{{Tag: tagFail, Text: key + `: no "` + heading + `" section`}}
	}
	var out []Line
	seen := map[int]bool{}
	for _, a := range answers {
		switch {
		case a.number < 1 || a.number > max:
			out = append(out, Line{Tag: tagFail,
				Text: fmt.Sprintf("%s: answer %d is outside 1..%d", key, a.number, max)})
		case seen[a.number]:
			out = append(out, Line{Tag: tagFail,
				Text: fmt.Sprintf("%s: answer %d is numbered twice", key, a.number)})
		}
		seen[a.number] = true
		if strings.TrimSpace(a.text) == "" {
			out = append(out, Line{Tag: tagFail,
				Text: fmt.Sprintf("%s: answer %d has no text", key, a.number)})
		}
	}
	for n := 1; n <= max; n++ {
		if !seen[n] {
			out = append(out, Line{Tag: tagFail,
				Text: fmt.Sprintf("%s: answer %d is missing", key, n)})
		}
	}
	if len(out) == 0 {
		return []Line{{Tag: tagOK, Text: fmt.Sprintf("%s: %d answers", key, max)}}
	}
	return out
}

// isQuestionsHeading reports whether line is the heading of the Brief
// questions section: the whole line, with a trailing \r dropped.
func isQuestionsHeading(line string) bool {
	return strings.TrimSuffix(line, "\r") == questionsHeading
}

// IsBrief reports whether text is a brief: some line of it is the Brief
// questions heading, tested exactly as questionAnswers tests it.
func IsBrief(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		if isQuestionsHeading(line) {
			return true
		}
	}
	return false
}

// questionAnswer is one answer of the section: its number and its text, with
// the continuation lines joined by a space.
type questionAnswer struct {
	number int
	text   string
}

// questionAnswers reads the answers of the Brief questions section.
func questionAnswers(lines []string) ([]questionAnswer, bool) {
	return sectionAnswers(lines, questionsHeading)
}

// sectionAnswers reads the answers of the numbered section under heading. The
// section runs from its heading to the next heading or the end of the file;
// a line indented by a space or a tab continues the answer above it. found is
// false when the section is absent. The heading is the whole line, exactly as
// the shipped skills write it, so an indented or decorated line is not
// the section; a CRLF file's trailing \r is the line ending, not the heading.
func sectionAnswers(lines []string, heading string) (answers []questionAnswer, found bool) {
	start := -1
	for i, line := range lines {
		if strings.TrimSuffix(line, "\r") == heading {
			start = i
			break
		}
	}
	if start < 0 {
		return nil, false
	}
	var cur *questionAnswer
	flush := func() {
		if cur != nil {
			answers = append(answers, *cur)
			cur = nil
		}
	}
	for _, line := range lines[start+1:] {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if m := answerStart.FindStringSubmatch(line); m != nil {
			flush()
			n, err := strconv.Atoi(m[1])
			if err != nil {
				continue
			}
			cur = &questionAnswer{number: n, text: strings.TrimSpace(line[len(m[0]):])}
			continue
		}
		if cur != nil && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			cur.text = strings.TrimSpace(cur.text + " " + strings.TrimSpace(line))
		}
	}
	flush()
	return answers, true
}
