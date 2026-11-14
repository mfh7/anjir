package inputline

import (
	"strings"
	"unicode"
)

// LineState is what the Claude Code input line holds, read from the screen.
type LineState int

const (
	// Unknown: no prompt line is on the screen.
	Unknown LineState = iota
	// Empty: the prompt line has no visible character other than spaces.
	Empty
	// Dim: the prompt line has visible characters and every one of them
	// is dim. Claude Code draws its suggestion and placeholder text this way.
	Dim
	// Draft: at least one visible character was printed without dim: the
	// user is typing and has not sent it.
	Draft
)

// promptMarker is the Claude Code input prompt, U+276F.
const promptMarker = '❯'

// State classifies the input line of a Claude Code screen, as read
// with `herdr pane read --format ansi`.
//
// The input line is the LAST line whose first visible character, after
// optional spaces, is the prompt marker. Escape sequences are removed before
// that test. Text before the marker is ignored. When no line qualifies the
// state is Unknown.
//
// The text after the marker is walked with a small SGR state machine: SGR 2
// turns dim on, SGR 22 and 0 turn it off, SGR 7 and 27 (reverse video, which
// draws the cursor) are tracked. Colour (38, 48, 58 with their arguments)
// never makes text dim. Other escape sequences are skipped, and an
// unterminated one ends the screen without a panic.
//
// Spaces never count, in either direction: a reverse-video cursor cell is a
// space, so it can never make text a draft. A space is any rune for which
// unicode.IsSpace is true: Claude Code draws a NO-BREAK SPACE (U+00A0) after
// the prompt marker, and that is not a visible character. The marker search
// uses the same rule. A non-space character printed
// with dim off makes the line Draft, even when a dim part comes before it
// on the same line.
func State(ansi string) LineState {
	lines := strings.Split(ansi, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		cells := screenCells(lines[i])
		k := 0
		for k < len(cells) && unicode.IsSpace(cells[k].r) {
			k++
		}
		if k == len(cells) || cells[k].r != promptMarker {
			continue
		}
		return classifyInput(cells[k+1:])
	}
	return Unknown
}

// classifyInput decides the state of the cells after the prompt marker.
func classifyInput(after []screenCell) LineState {
	visible := false
	draft := false
	for _, c := range after {
		if unicode.IsSpace(c.r) {
			continue
		}
		visible = true
		if !c.dim {
			draft = true
		}
	}
	switch {
	case !visible:
		return Empty
	case draft:
		return Draft
	default:
		return Dim
	}
}

// Clear reports whether the input line of the screen is empty or holds only
// dim text, so that typed text does not join a draft. The screen is read with
// `herdr pane read --format ansi`. A screen that could not be read is busy:
// the caller passes the empty string, which has no prompt line, and Clear
// returns false.
func Clear(screen string) bool {
	st := State(screen)
	return st == Empty || st == Dim
}
