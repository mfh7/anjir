package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The needs-you box stands in every frame with an open decision or a stopped
// task: right after the hold line and the stale marker and above the tickets or
// card box, at both widths. Its rows are the box's own (BL4b1/BL4b2) and take
// the pane's width, and the fit never drops one.

// TestNeedsFrameMatchesMockup: the frame's needs-you rows are the mockup's box,
// byte for byte: the Main and Busy boards at 110 and 60 columns, the box right
// under the fixed rows, then one blank, then the tickets box or the card box.
// The Busy board's ready task T-567 draws the heads-up box (BL4d2) right there,
// so its two cases see that box next; Main has nothing to watch.
func TestNeedsFrameMatchesMockup(t *testing.T) {
	mainBase := strings.Split(RenderView(mainTicketsSnap(), View{}, 110, 37, wideNow(), false), "\n")
	cases := []struct {
		name       string
		snap       board.Snapshot
		now        time.Time
		width      int
		height     int
		headLines  int // the fixed rows above the box
		golden     []string
		afterStart string
	}{
		{"main 110x37", needsMainSnap(), wideNow(), 110, 37, 3, mainNeedsGolden, "╭─ tickets"},
		{"main 60x44", needsMainSnap(), wideNow(), 60, 44, 4, narrowNeedsGolden, "╭─ tickets"},
		{"busy 110x52", needsBusySnap(), busyNow(), 110, 52, 3, busyNeedsGolden, "╭─ heads-up"},
		{"busy 60x74", needsBusySnap(), busyNow(), 60, 74, 4, busyNarrowNeedsGolden, "╭─ heads-up"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := strings.Split(RenderView(tc.snap, View{}, tc.width, tc.height, tc.now, false), "\n")
			at := tc.headLines
			if at+len(tc.golden)+2 > len(lines) {
				t.Fatalf("frame has %d lines, too few for the box at %d", len(lines), at)
			}
			if got := lines[at : at+len(tc.golden)]; !slices.Equal(got, tc.golden) {
				t.Errorf("the needs rows are not the golden\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
			}
			blank := lines[at+len(tc.golden)]
			if blank != "" {
				t.Errorf("line %d is not the blank under the box: %q", at+len(tc.golden), blank)
			}
			if next := lines[at+len(tc.golden)+1]; !strings.HasPrefix(next, tc.afterStart) {
				t.Errorf("the box follows the needs rows: line %d is %q, want a %q box",
					at+len(tc.golden)+1, next, tc.afterStart)
			}
		})
	}
	// The Main frame's rows above the box are the plain frame's: the stop data
	// changes no header and no count.
	lines := strings.Split(RenderView(needsMainSnap(), View{}, 110, 37, wideNow(), false), "\n")
	if got := lines[:3]; !slices.Equal(got, mainBase[:3]) {
		t.Errorf("the rows above the box changed\n got:\n%s\nwant:\n%s",
			strings.Join(got, "\n"), strings.Join(mainBase[:3], "\n"))
	}
}

// TestNeedsBoxNeverDropped: at every height the body holds every needs row, in
// order and adjacent; a body that gave up a detail row of the ticket box has no
// gap row left, because the gaps go first. A frame whose room holds the whole
// box draws all of it.
func TestNeedsBoxNeverDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		snap board.Snapshot
		now  time.Time
	}{
		{"main", needsMainSnap(), wideNow()},
		{"busy", needsBusySnap(), busyNow()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, width := range []int{110, 60} {
				box := needsBox(tc.snap, width, tc.now)
				for i := range box {
					box[i].full = true
				}
				want := plainBox(box)
				if len(want) == 0 {
					t.Fatalf("width %d: the board has no needs box", width)
				}
				tasks, _ := taskItems(tc.snap)
				var detailRows []string
				if tb := ticketsBox(tc.snap, tasks, width, tc.now, false); tb != nil {
					detailRows = dropTexts(tb)
				} else {
					detailRows = dropTexts(cardsBox(tc.snap, tasks, width, tc.now))
				}
				for height := 8; height <= 52; height++ {
					room := BodyRoom(tc.snap, width, height)
					body := bodyLines(tc.snap, width, tc.now, isCompact(height), "", room)
					got := plainBox(body)
					if rowSeqAt(got, want) < 0 {
						t.Fatalf("width %d, height %d (room %d): the body lacks the needs box\nbody:\n%s\nbox:\n%s",
							width, height, room, strings.Join(got, "\n"), strings.Join(want, "\n"))
					}
					dropped := len(detailRows) - countEach(got, detailRows)
					if dropped > 0 && slices.Contains(got, "") {
						t.Errorf("width %d, height %d (room %d): %d detail rows dropped but a gap row is left\nbody:\n%s",
							width, height, room, dropped, strings.Join(got, "\n"))
					}
					// A frame whose room holds the whole box draws every row of it.
					if room >= len(want) {
						frame := strings.Split(RenderView(tc.snap, View{}, width, height, tc.now, false), "\n")
						if at := rowSeqAt(frame, want); at < 0 {
							t.Errorf("width %d, height %d: the frame lacks the needs box\nframe:\n%s",
								width, height, strings.Join(frame, "\n"))
						}
					}
				}
			}
		})
	}
}

