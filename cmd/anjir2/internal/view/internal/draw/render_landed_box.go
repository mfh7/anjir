package draw

import (
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The landed box lists the newest landings of Snapshot.Landed and, under them,
// the tasks that did not land because their brief had blocking gaps, each with
// the task relaunched in its place (Snapshot.Relaunched). A hand landing reads
// "by hand" (narrow "hand") with no review text, and every relaunch reads
// "(brief gaps)", because the ledger holds no gap count.

// landedSHASgr is the colour of a landing's commit.
const landedSHASgr = "\x1b[35m"

const (
	// landedReviewRoom is the cells of a wide row's review text: "review ok · "
	// and a model of 14 cells. A longer model is cut with "…".
	landedReviewRoom = 26
	// landedWideFixed is the cells of a wide row other than its task id and its
	// title: the time, the commit, the took column, the kind column, the
	// review room, and the five gaps of two cells between them.
	landedWideFixed = 5 + 7 + 5 + 9 + landedReviewRoom + 5*2
	// landedNarrowFixed is the same for a narrow row: the time, the commit, the
	// kind column and four gaps of one cell.
	landedNarrowFixed = 5 + 7 + 5 + 4
	// landedMinTitle is the narrowest title the wide form keeps; a box with
	// less room draws the narrow form.
	landedMinTitle = 20
	// landedIDMin is the task id column's least width, "T-570".
	landedIDMin = 5
	// landedDayWindow is how old a landing may be and still show its clock
	// time; an older one shows its date (MM-DD), so it cannot read as today.
	landedDayWindow = 24 * time.Hour
)

// landedBox is the landed box of a frame at width cells: its title, one row per
// landing, the relaunch row when a landing answered the brief gaps of a closed
// task, and its bottom border. The wide form is drawn when its title column
// keeps landedMinTitle cells, the narrow form otherwise. It returns nil when
// nothing landed or the box has no room for a title.
func landedBox(s board.Snapshot, width int, now time.Time) []row {
	if len(s.Landed) == 0 {
		return nil
	}
	inner := width - 4
	idW := landedIDMin
	for _, l := range s.Landed {
		idW = max(idW, Cells(l.Task))
	}
	wide := inner-landedWideFixed-idW >= landedMinTitle
	titleW := inner - landedNarrowFixed - idW
	if wide {
		titleW = inner - landedWideFixed - idW
	}
	if titleW < 1 {
		return nil
	}
	rows := []row{boxTop(landedTitle(s.LandedToday, wide), width, dim)}
	for _, l := range s.Landed {
		rows = append(rows, boxRow(landedParts(l, idW, titleW, wide, now), width, dim))
	}
	if len(s.Relaunched) > 0 {
		rows = append(rows, boxRow(relaunchParts(s.Relaunched, wide), width, dim))
	}
	return append(rows, boxBottom(width, dim))
}

// landedTitle is the box's title: "landed · N today, newest first" in the wide
// form and "landed · N today" in the narrow one; with nothing landed today,
// "landed · newest first" and "landed".
func landedTitle(today int, wide bool) []part {
	title := []part{{"landed", bold}}
	var note []string
	if today > 0 {
		note = append(note, strconv.Itoa(today)+" today")
	}
	if wide {
		note = append(note, "newest first")
	}
	if len(note) > 0 {
		title = append(title, part{" · " + strings.Join(note, ", "), dim})
	}
	return title
}

// landedParts is one landing's row content: time, task, commit, title, and in
// the wide form the time the task took, then "flow" or "by hand" ("hand"
// narrow), then the review text (wide only).
func landedParts(l board.Landing, idW, titleW int, wide bool, now time.Time) []part {
	gap := " "
	if wide {
		gap = "  "
	}
	parts := []part{
		{landedWhen(l.At, now) + gap, dim},
		{padCells(l.Task, idW) + gap, bold},
		{padCells(l.SHA, 7) + gap, landedSHASgr},
		{padCells(cutCellsEll(sanitize(l.Title), titleW), titleW) + gap, ""},
	}
	if wide {
		parts = append(parts, part{padCells(landedTook(l.Took), 5) + gap, dim})
	}
	kind, kindSgr := "flow", green
	if l.ByHand {
		kind, kindSgr = "hand", yellow
		if wide {
			kind = "by hand"
		}
	}
	if !wide {
		return append(parts, part{padCells(kind, 5), kindSgr})
	}
	parts = append(parts, part{padCells(kind, 9), kindSgr})
	if review := landedReview(l); review != "" {
		parts = append(parts, part{review, dim})
	}
	return parts
}

// landedWhen is a landing's time column: HH:MM when it landed within
// landedDayWindow of now, else MM-DD; five blanks when the time is unknown.
func landedWhen(at, now time.Time) string {
	if at.IsZero() {
		return "     "
	}
	at = at.In(now.Location())
	if now.Sub(at) < landedDayWindow {
		return at.Format("15:04")
	}
	return at.Format("01-02")
}

// landedReview is a wide row's review text: nothing for a hand landing,
// "one-shot" for a one-shot task, "review ok · <model>" or "review ok" when
// the newest code-review verdict was OK, else nothing.
func landedReview(l board.Landing) string {
	switch {
	case l.ByHand:
		return ""
	case l.Tier == "one-shot":
		return "one-shot"
	case l.ReviewOK && l.Reviewer != "":
		return "review ok · " + l.Reviewer
	case l.ReviewOK:
		return "review ok"
	}
	return ""
}

// relaunchParts is the relaunch row: "not landed", then each pair, "T-a →
// relaunched as T-b (brief gaps)" in the wide form and "T-a→T-b" in the narrow
// one, which ends with " (relaunched)". A row too long for the box is cut with
// "…".
func relaunchParts(rs []board.Relaunch, wide bool) []part {
	parts := []part{{"not landed  ", dim}}
	for i, r := range rs {
		if i > 0 {
			sep := "  "
			if wide {
				sep = "   "
			}
			parts = append(parts, part{sep, dim})
		}
		parts = append(parts, part{r.From, ""})
		if wide {
			parts = append(parts, part{" → relaunched as " + r.To + " (brief gaps)", dim})
		} else {
			parts = append(parts, part{"→" + r.To, dim})
		}
	}
	if !wide {
		parts = append(parts, part{" (relaunched)", dim})
	}
	return parts
}

// landedTook is a landing's took time in at most five cells: "" when it is
// unknown, ticketDur's form under 100 hours, and ">99h" from then on, so the
// kind and review columns never shift.
func landedTook(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d >= 100*time.Hour:
		return ">99h"
	}
	return ticketDur(d)
}
