package draw

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// nowBoldGreen is the style of the now box's title and its check mark.
const nowBoldGreen = "\x1b[1;32m"

// nowBox is the now box of an idle wide frame with nothing to ask and nothing
// to watch: the quiet line, the newest landing when one is known, and where the
// next ticket starts. Its first line says that nothing waits, so the caller
// draws it only on a board with no open task, no needs row, no heads-up row
// and no seat wait.
func nowBox(s board.Snapshot, width int, now time.Time) []row {
	rows := []row{
		boxTop([]part{{"now", nowBoldGreen}}, width, green),
		boxRow([]part{
			{"✓ ", nowBoldGreen},
			{"All quiet.", bold},
			{" No ticket runs, none is stopped, no decision waits for you.", ""},
		}, width, green),
	}
	if len(s.Landed) > 0 {
		rows = append(rows, boxRow(nowLanding(s.Landed[0], now), width, green))
	}
	return append(rows,
		boxRow([]part{{"  start the next one from the manager pane; this board updates every second", dim}}, width, green),
		boxBottom(width, green))
}

// nowLanding is the now box's landing line: "last landing <age> ago: ", the
// task, its commit, its title, then " · flow" or " · by hand" and the landed
// box's review text with no dot after "review ok", as the Idle frame draws it.
// A landing with no known time reads "last landing: ".
func nowLanding(l board.Landing, now time.Time) []part {
	head := "  last landing: "
	if age := needsAge(l.At, now); age != "" {
		head = "  last landing " + age + ": "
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
