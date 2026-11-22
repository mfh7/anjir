package draw

import (
	"strings"
	"testing"
)

// TestRenderViewGoldenFrames: the frames of frameSnapshot at three sizes, with
// the selection on a first, a middle and a last task, plain. The wide pane
// draws the tickets box and marks the selected task with ">" after its glyph;
// the 80-column pane keeps today's grid, marked with the two-cell gutter (the
// grid plus its gutter does not fit), and the compact one the by-name rows.
func TestRenderViewGoldenFrames(t *testing.T) {
	// The fixed lines above and below the body, per size. A wide frame has the
	// blank line under the strip above the body and only the footer below it.
	top := map[int][]string{
		100: {"ʕ•ᴥ•ʔ shop                                                                    watchdog ○ off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions",
			""},
		80: {"ʕ•ᴥ•ʔ shop                                                watchdog ○ off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions",
			""},
		60: {"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
			"seats ? mgr  ✗ arch  ● writer ×2  ○ reviewer"},
	}
	bottom := map[int][]string{
		100: {" ↑↓ select   enter details   esc back   q quit                                         board 100×40"},
		80:  {" ↑↓ select   enter details   esc back   q quit                      board 80×24"},
		60: {"landed  T-3 · T-2 · T-1   closed  T-5",
			"watchdog: running (heartbeat 12s ago)"},
	}
	boxRows := func(sel int) []string {
		// A plain frame marks the selected task with ">" after its glyph; the
		// box keeps its columns and its width.
		mark := func(i int) string {
			if i == sel {
				return ">"
			}
			return " "
		}
		return []string{
			"╭─ tickets · 3 open ───────────────────────────────────────────────────────────────────────────────╮",
			"│   task  title                   brief    write    test     review    fix   verify land     total │",
			"│ ■" + mark(0) + "T-4   fix the login           –        ✓        ✓        ✓         –     ■      ·         5m09 │",
			"│ ▸" + mark(1) + "T-6   add the board           –        ✓        ▸        –         –     –      ·         1m09 │",
			"│         now   code-writer · pi qwen                                                              │",
			"│ ▸" + mark(2) + "T-7   tidy the ledger notes … –        ▸        ·        ·         –     –      ·         0m29 │",
			"│         now   code-writer · opencode nemotron                                                    │",
			"│                                                                                                  │",
			"│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per st… │",
			"╰──────────────────────────────────────────────────────────────────────────────────────────────────╯",
		}
	}
	narrowRows := func(sel int, cut bool) []string {
		mark := func(i int) string {
			if i == sel {
				return "> "
			}
			return "  "
		}
		t7 := "T-7 ▸ write   tidy the ledger notes and the board docs for the next r…  0m29s"
		j4 := "      └ stopped: verify: blocking, the retry never clears the session"
		if cut {
			// The 60-column rows: the title and the stopped reason are cut.
			t7 = "T-7 ▸ write   tidy the ledger notes and the board…  0m29s"
			j4 = "      └ stopped: verify: blocking, the retry never clears …"
		}
		t7 = mark(2) + t7
		return []string{
			mark(0) + "T-4 ✗ verify  fix the login" + padTo(mark(0)+"T-4 ✗ verify  fix the login", cut) + "5m09s",
			j4,
			mark(1) + "T-6 ▸ test    add the board" + padTo(mark(1)+"T-6 ▸ test    add the board", cut) + "1m09s",
			"      └ code-writer pi/qwen · test running",
			t7,
			"      └ code-writer opencode/nemotron · writing",
		}
	}
	for _, tc := range []struct {
		name          string
		width, height int
		sel           string
		selIdx        int
		cut           bool
	}{
		{"100x40 first", 100, 40, "T-4", 0, false},
		{"100x40 middle", 100, 40, "T-6", 1, false},
		{"100x40 last", 100, 40, "T-7", 2, false},
		{"80x24 first", 80, 24, "T-4", 0, false},
		{"80x24 middle", 80, 24, "T-6", 1, false},
		{"80x24 last", 80, 24, "T-7", 2, false},
		{"60x14 first", 60, 14, "T-4", 0, true},
		{"60x14 middle", 60, 14, "T-6", 1, true},
		{"60x14 last", 60, 14, "T-7", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body []string
			if tc.width == 100 {
				body = boxRows(tc.selIdx)
			} else {
				body = narrowRows(tc.selIdx, tc.cut)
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

// padTo pads head with spaces so the row's time lands at the end: the row is
// cut to width-1 runes.
func padTo(head string, cut bool) string {
	n := 79 // the 80-column rows are cut to 79 runes
	if cut {
		n = 59
	}
	pad := n - len([]rune(head)) - len([]rune("5m09s"))
	return strings.Repeat(" ", pad)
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