// dropTexts is the plain text of rows a fit may drop: the detail rows of a box
// or a card.
func dropTexts(rows []row) []string {
	var out []string
	for _, r := range rows {
		if r.drop == dropJoinRow {
			out = append(out, plainText(r.parts))
		}
	}
	return out
}

// rowSeqAt is the index of want's first row in got when want stands there
// adjacent and in order, -1 otherwise.
func rowSeqAt(got, want []string) int {
	if len(want) == 0 || len(want) > len(got) {
		return -1
	}
	for i := 0; i+len(want) <= len(got); i++ {
		if slices.Equal(got[i:i+len(want)], want) {
			return i
		}
	}
	return -1
}

// countEach is how many of the needles got holds, each occurrence counted once.
func countEach(got, needles []string) int {
	left := slices.Clone(got)
	n := 0
	for _, needle := range needles {
		i := slices.Index(left, needle)
		if i < 0 {
			continue
		}
		left = slices.Delete(left, i, i+1)
		n++
	}
	return n
}

// TestNeedsOnIdleBoard: a board with open decisions and no open task draws the
// needs box at every width, in the wide idle body and in the narrow one, right
// under the hold line when the watchdog holds the nudge. Questions are no
// longer a section of their own.
func TestNeedsOnIdleBoard(t *testing.T) {
	s := idleSnapshot()
	s.Questions = []string{
		"D-9 pick the release name",
		"D-10 ship on Friday or Monday",
	}
	s.Asked = []time.Time{frameNow().Add(-2*time.Minute - 3*time.Second), frameNow().Add(-3 * time.Hour)}
	for _, tc := range []struct {
		name          string
		width, height int
		answer        string
	}{
		{"110x30", 110, 30, `anjir2 decision answer D-9 "<answer>" --by user`},
		{"80x24", 80, 24, `anjir2 decision answer D-9 "<answer>" --by user`},
		{"60x30", 60, 30, `anjir2 decision answer D-9 "…" --by user`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := RenderView(s, View{}, tc.width, tc.height, frameNow(), false)
			for _, want := range []string{
				"! needs you ─ 2 decisions",
				"? D-9",
				"pick the release name",
				tc.answer,
				"? D-10",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("the frame lacks %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "Questions waiting for the user") {
				t.Errorf("the frame still draws the questions section:\n%s", out)
			}
			// The hold line stands right above the box.
			s.WatchdogState.IdleHeld = "manager pane focused (until 15:04)"
			held := strings.Split(RenderView(s, View{}, tc.width, tc.height, frameNow(), false), "\n")
			at := slices.IndexFunc(held, func(l string) bool { return strings.HasPrefix(l, "all-idle nudge held: ") })
			top := slices.IndexFunc(held, func(l string) bool { return strings.HasPrefix(l, "╭─ ! needs you") })
			if at < 0 || top < 0 {
				t.Fatalf("hold line %d or box top %d missing:\n%s", at, top, strings.Join(held, "\n"))
			}
			if at >= top {
				t.Errorf("the hold line is at %d and the box top at %d, want the line above the box", at, top)
			}
			for _, between := range held[at+1 : top] {
				if between != "" {
					t.Errorf("the line %q stands between the hold line and the box", between)
				}
			}
			s.WatchdogState.IdleHeld = ""
		})
	}
}
