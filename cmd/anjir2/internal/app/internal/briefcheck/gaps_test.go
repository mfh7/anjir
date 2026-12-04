package briefcheck

import (
	"slices"
	"testing"
)

const gapsSection = `## Gap checks

1 Contract: one
2 Boundaries: two
3 Reach: three
4 Ripple: four
5 Pins: five
`

// TestCheckGaps: the Gap checks section is counted as the Brief questions are:
// answers 1 to 5, each once and with text; any other shape is a gaps line.
func TestCheckGaps(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []Line
	}{
		{"five answers", gapsSection, []Line{{Tag: tagOK, Text: "gaps: 5 answers"}}},
		{"no section", questionsSection, []Line{{Tag: tagFail, Text: `gaps: no "## Gap checks" section`}}},
		{"indented heading", " " + gapsSection, []Line{{Tag: tagFail, Text: `gaps: no "## Gap checks" section`}}},
		{"answer missing", "## Gap checks\n\n1 a\n2 b\n3 c\n5 e\n", []Line{{Tag: tagFail, Text: "gaps: answer 4 is missing"}}},
		{"answer 6", gapsSection + "6 extra\n", []Line{{Tag: tagFail, Text: "gaps: answer 6 is outside 1..5"}}},
		{"numbered twice", gapsSection + "5 again\n", []Line{{Tag: tagFail, Text: "gaps: answer 5 is numbered twice"}}},
		{"no text", "## Gap checks\n\n1 a\n2 b\n3\n4 d\n5 e\n", []Line{{Tag: tagFail, Text: "gaps: answer 3 is missing"}}},
		{"empty after colon", "## Gap checks\n\n1 a\n2 b\n3:\n4 d\n5 e\n", []Line{{Tag: tagFail, Text: "gaps: answer 3 has no text"}}},
		{"section ends at next heading", "## Gap checks\n\n1 a\n2 b\n\n## Size\n\n3 c\n4 d\n5 e\n",
			[]Line{{Tag: tagFail, Text: "gaps: answer 3 is missing"}, {Tag: tagFail, Text: "gaps: answer 4 is missing"}, {Tag: tagFail, Text: "gaps: answer 5 is missing"}}},
		{"CRLF", "## Gap checks\r\n\r\n1 a\r\n2 b\r\n3 c\r\n4 d\r\n5 e\r\n", []Line{{Tag: tagOK, Text: "gaps: 5 answers"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkGaps(splitLines([]byte(tc.text))); !slices.Equal(got, tc.want) {
				t.Errorf("checkGaps = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCheckOrdersGapsAfterQuestions: Check reports the gaps line right after the
// questions line, before the launch line.
func TestCheckOrdersGapsAfterQuestions(t *testing.T) {
	rep, _, _ := Check([]byte(gapsSection+"\n"+questionsSection), nil)
	if len(rep.Lines) < 3 || rep.Lines[0].Text != "questions: 10 answers" || rep.Lines[1].Text != "gaps: 5 answers" {
		t.Fatalf("first lines = %v, want questions then gaps", rep.Lines)
	}
}

// TestCheckSectionFaultPrecedence: both sections share one counter, so several
// faults are reported in its order: per answer line, outside the range before
// numbered twice (an out-of-range number is never also "numbered twice"), then
// no text on the same line; missing numbers last, ascending.
func TestCheckSectionFaultPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  []Line
		want []Line
	}{
		{"gaps: two answers 6", checkGaps(splitLines([]byte(gapsSection + "6 extra\n6 extra\n"))),
			[]Line{{Tag: tagFail, Text: "gaps: answer 6 is outside 1..5"}, {Tag: tagFail, Text: "gaps: answer 6 is outside 1..5"}}},
		{"gaps: outside and empty, twice and empty", checkGaps(splitLines([]byte(gapsSection + "6:\n5:\n"))),
			[]Line{{Tag: tagFail, Text: "gaps: answer 6 is outside 1..5"}, {Tag: tagFail, Text: "gaps: answer 6 has no text"},
				{Tag: tagFail, Text: "gaps: answer 5 is numbered twice"}, {Tag: tagFail, Text: "gaps: answer 5 has no text"}}},
		{"gaps: outside, then missing", checkGaps(splitLines([]byte("## Gap checks\n\n1 a\n2 b\n7 g\n"))),
			[]Line{{Tag: tagFail, Text: "gaps: answer 7 is outside 1..5"}, {Tag: tagFail, Text: "gaps: answer 3 is missing"},
				{Tag: tagFail, Text: "gaps: answer 4 is missing"}, {Tag: tagFail, Text: "gaps: answer 5 is missing"}}},
		{"questions: two answers 11", checkQuestions(splitLines([]byte(questionsSection + "11 extra\n11 extra\n"))),
			[]Line{{Tag: tagFail, Text: "questions: answer 11 is outside 1..10"}, {Tag: tagFail, Text: "questions: answer 11 is outside 1..10"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !slices.Equal(tc.got, tc.want) {
				t.Errorf("lines = %v, want %v", tc.got, tc.want)
			}
		})
	}
}
