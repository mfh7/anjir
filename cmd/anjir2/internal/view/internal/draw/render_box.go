package draw

import "strings"

// boxMinWidth is the narrowest box this file draws: two corners and no room
// between them.
const boxMinWidth = 2

// boxTop is the top border of a box of width cells: "╭─ ", the title, one
// blank, then "─" as many as fit, closed by "╮". A title wider than width-5
// cells is cut with "…". border is the style of the border pieces; the title
// keeps its own parts and styles.
func boxTop(title []part, width int, border string) row {
	width = max(width, boxMinWidth)
	if width < 5 {
		return row{parts: []part{{"╭" + strings.Repeat("─", width-2) + "╮", border}}}
	}
	title = cutPartsEll(title, width-5)
	fill := max(width-5-partsWidth(title), 0)
	parts := []part{{"╭─ ", border}}
	parts = append(parts, title...)
	parts = append(parts,
		part{" ", border},
		part{strings.Repeat("─", fill), border},
		part{"╮", border},
	)
	return row{parts: parts}
}

// boxRow is one content row of a box of width cells: "│ ", the content cut or
// padded to width-4 cells, then " │". Content too wide is cut with "…". border
// is the style of the border pieces; the content keeps its own parts and
// styles.
func boxRow(content []part, width int, border string) row {
	width = max(width, boxMinWidth)
	inner := max(width-4, 0)
	content = cutPartsEll(content, inner)
	parts := []part{{"│ ", border}}
	parts = append(parts, content...)
	if pad := inner - partsWidth(content); pad > 0 {
		parts = append(parts, part{strings.Repeat(" ", pad), ""})
	}
	parts = append(parts, part{" │", border})
	return row{parts: parts}
}

// boxBottom is the bottom border of a box of width cells: "╰", "─" across, then
// "╯".
func boxBottom(width int, border string) row {
	width = max(width, boxMinWidth)
	return row{parts: []part{{"╰" + strings.Repeat("─", width-2) + "╯", border}}}
}

// boxPair puts two boxes side by side with two blanks between: the left box
// takes leftWidth cells and the right one width-leftWidth-2. The shorter box is
// padded with blank rows of its own width under it, so the two borders line up.
func boxPair(left, right []row, leftWidth, width int) []row {
	leftWidth = max(leftWidth, boxMinWidth)
	rightWidth := max(width-leftWidth-2, boxMinWidth)
	out := make([]row, 0, max(len(left), len(right)))
	for i := 0; i < max(len(left), len(right)); i++ {
		var parts []part
		parts = append(parts, padParts(rowAt(left, i).parts, leftWidth)...)
		parts = append(parts, part{"  ", ""})
		parts = append(parts, padParts(rowAt(right, i).parts, rightWidth)...)
		out = append(out, row{parts: parts})
	}
	return out
}

// rowAt is the i-th row of rows, or a blank row past its end.
func rowAt(rows []row, i int) row {
	if i < 0 || i >= len(rows) {
		return row{}
	}
	return rows[i]
}

// padParts is parts cut to at most width cells, then padded with blanks to
// exactly width cells.
func padParts(parts []part, width int) []part {
	out := cutParts(parts, width)
	if pad := width - partsWidth(out); pad > 0 {
		out = append(out, part{strings.Repeat(" ", pad), ""})
	}
	return out
}

// cutParts keeps the longest prefix of parts that is at most width cells wide,
// cutting the piece that crosses the limit.
func cutParts(parts []part, width int) []part {
	out := make([]part, 0, len(parts))
	left := width
	for _, p := range parts {
		if left <= 0 {
			break
		}
		w := Cells(p.text)
		if w <= left {
			out = append(out, p)
			left -= w
			continue
		}
		out = append(out, part{cutCells(p.text, left), p.sgr})
		left = 0
	}
	return out
}

// cutPartsEll is cutParts, with "…" as the last cell of a cut piece when the
// parts do not fit. When the pieces kept fill the width exactly, the "…" has
// no cell of its own, so the last cell of those pieces makes it: otherwise the
// cut would be invisible.
func cutPartsEll(parts []part, width int) []part {
	if width <= 0 {
		return nil
	}
	if partsWidth(parts) <= width {
		return parts
	}
	out := make([]part, 0, len(parts))
	left := width
	for _, p := range parts {
		w := Cells(p.text)
		if w <= left {
			out = append(out, p)
			left -= w
			continue
		}
		if left > 0 {
			if text := cutCellsEll(p.text, left); text != "" {
				out = append(out, part{text, p.sgr})
			}
			break
		}
		var sgr string
		out, sgr = dropLastCell(out)
		out = append(out, part{"…", sgr})
		break
	}
	return out
}

// dropLastCell removes the last cell of parts, and the pieces after it that
// draw nothing, and returns the style of the cell it took.
func dropLastCell(parts []part) ([]part, string) {
	for i := len(parts) - 1; i >= 0; i-- {
		runes := []rune(parts[i].text)
		if len(runes) == 0 {
			continue
		}
		// A variation selector belongs to the rune before it, so both go.
		at := len(runes) - 1
		for at > 0 && cellWidth(runes[at]) == 0 {
			at--
		}
		if cellWidth(runes[at]) == 0 {
			continue
		}
		sgr := parts[i].sgr
		parts[i] = part{string(runes[:at]), sgr}
		parts = parts[:i+1]
		if parts[i].text == "" {
			parts = parts[:i]
		}
		return parts, sgr
	}
	return parts, ""
}

// plainText is the text of parts with their styles left out.
func plainText(parts []part) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.text)
	}
	return b.String()
}
