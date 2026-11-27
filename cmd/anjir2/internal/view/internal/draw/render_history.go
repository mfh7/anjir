package draw

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// historyWhenCells is the width of a history row's time, "2006-01-02 15:04".
const historyWhenCells = 16

// historyCols is the width of the task id and review columns of the history.
type historyCols struct{ id, review int }

// RenderHistory draws one frame of the history view: a box of every landing
// of s.History, newest first, one row each (time, task, commit, took, review,
// title), the selected one marked "▶" and, with color on, in reverse video;
// its bottom border names the selected row and the count; then the footer of
// keys. Times are shown in now's zone. A width below 1 means 80, a height below
// 1 means 24; the frame never has more than height rows.
func RenderHistory(s board.Snapshot, v View, width, height int, now time.Time, color bool) string {
	if width < 1 {
		width = 80
	}
	height = normHeight(height)
	room := HistoryRoom(height)
	n := len(s.History)
	sel, top := historyPlace(v.HistSel, v.HistTop, n, room)
	cols := historyCols{id: landedIDMin}
	for _, l := range s.History {
		cols.id = max(cols.id, Cells(l.Task))
		cols.review = max(cols.review, Cells(historyReview(l)))
	}
	rows := []row{boxTop(historyTitle(n), width, dim)}
	if n == 0 {
		rows = append(rows, boxRow([]part{{"nothing landed yet", dim}}, width, dim))
	}
	for i := top; i < min(top+room, n); i++ {
		r := boxRow(historyParts(s.History[i], cols, now), width, dim)
		if i == sel {
			r.parts[0].text = "│▶"
			if color {
				r.parts = reversedBox(r.parts)
			}
		}
		rows = append(rows, r)
	}
	for len(rows) < room+1 {
		rows = append(rows, boxRow(nil, width, dim))
	}
	rows = append(rows, historyBottom(sel, n, width))
	out := make([]string, 0, height)
	for _, r := range rows {
		out = append(out, fit(r.parts, width, color))
	}
	out = append(out, fit(historyFooter(v.CanDetail), LineWidth(width), color))
	return strings.Join(out[:min(len(out), height)], "\n")
}

// historyTitle is the box's title: "landed history · N landings, newest first".
func historyTitle(n int) []part {
	noun := "landings"
	if n == 1 {
		noun = "landing"
	}
	return []part{{"landed history", bold}, {fmt.Sprintf(" · %d %s, newest first", n, noun), dim}}
}

// historyParts is one landing's row content, two blanks between columns: the
// date and time, the task, the commit, the time it took, the review text when
// any landing has one, then the title, which boxRow cuts with "…".
func historyParts(l board.Landing, cols historyCols, now time.Time) []part {
	when := strings.Repeat(" ", historyWhenCells)
	if !l.At.IsZero() {
		when = l.At.In(now.Location()).Format("2006-01-02 15:04")
	}
	parts := []part{
		{when + "  ", dim},
		{padCells(l.Task, cols.id) + "  ", bold},
		{padCells(l.SHA, 7) + "  ", landedSHASgr},
		{padCells(landedTook(l.Took), 5) + "  ", dim},
	}
	if cols.review > 0 {
		parts = append(parts, part{padCells(historyReview(l), cols.review) + "  ", dim})
	}
	return append(parts, part{sanitize(l.Title), ""})
}

// historyReview is a landing's review text: "by hand" for a hand landing,
// "one-shot" for a one-shot task, "ok <model>" (the model without its
// provider) or "ok" when the newest code-review verdict was OK, else nothing.
func historyReview(l board.Landing) string {
	switch {
	case l.ByHand:
		return "by hand"
	case l.Tier == "one-shot":
		return "one-shot"
	case l.ReviewOK && l.Reviewer != "":
		return "ok " + l.Reviewer[strings.LastIndex(l.Reviewer, "/")+1:]
	case l.ReviewOK:
		return "ok"
	}
	return ""
}

// historyBottom is the box's bottom border with " <sel+1> of <n> " in its
// middle; with no landing, or no room for the label, a plain border.
func historyBottom(sel, n, width int) row {
	label := fmt.Sprintf(" %d of %d ", sel+1, n)
	fill := width - 2 - Cells(label)
	if n == 0 || fill < 2 {
		return boxBottom(width, dim)
	}
	left := fill / 2
	return row{parts: []part{{"╰" + strings.Repeat("─", left) + label + strings.Repeat("─", fill-left) + "╯", dim}}}
}

// historyFooter is the key hints of the history view; "enter details" only
// when a DetailFunc is set.
func historyFooter(canDetail bool) []part {
	keys := []string{"↑↓ select", "PgUp/PgDn page", "Home/End"}
	if canDetail {
		keys = append(keys, "enter details")
	}
	keys = append(keys, "esc close", "q quit")
	return []part{{" " + strings.Join(keys, strings.Repeat(" ", footerGap)), dim}}
}
