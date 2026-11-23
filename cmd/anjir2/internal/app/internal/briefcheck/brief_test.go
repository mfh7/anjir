package briefcheck

import (
	"slices"
	"testing"
)

// questionsSection is a Brief questions section with ten answers.
const questionsSection = `## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: six
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten
`

// TestIsBrief: the heading is the whole line, with a trailing \r dropped;
// an indented or decorated line, or a line that merely mentions the words, is
// not a brief.
func TestIsBrief(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"heading line", "# a brief\n\n" + questionsSection, true},
		{"heading with \\r", "# a brief\r\n\r\n" + questionsHeading + "\r\n\r\n1 Goal: one\r\n", true},
		{"indented heading", "  " + questionsHeading + "\n\n1 Goal: one\n", false},
		{"decorated heading", questionsHeading + ":\n\n1 Goal: one\n", false},
		{"words inside a line", "ask about the " + questionsHeading + " section\n", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsBrief(tc.text); got != tc.want {
				t.Errorf("IsBrief(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

// TestBriefQuestionsTenAnswers: a section with answers 1 to 10 gives one ok
// line and no finding.
func TestBriefQuestionsTenAnswers(t *testing.T) {
	got := checkQuestions(splitLines([]byte(questionsSection)))
	want := []Line{{Tag: tagOK, Text: "questions: 10 answers"}}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
}

// TestBriefQuestionsMissingSection: a brief without the section gets one
// finding, not ten missing answers. The heading is the whole line, so an
// indented one is not the section.
func TestBriefQuestionsMissingSection(t *testing.T) {
	want := []Line{{Tag: tagFail, Text: `questions: no "## Brief questions" section`}}
	for _, text := range []string{
		"# a brief\n\n2 Order: two\n",
		"  " + questionsSection,
		"## brief questions\n\n1 Goal: one\n",
	} {
		if got := checkQuestions(splitLines([]byte(text))); !slices.Equal(got, want) {
			t.Errorf("%q: lines = %v, want %v", text, got, want)
		}
	}
}

// TestBriefQuestionsBadNumbers: a doubled number, a number outside 1..10, an
// answer with no text and a missing number each give one finding.
func TestBriefQuestionsBadNumbers(t *testing.T) {
	const brief = `## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
4 Change again: four twice
5 Tests: five
6 Scope: six
7 Pins: seven
8 Size: eight
9:
11 Extra: outside
`
	got := checkQuestions(splitLines([]byte(brief)))
	want := []Line{
		{Tag: tagFail, Text: "questions: answer 4 is numbered twice"},
		{Tag: tagFail, Text: "questions: answer 9 has no text"},
		{Tag: tagFail, Text: "questions: answer 11 is outside 1..10"},
		{Tag: tagFail, Text: "questions: answer 10 is missing"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
}

// TestBriefQuestionsContinuationLines: an indented line joins the answer above
// it, as the MENUGUARD briefs write them, and the answer still counts once.
func TestBriefQuestionsContinuationLines(t *testing.T) {
	const brief = `## Brief questions

1 Goal: the goal
  with a second line
  and a third
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: six
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten
`
	answers, found := questionAnswers(splitLines([]byte(brief)))
	if !found {
		t.Fatal("questionAnswers did not find the section")
	}
	if len(answers) != 10 {
		t.Fatalf("answers = %v, want ten", answers)
	}
	if want := "Goal: the goal with a second line and a third"; answers[0].text != want {
		t.Errorf("first answer = %q, want %q", answers[0].text, want)
	}
	got := checkQuestions(splitLines([]byte(brief)))
	if want := []Line{{Tag: tagOK, Text: "questions: 10 answers"}}; !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
}

// TestBriefQuestionsSectionEndsAtNextHeading: an answer-shaped line under the
// next heading is not an answer of this section.
func TestBriefQuestionsSectionEndsAtNextHeading(t *testing.T) {
	const brief = `## Brief questions

1 Goal: one
2 Order: two
3 Errors: three
4 Change: four
5 Tests: five
6 Scope: six
7 Pins: seven
8 Size: eight
9 Risks: nine
10 Acceptance: ten

## Pins

4 Change: an answer-shaped line after the next heading
`
	got := checkQuestions(splitLines([]byte(brief)))
	if want := []Line{{Tag: tagOK, Text: "questions: 10 answers"}}; !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
}
