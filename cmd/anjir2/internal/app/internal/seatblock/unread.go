package seatblock

import "strings"

// unreadHead is the heading and order of the unread reports section, up to and
// including the start marker line.
const unreadHead = "REPORTS THE USER MAY NOT HAVE READ (written by you before the /clear)\n" +
	"Before anything else, also before the line that says you continued: show the user the text between the two marker lines, word for word. Then go on.\n" +
	"----- reports start -----\n"

// unreadEnd is the end marker line and the empty line after the section.
const unreadEnd = "----- reports end -----\n\n"

// UnreadSection is the section session start prints before the rules when a
// manager clear has stored reports the user may not have read: the order to
// show the text word for word, the text itself between two marker lines and
// the empty line after it. The text is kept as it is; a text without a final
// newline gets one before the end marker. An empty text gives "".
func UnreadSection(text string) string {
	if text == "" {
		return ""
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return unreadHead + text + unreadEnd
}
