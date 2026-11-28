package draw

import (
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// nowBoldGreen is the style of the now box's title and its check mark.
const nowBoldGreen = "\x1b[1;32m"

// nowStart is the now box's last line; a narrow box breaks it into these two
// rows, as the approved 60-column frame draws it (D-1253).
var nowStart = []string{"start the next one from the manager pane; this", "board updates every second"}

// nowBox is the now box of an idle frame with nothing to ask and nothing to
// watch: the quiet line, one line per busy seat (nowBusy), the newest landing
// when one is known, and where the next ticket starts. While a seat is busy the
// quiet line reads "● Seats at work." instead of "✓ All quiet." (D-1668). Its first line says that nothing waits, so the caller
// draws it only on a board with no open task, no needs row, no heads-up row
// and no seat wait. A wide box draws each line on one row, except the landing,
// whose title goes on its own rows under it (nowLandingRows); a narrow one
// wraps them (nowWrap).
func nowBox(s board.Snapshot, width int, now time.Time) []row {
	quiet := []part{{"All quiet.", bold}, {" No ticket runs, none is stopped, no decision waits for you.", ""}}
	mark := part{"✓ ", nowBoldGreen}
	busy := nowBusy(s.Team, now)
	if len(busy) > 0 {
		mark, quiet[0].text = part{"● ", nowBoldGreen}, "Seats at work."
	}
	rows := []row{boxTop([]part{{"now", nowBoldGreen}}, width, green)}
	if width >= wideWidth {
		rows = append(rows, boxRow(slices.Concat([]part{mark}, quiet), width, green))
		for _, b := range busy {
			rows = append(rows, boxRow(slices.Concat([]part{{"  ", ""}}, b), width, green))
		}
		if len(s.Landed) > 0 {
			for _, l := range nowLandingRows(s.Landed[0], width-4, now) {
				rows = append(rows, boxRow(l, width, green))
			}
		}
		rows = append(rows, boxRow([]part{{"  " + strings.Join(nowStart, " "), dim}}, width, green))
		return append(rows, boxBottom(width, green))
	}
	inner := width - 4
	lines := nowWrap(mark, quiet, inner)
	for _, b := range busy {
		lines = append(lines, nowWrap(part{"  ", ""}, b, inner)...)
	}
	if len(s.Landed) > 0 {
		lines = append(lines, nowWrap(part{"  ", ""}, nowLanding(s.Landed[0], now), inner)...)
	}
	for _, piece := range nowStart {
		lines = append(lines, nowWrap(part{"  ", ""}, []part{{piece, dim}}, inner)...)
	}
	for _, l := range lines {
		rows = append(rows, boxRow(l, width, green))
	}
	return append(rows, boxBottom(width, green))
}

// nowBusy is one line for each busy manager or architect of team, in team
// order (requirement 2 of BOARDBUSY). A manager that is only working is the
// user's own conversation and makes no line (D-1684). Only an activity has a
// start time, so no other line names a duration.
func nowBusy(team []board.Member, now time.Time) [][]part {
	var out [][]part
	for _, m := range team {
		if m.Role != board.RoleManager && m.Role != board.RoleArchitect {
			continue
		}
		seat := part{sanitize(m.Seat), bold}
		switch state := memberState(m); {
		case m.Activity != "":
			// The colon stays in the part before the activity: the narrow wrap
			// also splits words at part borders.
			head := " running:"
			if age := strings.TrimSuffix(needsAge(m.ActivitySince, now), " ago"); age != "" {
				head = " running " + age + ":"
			}
			out = append(out, []part{seat, {head, ""}, {" " + sanitize(m.Activity), ""}})
		case state == "working" && m.Role == board.RoleArchitect:
			out = append(out, []part{seat, {" working", ""}})
		case state == "waiting (bg)":
			text := " waits on a background job"
			if m.Background != "" {
				text += ": " + sanitize(m.Background)
			}
			out = append(out, []part{seat, {text, ""}})
		}
	}
	return out
}

// nowWrap lays the words of parts out in rows of at most inner cells: the first
// row starts with lead, every other row with two blanks. Each word keeps its
// part's style, and a quoted phrase within one part ("odd run-pane action")
// stays one word. A word wider than a row is left to boxRow's cut.
func nowWrap(lead part, parts []part, inner int) [][]part {
	rows := [][]part{{lead}}
	used := Cells(lead.text)
	for i, w := range nowWords(parts) {
		n := Cells(w.text)
		last := len(rows) - 1
		switch {
		case i == 0:
		case used+1+n > inner:
			rows = append(rows, []part{{"  ", ""}})
			last, used = last+1, 2
		default:
			rows[last] = append(rows[last], part{" ", w.sgr})
			used++
		}
		rows[last] = append(rows[last], w)
		used += n
	}
	return rows
}

// nowWords is the words of parts, split at blanks, each with its part's style;
// a word that opens a quote takes the words of its part up to the one that
// closes it.
func nowWords(parts []part) []part {
	var words []part
	for _, p := range parts {
		open := false
		for _, f := range strings.Fields(p.text) {
			if open {
				words[len(words)-1].text += " " + f
				open = !strings.HasSuffix(f, `"`)
				continue
			}
			words = append(words, part{f, p.sgr})
			open = strings.HasPrefix(f, `"`) && (f == `"` || !strings.HasSuffix(f, `"`))
		}
	}
	return words
}

// nowLanding is a narrow now box's landing line: "last landing <age> ago: ",
// the task, its commit, its title, then " · flow" or " · by hand" and the
// landed box's review text with no dot after "review ok", as the approved
// 60-column frame draws it (D-1253).
// A landing with no known time reads "last landing: ".
func nowLanding(l board.Landing, now time.Time) []part {
	head := "last landing: "
	if age := needsAge(l.At, now); age != "" {
		head = "last landing " + age + ": "
	}
	kind := "flow"
	if l.ByHand {
		kind = "by hand"
	}
	tail := " · " + kind
	if review := landedReview(l); review != "" {
		tail += " · " + strings.Replace(review, "review ok · ", "review ok ", 1)
	}
	return []part{
		{head, dim},
		{sanitize(l.Task), bold},
		{" " + sanitize(l.SHA), landedSHASgr},
		{" " + sanitize(l.Title), ""},
		{tail, dim},
	}
}

// nowTitleRows is how many rows the title of a wide box's landing may take;
// boxRow cuts the last one with "…".
const nowTitleRows = 2

// nowLandingRows is a wide box's landing, as the approved mockup draws it
// (msgs/BOARDCUT-mockup-architect.md, Proposal B): "last landing <age> ago: ",
// the task and its commit on one row, then the title under it, indented four
// blanks and wrapped at blanks onto at most nowTitleRows rows of inner cells;
// the words left over join the last row, which boxRow cuts with "…". The
// landed box below names the kind and the review, so this form leaves them
// out. A landing with no known time reads "last landing: ".
func nowLandingRows(l board.Landing, inner int, now time.Time) [][]part {
	head := "last landing: "
	if age := needsAge(l.At, now); age != "" {
		head = "last landing " + age + ": "
	}
	rows := [][]part{{{"  " + head, dim}, {sanitize(l.Task), bold}, {" " + sanitize(l.SHA), landedSHASgr}}}
	var lines []string
	for _, w := range strings.Fields(sanitize(l.Title)) {
		last := len(lines) - 1
		switch {
		case last < 0:
			lines = append(lines, w)
		case last < nowTitleRows-1 && 4+Cells(lines[last])+1+Cells(w) > inner:
			lines = append(lines, w)
		default:
			lines[last] += " " + w
		}
	}
	for _, line := range lines {
		rows = append(rows, []part{{"    " + line, ""}})
	}
	return rows
}
