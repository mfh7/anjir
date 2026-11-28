// Package pick is the pick list of anjir2 init and anjir2 set: a list of names
// that the arrow keys move through, typing filters and Enter picks. It draws
// plain text and imports only the terminal package.
package pick

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"
)

// Item is one row of the list: the name a pick returns and a note shown after
// it, such as a context size or a harness version.
type Item struct {
	Name string
	Note string
}

// List is one pick list and where the user is in it. The exported fields are
// set by the caller; the filter and the cursor change with the keys. A List is
// not safe for concurrent use: while Run draws it, Run owns the List, its input
// channel and its output alone.
type List struct {
	// Title is the head line before the counts: "Code-writer seat: pick a model".
	Title string
	// Counts puts the number of items in the head line's parentheses, and the
	// number of matches while the filter holds text: "(160)", "(160; 3 match)".
	Counts bool
	// Note follows the counts in the parentheses, for example "type to filter,
	// Enter pick, Esc skip"; with no counts and no note there are none.
	Note string
	// NoFilter drops the filter line and ignores typing, for a short list.
	NoFilter bool
	// Items are the names to pick from, in the order shown. An item whose name
	// is empty or only spaces is skipped: it is never shown, matched or picked.
	Items []Item
	// Typed adds the row `use "<filter>" as typed` under the matches while the
	// filter holds text, so a name the list lacks can still be picked.
	Typed bool
	// Hint is a row under the items while the filter is empty; it cannot be picked.
	Hint   string
	filter []rune
	cur    int
}

// Filter is the text typed so far.
func (l *List) Filter() string { return string(l.filter) }

// items is Items without the items whose name is blank.
func (l *List) items() []Item {
	var out []Item
	for _, it := range l.Items {
		if strings.TrimSpace(it.Name) != "" {
			out = append(out, it)
		}
	}
	return out
}

// matches is the items whose name holds the filter, ignoring case.
func (l *List) matches() []Item {
	f := strings.ToLower(string(l.filter))
	var out []Item
	for _, it := range l.items() {
		if strings.Contains(strings.ToLower(it.Name), f) {
			out = append(out, it)
		}
	}
	return out
}

// rows is the number of rows the cursor moves over: the matches, and the
// as-typed row when it is shown.
func (l *List) rows() int {
	n := len(l.matches())
	if l.Typed && len(l.filter) > 0 {
		n++
	}
	return n
}

// Apply changes l by one input and reports whether the list is done: picked is
// the name Enter chose and ok is false for Esc or Ctrl-C. Up and Down move the
// cursor and stop at the ends, Home and End jump to them; a typed character or
// Backspace changes the filter and puts the cursor on the first row. Enter on
// an empty list does nothing.
func (l *List) Apply(in term.Input) (done bool, picked string, ok bool) {
	switch in.Key {
	case term.KeyEsc, term.KeyQuit:
		return true, "", false
	case term.KeyUp:
		l.cur = max(l.cur-1, 0)
	case term.KeyDown:
		l.cur = max(min(l.cur+1, l.rows()-1), 0)
	case term.KeyHome:
		l.cur = 0
	case term.KeyEnd:
		l.cur = max(l.rows()-1, 0)
	case term.KeyRune:
		if !l.NoFilter {
			l.filter = append(l.filter, in.Rune)
			l.cur = 0
		}
	case term.KeyBackspace:
		if len(l.filter) > 0 {
			l.filter = l.filter[:len(l.filter)-1]
		}
		l.cur = 0
	case term.KeyEnter:
		m := l.matches()
		switch {
		case l.cur < len(m):
			return true, m[l.cur].Name, true
		case l.Typed && len(l.filter) > 0:
			return true, string(l.filter), true
		}
	}
	return false, "", false
}

