package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The goldens of this file come from the D-628 mockup's Main frame, through the
// extractor command of the BL2a brief (run 2026-11-22):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && for f in Main Idle Busy; do
//	python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys; r=[l.rstrip('\n')[4:-1]
//	for l in sys.stdin]; a,_,b=r[0].partition(' · in sync* · clean*'); b=b.lstrip(' ');
//	print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); print(repr(r[1].rstrip()));
//	print(repr(r[-1].rstrip()))"; done
//
// Its first output line was the header, its second the strip, the odd-output
// count included, and its third the footer without its trailing blank. The
// header line was the mockup's without the BL7b "in sync" and "clean" items,
// which the extractor cut out at their annotation stars; BL7b restored them as
// read-only facts, and D-1195 replaced them again with the icon form. The blank
// third row of the frame is the mockup's L3. The header row is the mockup's with
// "AnjiR! " after the bear and 7 blanks fewer in the padding: the mockup drew
// the bear and the repository without the letters, and D-846/D-57 put the
// coloured logo back in the first row.

// TestWideFrameMockupRows: the Main frame's first three rows and its last row
// equal the mockup's, at 110 by 37 and with the pane in the footer's tag. The
// header, the strip and the footer are the golden command's Main lines, the
// header with the logo's "AnjiR! " after the bear (D-846, D-57); the blank row
// under the strip is the mockup's L3. header row: icon form, D-1195 replaces the
// D-628 mockup's words.
func TestWideFrameMockupRows(t *testing.T) {
	lines := strings.Split(RenderView(withSync(mainStripSnap()), View{Pane: "w8:p94"}, 110, 37, wideNow(), false), "\n")
	if len(lines) < 4 {
		t.Fatalf("frame of %d lines:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	for _, tc := range []struct {
		row  int
		want string
	}{
		{0, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                            ✓ test   🐕 ●   💾 32G   05:41"},
		{1, " NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output   ✓ 7 landed today"},
		{2, ""},
		{len(lines) - 1, " ↑↓ select   enter details   h history   esc back   q quit                              board w8:p94 · 110×37"},
	} {
		if lines[tc.row] != tc.want {
			t.Errorf("row %d\n got: %q\nwant: %q", tc.row, lines[tc.row], tc.want)
		}
	}
}

// queuedSnapshot is frameSnapshot with twelve more working tasks, T-10 to T-21,
// each with its own "└" row: the body is longer than any full frame.
func queuedSnapshot() board.Snapshot {
	s := frameSnapshot()
	working := s.Groups[1]
	for i := 10; i <= 21; i++ {
		working.Items = append(working.Items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "queued", Tier: "one-shot", Status: "working",
			Created: at(14, 0, 0), Run: "code-writer pi / qwen",
			Stages: []board.Stage{{Name: "write", State: board.StateActive}},
		})
	}
	s.Groups[1] = working
	return s
}

// taskIDs is the ids of the board's tasks in display order.
func taskIDs(s board.Snapshot) []string {
	tasks, _ := taskItems(s)
	ids := make([]string, 0, len(tasks))
	for _, it := range tasks {
		ids = append(ids, it.ID)
	}
	return ids
}

// boxDetailIDs are the ids of the detail rows of a wide body, in drawn order.
func boxDetailIDs(body []row) []string {
	var ids []string
	for _, r := range body {
		if r.drop == dropJoinRow {
			ids = append(ids, r.id)
		}
	}
	return ids
}

// TestWideFrameDropsDetailRowsFirst: a wide frame too short for its box gives up
// the detail rows of the lowest task ids first and keeps every task row: a
// detail row is drawn only when every detail row of a higher task id is drawn.
// The needs-you box of T-4 takes four body rows above the box, so the heights
// below are the ones whose room still reaches the rows they pin.
func TestWideFrameDropsDetailRowsFirst(t *testing.T) {
	// (i) frameSnapshot at 100 columns: the needs box of T-4 stands above the
	// box, and the box is the top and bottom border, the header, the three task
	// rows and the two now rows of T-6 and T-7 (T-4 has no detail row: its
	// failed verify never started). The detail rows go T-6 first, then T-7, and
	// the task rows stay.
	s := frameSnapshot()
	both := []string{"now   code-writer · pi qwen", "now   code-writer · opencode nemotron"}
	for h, want := range map[int][]string{
		15: both,
		16: both,
		14: both[1:],
		13: nil,
	} {
		lines := strings.Split(Render(s, 100, h, frameNow(), false), "\n")
		text := strings.Join(lines, "\n")
		for _, row := range []string{"■ T-4", "▸ T-6", "▸ T-7"} {
			if !strings.Contains(text, row) {
				t.Errorf("height %d: task row %q dropped:\n%s", h, row, text)
			}
		}
		for _, detail := range both {
			if got := strings.Contains(text, detail); got != slices.Contains(want, detail) {
				t.Errorf("height %d: detail row %q drawn = %v:\n%s", h, detail, got, text)
			}
		}
		if !strings.Contains(text, "╭─ tickets") || !strings.Contains(text, "╰─") {
			t.Errorf("height %d: the box lost a border:\n%s", h, text)
		}
	}

	// (ii) A full frame that does not fit drops detail rows too: at 100 by 30
	// the fifteen tasks of queuedSnapshot keep the two now rows of their highest
	// ids, because the needs box of T-4 and the taller box take the rest.
	queued := queuedSnapshot()
	lines := strings.Split(Render(queued, 100, 30, frameNow(), false), "\n")
	if len(lines) != 30 {
		t.Fatalf("100x30: %d lines, want the full height", len(lines))
	}
	var details []string
	for _, line := range lines {
		if strings.Contains(line, "now   code-writer · pi qwen") || strings.Contains(line, "now   code-writer · opencode nemotron") {
			details = append(details, line)
		}
	}
	if len(details) != 2 {
		t.Errorf("100x30: %d detail rows, want 2 (T-20 and T-21):\n%s", len(details), strings.Join(lines, "\n"))
	}
	for _, id := range taskIDs(queued) {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, id+" ") }) {
			t.Errorf("100x30: the task row of %s is missing:\n%s", id, strings.Join(lines, "\n"))
		}
	}

	// (iii) At every height, a detail row is drawn only with every detail row of
	// a higher task id. The body of the frame is what bodyLines builds for the
	// same room, which is the body RenderView draws.
	ids := taskIDs(queued)
	for h := 3; h <= 40; h++ {
		body := bodyLines(queued, 100, frameNow(), isCompact(h), "", BodyRoom(queued, 100, h))
		drawn := make(map[string]bool)
		for _, id := range boxDetailIDs(body) {
			drawn[id] = true
		}
		for _, low := range ids {
			if !drawn[low] {
				continue
			}
			for _, high := range ids {
				if board.IDCmp(high, low) > 0 && !drawn[high] {
					t.Errorf("height %d: the detail row of %s is drawn but the one of %s is not", h, low, high)
				}
			}
		}
	}
}

// TestWideFrameHasNoOldRows: no wide frame draws the seat strip, the landed
// line, the ledger line or the closed part of the landed line, at any width from
// 61 to 200 and any height from 3 to 50.
func TestWideFrameHasNoOldRows(t *testing.T) {
	s := frameSnapshot()
	for width := wideWidth; width <= 200; width++ {
		for h := 3; h <= 50; h++ {
			for _, line := range strings.Split(Render(s, width, h, frameNow(), false), "\n") {
				for _, prefix := range []string{"seats", "landed", "closed", "ledger"} {
					if strings.HasPrefix(line, prefix) {
						t.Fatalf("%dx%d: a wide frame draws the old row %q", width, h, line)
					}
				}
			}
		}
	}
}
