package term

import (
	"bufio"
	"fmt"
	"io"
	"unicode"
)

// EditLine lets the user edit value on one terminal line, read from r in raw
// mode (see RawInput). It draws prompt and the value on out; a typed character
// is added at the end, Backspace deletes the last character, and Enter returns
// the line with ok true. Esc, Ctrl-C and the end of r return value unchanged
// with ok false. Arrow and other escape sequences, and other control
// characters, are ignored. It reads r itself, so no byte is left with another
// reader when it returns. The drawn line stays within width columns: a longer
// value shows "…" and its end, so the line never wraps.
func EditLine(r *bufio.Reader, out io.Writer, prompt, value string, width int) (string, bool) {
	line := []rune(value)
	room := width - len([]rune(prompt)) - 1
	draw := func() { fmt.Fprintf(out, "\r\x1b[K%s%s", prompt, fitEnd(line, room)) }
	draw()
	for {
		c, _, err := r.ReadRune()
		if err != nil {
			fmt.Fprint(out, "\r\n")
			return value, false
		}
		switch {
		case c == '\r' || c == '\n':
			fmt.Fprint(out, "\r\n")
			return string(line), true
		case c == 0x03:
			fmt.Fprint(out, "\r\n")
			return value, false
		case c == 0x1b:
			if !skipEscape(r) {
				fmt.Fprint(out, "\r\n")
				return value, false
			}
			continue
		case c == 0x7f || c == 0x08:
			if len(line) == 0 {
				continue
			}
			line = line[:len(line)-1]
		case c == unicode.ReplacementChar || !unicode.IsPrint(c):
			continue
		default:
			line = append(line, c)
		}
		draw()
	}
}

// fitEnd is line when it has at most room runes, else "…" and the last
// room-1 runes; room is at least 2.
func fitEnd(line []rune, room int) string {
	room = max(room, 2)
	if len(line) <= room {
		return string(line)
	}
	return "…" + string(line[len(line)-room+1:])
}

// skipEscape reads the rest of an escape sequence that arrived with its Esc
// (in the same read of the terminal) and reports true. An Esc with nothing
// buffered after it is a lone Esc and reports false; a sequence the terminal
// sent in two reads therefore counts as Esc, and its rest stays in r.
func skipEscape(r *bufio.Reader) bool {
	if r.Buffered() == 0 {
		return false
	}
	b, err := r.ReadByte()
	if err != nil {
		return false
	}
	switch b {
	case '[':
		for n := 0; n < csiMax && r.Buffered() > 0; n++ {
			f, err := r.ReadByte()
			if err != nil || (f >= 0x40 && f <= 0x7e) {
				return true
			}
		}
	case 'O':
		if r.Buffered() > 0 {
			r.ReadByte()
		}
	}
	return true
}
