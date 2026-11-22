package draw

import (
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/board"
)

// fitStep is where a section sits in the fit order of a wide frame. A frame
// that is too short gives up rows in this order: the gaps, the landed content
// rows, the providers, the seats, the detail rows. A keep section gives up
// nothing but its detail rows.
type fitStep int

const (
	stepKeep fitStep = iota
	stepLanded
	stepProviders
	stepSeats
	stepDetail
)

// section is one block of a wide frame: a box or a group of rows, its borders
// included, with the fit step that may drop it. gap puts one blank row above
// the section, but never above the first one. A row with drop dropJoinRow is a
// detail row of its section. A seats and providers pair is one section: its
// left half is stepSeats, its right half stepProviders, and the pair is built
// with boxPair.
type section struct {
	rows []row
	step fitStep
	gap  bool
}

// fitSections joins the sections and gives up rows until the result is at most
// budget rows, in the order of the approved mockup's fit note: the gaps one at
// a time from the bottom up, then the landed content rows from the bottom, then
// the providers, then the seats, then the detail rows, lowest task id first. It
// stops as soon as the frame fits. A keep section never loses a row that is not
// a detail row, so the result may still be longer than budget and the caller
// scrolls it as before.
func fitSections(secs []section, budget int) []row {
	work := make([]section, len(secs))
	for i, s := range secs {
		work[i] = section{rows: slices.Clone(s.rows), step: s.step, gap: s.gap}
	}
	for sectionRows(work) > budget {
		switch {
		case dropOneGap(work):
		case dropOneLandedRow(work):
		case dropProvidersHalf(work):
		case dropOneSeatsBox(work):
		case dropOneDetailRow(work):
		default:
			return joinSections(work)
		}
	}
	return joinSections(work)
}

// joinSections draws the sections the fit left, each with its gap row above it
// when it is not the first one that is drawn.
func joinSections(secs []section) []row {
	var out []row
	for _, s := range secs {
		if len(s.rows) == 0 {
			continue
		}
		if len(out) > 0 && s.gap {
			out = append(out, row{})
		}
		out = append(out, s.rows...)
	}
	return out
}

// sectionRows is the number of rows the sections draw, gap rows included.
func sectionRows(secs []section) int {
	n := 0
	drawn := false
	for _, s := range secs {
		if len(s.rows) == 0 {
			continue
		}
		if drawn && s.gap {
			n++
		}
		n += len(s.rows)
		drawn = true
	}
	return n
}

// dropOneGap gives up the lowest gap of the frame. A blank row holds no
// information, so it goes before any information row.
func dropOneGap(secs []section) bool {
	for i := len(secs) - 1; i > 0; i-- {
		if len(secs[i].rows) > 0 && secs[i].gap {
			secs[i].gap = false
			return true
		}
	}
	return false
}

// dropOneLandedRow gives up the lowest content row of the lowest landed box.
// The row after the last content row takes the borders with it: a box with no
// content keeps no top and no bottom.
func dropOneLandedRow(secs []section) bool {
	for i := len(secs) - 1; i >= 0; i-- {
		if secs[i].step != stepLanded || len(secs[i].rows) == 0 {
			continue
		}
		rows := secs[i].rows
		first, last := boxContentRange(rows)
		switch {
		case last-first <= 1:
			secs[i].rows = nil
		default:
			secs[i].rows = slices.Delete(rows, last-1, last)
		}
		return true
	}
	return false
}

// boxContentRange is the half-open range of the content rows of a box whose
// first and last rows are borders, or of every row when they are not.
func boxContentRange(rows []row) (first, last int) {
	if len(rows) < 2 {
		return 0, len(rows)
	}
	first, last = 0, len(rows)
	if strings.HasPrefix(rowText(rows[0]), "╭") {
		first = 1
	}
	if strings.HasPrefix(rowText(rows[len(rows)-1]), "╰") {
		last--
	}
	return first, last
}

// dropProvidersHalf gives up the providers of the lowest pair, or the lowest
// stacked providers section whole. The seats box keeps its width and the pair
// becomes as tall as the seats box.
func dropProvidersHalf(secs []section) bool {
	for i := len(secs) - 1; i >= 0; i-- {
		if secs[i].step == stepKeep || len(secs[i].rows) == 0 {
			continue
		}
		if w, ok := pairLeftWidth(secs[i].rows); ok {
			secs[i].rows = leftHalf(secs[i].rows, w)
			secs[i].step = stepSeats
			return true
		}
		if secs[i].step == stepProviders {
			secs[i].rows = nil
			return true
		}
	}
	return false
}

// pairLeftWidth is the width of the left box of a pair, from the two top
// borders of its first row.
func pairLeftWidth(rows []row) (int, bool) {
	if len(rows) < 2 {
		return 0, false
	}
	top := rowText(rows[0])
	if !strings.HasPrefix(top, "╭") {
		return 0, false
	}
	i := strings.Index(top, "╮")
	if i < 0 || !strings.HasPrefix(top[i+len("╮"):], "  ╭") {
		return 0, false
	}
	return Cells(top[:i]) + 1, true
}

// leftHalf keeps the left box of a pair: every row cut to the left box's width,
// up to and including the left box's own bottom border, so the pair is as tall
// as the seats box and no padding row is left.
func leftHalf(rows []row, width int) []row {
	out := make([]row, 0, len(rows))
	for _, r := range rows {
		parts := padParts(r.parts, width)
		out = append(out, row{parts: parts})
		if strings.HasPrefix(plainText(parts), "╰") {
			break
		}
	}
	return out
}

// dropOneSeatsBox gives up the lowest seats box whole: the box keeps its width
// and leaves the frame in one piece.
func dropOneSeatsBox(secs []section) bool {
	for i := len(secs) - 1; i >= 0; i-- {
		if secs[i].step == stepSeats && len(secs[i].rows) > 0 {
			secs[i].rows = nil
			return true
		}
	}
	return false
}

// dropOneDetailRow gives up one detail row, the one of the lowest task id
// whichever section holds it. A row is a detail row only when its own drop is
// dropJoinRow: the borders of a stepDetail box have no id, and dropping them
// would break the box.
func dropOneDetailRow(secs []section) bool {
	bestSec, bestRow := -1, -1
	for si, s := range secs {
		for ri, r := range s.rows {
			if r.drop != dropJoinRow {
				continue
			}
			if bestSec < 0 || board.IDCmp(r.id, secs[bestSec].rows[bestRow].id) < 0 {
				bestSec, bestRow = si, ri
			}
		}
	}
	if bestSec < 0 {
		return false
	}
	secs[bestSec].rows = slices.Delete(secs[bestSec].rows, bestRow, bestRow+1)
	return true
}

// rowText is the text of a row with the styles left out.
func rowText(r row) string {
	return plainText(r.parts)
}
