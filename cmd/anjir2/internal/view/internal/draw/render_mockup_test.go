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
//	python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys,re; r=[l.rstrip('\n')[4:-1]
//	for l in sys.stdin]; a,_,b=r[0].partition(' · in sync* · clean*'); b=b.lstrip(' ');
//	print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); print(repr(re.sub(r'   ◎ \d+ odd
//	output','',r[1]).rstrip())); print(repr(r[-1].rstrip()))"; done
//
// Its first output line is the header, its second the strip without the BL4
// odd-output count, and its third the footer without its trailing blank. The
// blank third row of the frame is the mockup's L3.

// TestWideFrameMockupRows: the Main frame's first three rows and its last row
// equal the mockup's, at 110 by 37 and with the pane in the footer's tag. The
// header, the strip and the footer are the golden command's Main lines; the
// blank row under the strip is the mockup's L3.
func TestWideFrameMockupRows(t *testing.T) {
	lines := strings.Split(RenderView(mainStripSnap(), View{Pane: "w8:p94"}, 110, 37, wideNow(), false), "\n")
	if len(lines) < 4 {
		t.Fatalf("frame of %d lines:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	for _, tc := range []struct {
		row  int
		want string
	}{
		{0, "ʕ•ᴥ•ʔ anjir2  main 96ad306                          tests ✓ pass   watchdog ● on 7s   disk 32 GiB free   05:41"},
		{1, " NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ✓ 7 landed today"},
		{2, ""},
		{len(lines) - 1, " ↑↓ select   enter details   esc back   q quit                                          board w8:p94 · 110×37"},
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

// TestWideFrameDropsDetailRowsFirst: a wide frame too short for its body drops
// the "└" rows of the lowest task ids first and keeps the header, the strip, the
// footer and every task row. The wide body is one keep section fitted to the
// room, so the rule holds at every height, not only in the compact layout.
func TestWideFrameDropsDetailRowsFirst(t *testing.T) {
	// (i) A compact frame gives up the "└" rows of T-4, then T-6, then T-7.
	s := frameSnapshot()
	joins := []string{"└ stopped: verify", "└ code-writer pi/qwen", "└ code-writer opencode/nemotron"}
	kept := map[int]map[string]bool{
		6: {},
		7: {joins[2]: true},
		8: {joins[1]: true, joins[2]: true},
		9: {joins[0]: true, joins[1]: true, joins[2]: true},
	}
	for h := 3; h <= 9; h++ {
		lines := strings.Split(Render(s, 100, h, frameNow(), false), "\n")
		text := strings.Join(lines, "\n")
		if !strings.HasPrefix(lines[0], "ʕ•ᴥ•ʔ shop") {
			t.Errorf("height %d: line 0 is not the wide header: %q", h, lines[0])
		}
		if lines[1] != " NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions" {
			t.Errorf("height %d: line 1 is not the count strip: %q", h, lines[1])
		}
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, " ↑↓ select") {
			t.Errorf("height %d: the last line is not the footer: %q", h, last)
		}
		if h >= 6 {
			for _, want := range []string{"T-4 ✗ verify", "T-6 ▸ test", "T-7 ▸ write"} {
				if !strings.Contains(text, want) {
					t.Errorf("height %d: task row %q dropped:\n%s", h, want, text)
				}
			}
		}
		for _, join := range joins {
			if got := strings.Contains(text, join); got != kept[h][join] {
				t.Errorf("height %d: %q drawn = %v, want %v:\n%s", h, join, got, kept[h][join], text)
			}
		}
	}

	// (ii) A full frame that does not fit drops "└" rows too: at 100 by 24 only
	// the four highest task ids keep theirs.
	queued := queuedSnapshot()
	lines := strings.Split(Render(queued, 100, 24, frameNow(), false), "\n")
	if len(lines) != 24 {
		t.Fatalf("100x24: %d lines, want the full height:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if lines[2] != "" {
		t.Errorf("100x24: line 2 is not the blank under the strip: %q", lines[2])
	}
	for _, id := range taskIDs(queued) {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, id+" ") }) {
			t.Errorf("100x24: the task row of %s is missing:\n%s", id, strings.Join(lines, "\n"))
		}
	}
	if got := countJoinRows(lines); got != 4 {
		t.Errorf("100x24: %d \"└\" rows, want 4 (T-18 to T-21):\n%s", got, strings.Join(lines, "\n"))
	}
	tall := strings.Split(Render(queued, 100, 40, frameNow(), false), "\n")
	if len(tall) != 35 || countJoinRows(tall) != 15 {
		t.Errorf("100x40: %d lines and %d \"└\" rows, want 35 and 15:\n%s", len(tall), countJoinRows(tall), strings.Join(tall, "\n"))
	}

	// (iii) At every height, a "└" row is drawn only with every "└" row of a
	// higher task id. The body of the frame is what bodyLines builds for the
	// same room, which is the body RenderView draws.
	ids := taskIDs(queued)
	for h := 3; h <= 40; h++ {
		body := bodyLines(queued, 100, frameNow(), isCompact(h), "", BodyRoom(queued, 100, h))
		drawn := make(map[string]bool, len(ids))
		for _, r := range body {
			if r.drop == dropJoinRow {
				drawn[r.id] = true
			}
		}
		for _, low := range ids {
			if !drawn[low] {
				continue
			}
			for _, high := range ids {
				if board.IDCmp(high, low) > 0 && !drawn[high] {
					t.Errorf("height %d: the \"└\" row of %s is drawn but the one of %s is not", h, low, high)
				}
			}
		}
	}
}

// countJoinRows is the number of "└" rows of a frame.
func countJoinRows(lines []string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, "└ ") {
			n++
		}
	}
	return n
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
