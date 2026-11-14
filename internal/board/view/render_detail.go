package view

import (
	"fmt"
	"strings"
	"unicode"
)

// RenderDetail draws one frame of the detail view of task id: a header line,
// the lines of text from top on, and a status line on the last row. The text
// is wrapped to width (wrapDetail); the text rows fill the frame between the
// header and the status line, and the status line shows the lines shown and
// the total. The text "" shows "(no detail)". With color on, the header is
// bold and the status line dim; with color off no escape code is written. A
// width below 1 means 80, a height below 1 means 24. Everything is cut to the
// frame, so the frame never has more than height rows.
func RenderDetail(id, text string, top, width, height int, color bool) string {
	if width < 1 {
		width = 80
	}
	height = normHeight(height)
	room := detailRoom(height)
	cw := lineWidth(width)
	lines := wrapDetail(text, cw)
	top = clampTop(top, len(lines), room)

	var body []row
	if text == "" {
		body = []row{{parts: []part{{"(no detail)", dim}}}}
	}
	for _, l := range lines[top:min(top+room, len(lines))] {
		body = append(body, row{parts: []part{{l, ""}}})
	}

	header := row{parts: []part{{"anjir2  " + id + "  (detail)", bold}}}
	out := []string{fit(header.parts, cw, color)}
	for i := range room {
		if i < len(body) {
			out = append(out, fit(body[i].parts, cw, color))
		} else {
			out = append(out, "")
		}
	}
	if height >= detailChrome {
		first, last := 0, 0
		if len(lines) > 0 {
			first, last = top+1, min(top+room, len(lines))
		}
		out = append(out, fit(detailStatus(first, last, len(lines), width), cw, color))
	}
	return strings.Join(out, "\n")
}

// detailStatus is the status line of the detail view: the keys, then the lines
// shown as first-last/total. A width below narrowWidth drops the scroll keys.
func detailStatus(first, last, total, width int) []part {
	pos := fmt.Sprintf("%d-%d/%d", first, last, total)
	if width < narrowWidth {
		return []part{{"Esc/q back  ^C quit  " + pos, dim}}
	}
	return []part{{"Esc/q back  ^C quit  ↑↓ PgUp PgDn Home End scroll  " + pos, dim}}
}

// wrapDetail is the lines of text as the detail view shows them at width: the
// text is split at "\n"; a tab is four spaces; another control character is
// "?"; a line longer than width runes is hard-wrapped every width runes. The
// text "" has no lines.
func wrapDetail(text string, width int) []string {
	if text == "" {
		return nil
	}
	if width < 1 {
		width = 80
	}
	var out []string
	for _, line := range strings.Split(text, "\n") {
		r := detailRunes(line)
		if len(r) == 0 {
			out = append(out, "")
			continue
		}
		for len(r) > 0 {
			// Cut by cells; a wide rune that is alone on a line goes whole.
			n, used := 0, 0
			for n < len(r) && (used+cellWidth(r[n]) <= width || n == 0) {
				used += cellWidth(r[n])
				n++
			}
			out = append(out, string(r[:n]))
			r = r[n:]
		}
	}
	return out
}

// detailRunes is the runes of one line as shown: tabs become four spaces and
// other control characters become "?".
func detailRunes(line string) []rune {
	var r []rune
	for _, c := range line {
		switch {
		case c == '\t':
			r = append(r, ' ', ' ', ' ', ' ')
		case unicode.IsControl(c):
			r = append(r, '?')
		default:
			r = append(r, c)
		}
	}
	return r
}
