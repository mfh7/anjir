package briefcheck

import "testing"

// TestIsBrief: text is a brief when a line is `## Goal` or the earlier
// `## Brief questions` heading, the whole line with a trailing \r dropped; an
// indented or decorated line, or a line that merely mentions the words, is not
// a brief.
func TestIsBrief(t *testing.T) {
	tests := []struct {
		name string
		text string
		want bool
	}{
		{"goal line", "# a brief\n\n" + goalHeading + "\n\nDo it.\n", true},
		{"goal with \\r", "# a brief\r\n\r\n" + goalHeading + "\r\n\r\nDo it.\r\n", true},
		{"old heading line", "# a brief\n\n" + oldQuestionsHeading + "\n\n1 Goal: one\n", true},
		{"old heading with \\r", "# a brief\r\n\r\n" + oldQuestionsHeading + "\r\n\r\n1 Goal: one\r\n", true},
		{"indented heading", "  " + goalHeading + "\n\nDo it.\n", false},
		{"decorated heading", goalHeading + ":\n\nDo it.\n", false},
		{"words inside a line", "ask about the " + goalHeading + " section\n", false},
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
