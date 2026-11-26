package draw

import (
	"strings"
	"testing"
)

// TestRenderViewGoldenFrames: the frames of frameSnapshot at three sizes, with
// the selection on a first, a middle and a last task, plain. The 100-column pane
// draws the needs-you box of T-4, one blank, the tickets box, one blank and the
// seats box at its own width, and marks the selected task with ">" after its
// glyph; the 80-column one draws the needs box on the narrow ticket card box,
// because the fit gives up the gaps and then the seats box to keep the cards, and
// marks the selected task the same way; the compact 60-column one draws the
// two-line header, the narrow count strip, the narrow needs box and the narrow
// ticket card box with the same mark, and its room shows the body from the
// selection's Top: the card box gives up the room's rows above its bottom border,
// and Top moves down by the needs box's six rows.
func TestRenderViewGoldenFrames(t *testing.T) {
	// The fixed lines above and below the body, per size. A wide frame has the
	// blank line under the strip above the body and only the footer below it; a
	// narrow frame has its two header lines and its strip above the body and the
	// narrow footer below it. The wide strips carry the zero odd-output count of
	// BL4d2 after the open-decision count.
	top := map[int][]string{
		100: {"ʕ•ᴥ•ʔ AnjiR! shop                                                             watchdog ○ off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			""},
		80: {"ʕ•ᴥ•ʔ AnjiR! shop                                         watchdog ○ off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			""},
		60: {"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
			"watchdog ○ off",
			" NEEDS YOU 1    ▸ 2 running"},
	}
	bottom := map[int][]string{
		100: {" ↑↓ select   enter details   esc back   q quit                                         board 100×40"},
		80:  {" ↑↓ select   enter details   esc back   q quit                      board 80×24"},
		60:  {" ↑↓ select  enter details  q quit                     60×14"},
	}
	// needsRows is the needs-you box of the stopped T-4, four rows at 100 and 80
	// columns and six at 60, right under the fixed rows above the body.
	needsRows := func(width int) []string {
		return plainBox(needsBox(frameSnapshot(), width, frameNow()))
	}
	// mark is the plain frame's mark of the selected task: ">" after the row's
	// glyph, which keeps the box's columns.
	mark := func(sel, i int) string {
		if i == sel {
			return ">"
		}
		return " "
	}
	boxRows := func(sel int) []string {
		return []string{
			"╭─ tickets · 3 open ───────────────────────────────────────────────────────────────────────────────╮",
			"│   task  title                   brief    write    test     review    fix   verify land     total │",
			"│ ■" + mark(sel, 0) + "T-4   fix the login           –        ✓        ✓        ✓         –     ■      ·         5m09 │",
			"│ ▸" + mark(sel, 1) + "T-6   add the board           –        ✓        ▸        –         –     –      ·         1m09 │",
			"│         now   code-writer · pi qwen                                                              │",
			"│ ▸" + mark(sel, 2) + "T-7   tidy the ledger notes … –        ▸        ·        ·         –     –      ·         0m29 │",
			"│         now   code-writer · opencode nemotron                                                    │",
			"│                                                                                                  │",
			"│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per st… │",
			"╰──────────────────────────────────────────────────────────────────────────────────────────────────╯",
		}
	}
	cardRows := func(sel int) []string {
		return []string{
			"╭─ tickets · 3 open ───────────────────────────────────────────────────────────╮",
			"│ ■" + mark(sel, 0) + "T-4   verify stopped                                                  5m09 │",
			"│   fix the login                                                              │",
			"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·                            │",
			"│ ▸" + mark(sel, 1) + "T-6   test                                                            1m09 │",
			"│   add the board                                                              │",
			"│   write ✓ › test ▸ › land ·                                                  │",
			"│   now  code-writer · qwen                                                    │",
			"│ ▸" + mark(sel, 2) + "T-7   write                                                           0m29 │",
			"│   tidy the ledger notes and the board docs for the next release              │",
			"│   write ▸ › test · › review · › land ·                                       │",
			"│   now  code-writer · nemotron                                                │",
			"╰──────────────────────────────────────────────────────────────────────────────╯",
		}
	}
	narrowRows := func(sel int) []string {
		return []string{
			"╭─ tickets · 3 open ───────────────────────────────────────╮",
			"│ ■" + mark(sel, 0) + "T-4   verify stopped                              5m09 │",
			"│   fix the login                                          │",
			"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·        │",
			"│ ▸" + mark(sel, 1) + "T-6   test                                        1m09 │",
			"│   add the board                                          │",
			"│   write ✓ › test ▸ › land ·                              │",
			"│ ▸" + mark(sel, 2) + "T-7   write                                       0m29 │",
			"│   tidy the ledger notes and the board docs for the next… │",
			"│   write ▸ › test · › review · › land ·                   │",
			"╰──────────────────────────────────────────────────────────╯",
		}
	}
	// seatRows is the seats box the 100-column frame ends with: the team's five
	// rows at the box's own width, 50 cells, because half of the pane is one cell
	// narrower and the title stays short.
	seatRows := func() []string {
		return plainBox(seatsBox(frameSnapshot(), 50, false, true))
	}
	for _, tc := range []struct {
		name          string
		width, height int
		sel           string
		selIdx        int
	}{
		{"100x40 first", 100, 40, "T-4", 0},
		{"100x40 middle", 100, 40, "T-6", 1},
		{"100x40 last", 100, 40, "T-7", 2},
		{"80x24 first", 80, 24, "T-4", 0},
		{"80x24 middle", 80, 24, "T-6", 1},
		{"80x24 last", 80, 24, "T-7", 2},
		{"60x14 first", 60, 14, "T-4", 0},
		{"60x14 middle", 60, 14, "T-6", 1},
		{"60x14 last", 60, 14, "T-7", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body []string
			switch tc.width {
			case 100:
				body = needsRows(tc.width)
				body = append(body, "")
				body = append(body, boxRows(tc.selIdx)...)
				body = append(body, "")
				body = append(body, seatRows()...)
			case 80:
				// The fit gives both gaps and the seats box up at this height,
				// so the needs box sits right on the card box.
				body = needsRows(tc.width)
				body = append(body, cardRows(tc.selIdx)...)
			default:
				// The needs box's six rows over the card box are longer than the
				// ten-row room, and the card box's bottom border gives way first:
				// the body is shown from Top, 0 for T-4, 3 for T-6 and 7 for T-7.
				full := needsRows(tc.width)
				full = append(full, narrowRows(tc.selIdx)...)
				top := 0
				switch tc.selIdx {
				case 1:
					top = 3
				case 2:
					top = 7
				}
				body = full[top : top+BodyRoom(frameSnapshot(), tc.width, tc.height)]
			}
			var want []string
			want = append(want, top[tc.width]...)
			want = append(want, body...)
			want = append(want, bottom[tc.width]...)
			got := RenderView(frameSnapshot(), View{Selected: tc.sel}, tc.width, tc.height, frameNow(), false)
			if w := strings.Join(want, "\n"); got != w {
				t.Errorf("frame mismatch\n got:\n%s\nwant:\n%s", got, w)
			}
		})
	}
}

// TestRenderViewStaleSelectionNotMarked: a selection the frame does not show (a
// finished task that only the landed line names, or an id that is not in the
// snapshot) marks no row.
func TestRenderViewStaleSelectionNotMarked(t *testing.T) {
	s := frameSnapshot()
	for _, tc := range []struct {
		sel           string
		width, height int
	}{{"T-5", 60, 14}, {"T-99", 100, 40}} {
		got := RenderView(s, View{Selected: tc.sel}, tc.width, tc.height, frameNow(), false)
		if strings.Contains(got, "> ") {
			t.Errorf("%s at %dx%d: a row is marked:\n%s", tc.sel, tc.width, tc.height, got)
		}
	}
}