// Lines draws l in at most height lines of width columns: the head line, the
// filter line unless NoFilter, then the rows with "> " on the cursor's row. Rows
// that do not fit are counted on a last "… N more" line when a row is left for
// it; rows scrolled off above are not counted. The cursor's row is always
// drawn: the least Lines draws is the head, the filter line and the cursor's
// row (minimum height 3, or 2 with NoFilter), even below that height. Long
// names are cut with "…" and the notes stay in one column; a long filter shows
// its typed tail. Widths count runes, not terminal cells.
func (l *List) Lines(width, height int) []string {
	m := l.matches()
	var paren []string
	if l.Counts {
		paren = append(paren, fmt.Sprint(len(l.items())))
		if len(l.filter) > 0 {
			paren = append(paren, fmt.Sprintf("%d match", len(m)))
		}
	}
	if l.Note != "" {
		paren = append(paren, l.Note)
	}
	head := l.Title
	if len(paren) > 0 {
		head += " (" + strings.Join(paren, "; ") + ")"
	}
	lines := []string{cut(head, width)}
	if !l.NoFilter {
		lines = append(lines, filterLine(l.filter, width))
	}

	var rows []string
	// The columns are measured over every item, so they stay put as the filter
	// changes.
	nameCol, noteCol := 0, 0
	for _, it := range l.items() {
		nameCol = max(nameCol, utf8.RuneCountInString(it.Name))
		noteCol = max(noteCol, utf8.RuneCountInString(it.Note))
	}
	if noteCol > 0 {
		nameCol = min(nameCol, max(width-4-2-noteCol, 1))
	}
	for _, it := range m {
		row := it.Name
		if noteCol > 0 {
			row = pad(cut(it.Name, nameCol), nameCol) + "  " + it.Note
		}
		rows = append(rows, row)
	}
	if l.Typed && len(l.filter) > 0 {
		rows = append(rows, fmt.Sprintf("use %q as typed", string(l.filter)))
	}

	room := max(height-len(lines), 1)
	top := 0
	switch {
	case len(rows) <= room:
	case l.cur == len(rows)-1:
		// The cursor is on the last row: nothing is left under it to count, so
		// the rows above it fill the room.
		top = len(rows) - room
	default:
		if room > 1 {
			room-- // the "… N more" line, only when the cursor's row keeps one
		}
		top = max(l.cur-room+1, 0)
	}
	for i := top; i < min(top+room, len(rows)); i++ {
		mark := "    "
		if i == l.cur {
			mark = "  > "
		}
		lines = append(lines, cut(mark+rows[i], width))
	}
	if more := len(rows) - top - room; more > 0 && len(lines) < height {
		lines = append(lines, cut(fmt.Sprintf("    … %d more", more), width))
	} else if l.Hint != "" && len(l.filter) == 0 && len(lines) < height {
		lines = append(lines, cut("    "+l.Hint, width))
	}
	return lines
}

// Run draws l on out, applies each input of in and draws l again over the last
// frame, until Enter picks a name (ok true) or Esc, Ctrl-C or the end of in
// cancels (ok false). Each frame is one write of at most height-1 lines, so the
// row under the last line stays on screen for the cursor. A failed write ends
// Run at once with that error and no pick. The last frame stays on out with the
// cursor under it.
func Run(in <-chan term.Input, out io.Writer, l *List, width, height int) (string, bool, error) {
	drawn := 0
	draw := func() error {
		var b strings.Builder
		if drawn > 0 {
			fmt.Fprintf(&b, "\x1b[%dA", drawn)
		}
		lines := l.Lines(width, height-1)
		for _, line := range lines {
			b.WriteString("\r\x1b[K" + line + "\r\n")
		}
		b.WriteString("\x1b[J")
		drawn = len(lines)
		_, err := io.WriteString(out, b.String())
		return err
	}
	if err := draw(); err != nil {
		return "", false, err
	}
	for k := range in {
		done, picked, ok := l.Apply(k)
		if done {
			return picked, ok, nil
		}
		if err := draw(); err != nil {
			return "", false, err
		}
	}
	return "", false, nil
}

// filterLine is the filter line in at most width runes: "  filter: " with the
// text and the "_" cursor, or "…" and the text's typed tail when it is longer.
func filterLine(f []rune, width int) string {
	const prefix = "  filter: "
	line := prefix + string(f) + "_"
	room := width - utf8.RuneCountInString(prefix) - 1
	if utf8.RuneCountInString(line) <= width || room < 2 {
		return cut(line, width)
	}
	return prefix + "…" + string(f[len(f)-(room-1):]) + "_"
}

// cut is s in at most width runes, its end replaced by "…" when it is longer.
func cut(s string, width int) string {
	r := []rune(s)
	if width < 1 || len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}

// pad is s followed by spaces up to width runes.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-utf8.RuneCountInString(s), 0))
}
