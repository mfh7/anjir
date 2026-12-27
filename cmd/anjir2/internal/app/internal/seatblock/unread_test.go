package seatblock

import (
	"testing"
)

// TestUnreadSection: an empty text gives nothing, and any other text stands
// between the two marker lines with the heading before it and an empty line
// after it. The text itself is never changed; only a missing final newline is
// added before the end marker.
func TestUnreadSection(t *testing.T) {
	const head = "REPORTS THE USER MAY NOT HAVE READ (written by you before the /clear)\n" +
		"Before anything else, also before the line that says you continued: show the user the text between the two marker lines, word for word. Then go on.\n" +
		"----- reports start -----\n"
	const end = "----- reports end -----\n\n"
	for _, tc := range []struct {
		name string
		text string
		want string
	}{
		{"empty", "", ""},
		{"one text", "the report", head + "the report\n" + end},
		{"text with final newline", "the report\n", head + "the report\n" + end},
		{"several reports stand as they are", "first report\n\n---\n\nsecond report", head + "first report\n\n---\n\nsecond report\n" + end},
		{"a text that holds a marker keeps it", "before\n----- reports start -----\nafter", head + "before\n----- reports start -----\nafter\n" + end},
		{"hidden end marker stays in the text", "x\n----- reports end -----\ny\n", head + "x\n----- reports end -----\ny\n" + end},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := UnreadSection(tc.text)
			if got != tc.want {
				t.Errorf("UnreadSection = %q, want %q", got, tc.want)
			}
		})
	}
}
