package briefcheck

import (
	"testing"
)

// TestSizeEstimate: the estimate is the number of the first non-blank line
// under the "## Size" heading, and only a line that starts
// "Estimate: N changed lines" holds one.
func TestSizeEstimate(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
		ok   bool
	}{
		{
			name: "an estimate line",
			text: "## Size\n\nEstimate: 420 changed lines (code 50, tests 370).",
			want: 420,
			ok:   true,
		},
		{
			name: "no heading",
			text: "Estimate: 420 changed lines\n",
		},
		{
			name: "a heading with no estimate line",
			text: "## Size\n\nno estimate here\n",
		},
		{
			name: "a heading and blank lines only",
			text: "## Size\n\n\n",
		},
		{
			name: "a number that is no number",
			text: "## Size\n\nEstimate: many changed lines\n",
		},
		{
			name: "a number of ten digits",
			text: "## Size\n\nEstimate: 1234567890 changed lines\n",
		},
		{
			name: "the heading with an s is another heading",
			text: "## Sizes\n\nEstimate: 420 changed lines\n",
		},
		{
			name: "a CRLF heading",
			text: "## Size\r\n\r\nEstimate: 12 changed lines\r\n",
			want: 12,
			ok:   true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			n, ok := SizeEstimate([]byte(tc.text))
			if n != tc.want || ok != tc.ok {
				t.Errorf("SizeEstimate(%q) = %d, %v; want %d, %v", tc.text, n, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestSizeLine: a missing section is a finding, an estimate over the cap is a
// finding, an estimate at the cap is an ok line, and a cap of 0 turns the
// check off.
func TestSizeLine(t *testing.T) {
	const missing = `size: no "## Size" section with "Estimate: N changed lines"; every brief estimates its changed lines, code and tests`
	tests := []struct {
		name string
		text string
		cap  int
		want Line
	}{
		{
			name: "the cap is off",
			text: "no size section at all\n",
			cap:  0,
			want: Line{Tag: tagSkip, Text: "size: the ticket cap is off"},
		},
		{
			name: "no section",
			text: "## Brief questions\n\n1 Goal: x\n",
			cap:  600,
			want: Line{Tag: tagFail, Text: missing},
		},
		{
			name: "the section has no estimate",
			text: "## Size\n\nbig\n",
			cap:  600,
			want: Line{Tag: tagFail, Text: missing},
		},
		{
			name: "over the cap",
			text: "## Size\n\nEstimate: 601 changed lines\n",
			cap:  600,
			want: Line{Tag: tagFail, Text: "size: the estimate of 601 changed lines is over the ticket cap 600; split the ticket by testable behaviour"},
		},
		{
			name: "at the cap",
			text: "## Size\n\nEstimate: 600 changed lines\n",
			cap:  600,
			want: Line{Tag: tagOK, Text: "size: estimate 600 of 600 changed lines"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SizeLine([]byte(tc.text), tc.cap); got != tc.want {
				t.Errorf("SizeLine(%q, %d) = %+v, want %+v", tc.text, tc.cap, got, tc.want)
			}
		})
	}
}
