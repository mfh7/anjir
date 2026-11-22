package live

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The tests kept here check the live loop's own drawing, paintFrame, on frames
// the draw package makes. They carry their own copies of the frame helpers of
// package draw (at, frameSnapshot, frameNow, headerNow, headerSnap, gib and
// ansiRE): a helper is not exported for a test in another package, and a copy
// keeps the text these tests check byte for byte the same.

const gib = 1 << 30

// at builds a clock time on the test day, UTC.
func at(h, m, s int) time.Time {
	return time.Date(2026, 11, 10, h, m, s, 0, time.UTC)
}

// frameSnapshot is the board the frame tests draw: a team of five with a gone
// architect and an unknown manager, one task stopped at verify, two in flow,
// three done, one closed, a feed, and a watchdog line. Its clock is frameNow.
func frameSnapshot() board.Snapshot {
	return board.Snapshot{
		Repo: "/r/shop",
		Team: []board.Member{
			{Seat: "manager", Role: board.RoleManager, Agent: "claude", State: "unknown"},
			{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", State: "gone"},
			{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "qwen", State: "working", Task: "T-6"},
			{Seat: "code-writer", Role: board.RoleWriter, Agent: "opencode", Model: "nemotron", State: "working", Task: "T-7"},
			{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "claude", Model: "sonnet", State: "idle"},
		},
		Groups: []board.Group{
			{Name: board.GroupNeeds, Items: []board.Item{{
				ID: "T-4", Title: "fix the login", Tier: "reviewed", Status: "stopped",
				Created: at(14, 0, 0),
				Line:    board.Line{Kind: "escalate", Text: "verify: blocking, the retry never clears the session"},
				Stages: []board.Stage{
					{Name: "write", State: board.StateDone},
					{Name: "test", State: board.StateDone},
					{Name: "review", State: board.StateDone, Note: "ok"},
					{Name: "verify", State: board.StateFailed},
					{Name: "land", State: board.StateWaiting},
				},
			}}},
			{Name: board.GroupWorking, Items: []board.Item{
				{
					ID: "T-6", Title: "add the board", Tier: "one-shot", Status: "working",
					Created: at(14, 4, 0),
					Line:    board.Line{Kind: "test", Text: "go test: running"},
					Stages: []board.Stage{
						{Name: "write", State: board.StateDone},
						{Name: "test", State: board.StateActive},
						{Name: "land", State: board.StateWaiting},
					},
				},
				{
					ID: "T-7", Title: "tidy the ledger notes and the board docs for the next release", Tier: "reviewed", Status: "review",
					Created: at(14, 4, 40),
					Line:    board.Line{Kind: "dispatch", Text: "opencode nemotron"},
					Stages: []board.Stage{
						{Name: "write", State: board.StateActive},
						{Name: "test", State: board.StateWaiting},
						{Name: "review", State: board.StateWaiting},
						{Name: "land", State: board.StateWaiting},
					},
				},
			}},
			{Name: board.GroupDone, Items: []board.Item{
				{
					ID: "T-1", Title: "rename the board", Tier: "one-shot", Status: "done",
					Created: at(13, 0, 0), Finished: at(13, 20, 0),
					Line: board.Line{Kind: "merge", Text: "landed on main"},
				},
				{
					ID: "T-2", Title: "bump the ledger", Tier: "reviewed", Status: "done",
					Created: at(13, 30, 0), Finished: at(13, 52, 10),
					Line: board.Line{Kind: "merge", Text: "landed on main"},
				},
				{
					ID: "T-3", Title: "old change", Tier: "one-shot", Status: "done",
					Created: at(13, 58, 0), Finished: at(14, 1, 0),
					Line: board.Line{Kind: "merge", Text: "landed on main, squashed"},
				},
			}},
			{Name: board.GroupClosed, Items: []board.Item{{
				ID: "T-5", Title: "retired idea", Tier: "one-shot", Status: "closed",
				Created: at(12, 0, 0), Finished: at(12, 30, 0),
				Line: board.Line{Kind: "close", Text: "no longer needed"},
			}}},
		},
		Activity: []board.Entry{
			{Time: at(13, 20, 0), Task: "T-1", Kind: "merge", Line: "landed on main"},
			{Time: at(13, 52, 10), Task: "T-2", Kind: "merge", Line: "landed on main"},
			{Time: at(14, 0, 0), Task: "T-4", Kind: "tier", Line: "reviewed: touches several modules"},
			{Time: at(14, 3, 0), Task: "T-4", Kind: "escalate", Line: "verify: blocking, the retry never clears the session"},
			{Time: at(14, 4, 5), Task: "T-6", Kind: "dispatch", Line: "code-writer pi / qwen"},
			{Time: at(14, 4, 30), Task: "T-6", Kind: "test", Line: "go test: running"},
			{Time: at(14, 4, 40), Task: "T-7", Kind: "dispatch", Line: "code-writer opencode / nemotron"},
		},
		Watchdog: watchdogstate.Watchdog{Line: "watchdog: running (heartbeat 12s ago)"},
	}
}

// frameNow is the clock of the frame tests.
func frameNow() time.Time { return at(14, 5, 9) }

// headerNow is the clock of the header tests.
func headerNow() time.Time { return at(14, 5, 9) }

// headerSnap is a board whose header has every field.
func headerSnap() board.Snapshot {
	return board.Snapshot{
		Repo: "/r/anjir",
		Header: board.Header{
			Version: "v0.3.0+4", Branch: "main",
			HasUpstream: true, Ahead: 2, Behind: 1, Dirty: 3,
			Test: board.TestPass, HasDisk: true, DiskFree: 18 * gib, MinFreeDiskGB: 5,
		},
		WatchdogState: watchdogstate.WatchdogState{
			LockHeld: true, HasHeartbeat: true, Last: headerNow().Add(-12 * time.Second),
		},
	}
}

// ansiRE matches the escape sequences paintFrame and the styles write.
var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// isBoxRow reports whether a painted line is a row of the tickets box: its
// border or its content. Such a row fills the pane's width (BL2a G8).
func isBoxRow(line string) bool {
	plain := ansiRE.ReplaceAllString(line, "")
	return strings.HasPrefix(plain, "│") || strings.HasPrefix(plain, "╭─") || strings.HasPrefix(plain, "╰")
}

// paintedLines is the lines of a painted frame, the home that starts it, the
// clear that ends it and the erase that precedes every line left out.
func paintedLines(painted string) []string {
	body := strings.TrimSuffix(strings.TrimPrefix(painted, "\x1b[H"), "\x1b[J")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimPrefix(line, "\x1b[2K")
	}
	return lines
}

// TestPaintFrameErasesBeforeEachLine: every line of a redraw is preceded by the
// erase of its own line, and no line is followed by one: a line that fills the
// pane's last cell would lose that cell to an erase after it (D-59). The wide
// header's clock keeps its last digit.
func TestPaintFrameErasesBeforeEachLine(t *testing.T) {
	frame := draw.Render(headerSnap(), 110, 24, headerNow(), false)
	if first := strings.Split(frame, "\n")[0]; draw.Cells(first) != 110 || !strings.HasSuffix(first, "14:05") {
		t.Fatalf("header is not the 110-cell wide header with its clock: %q", first)
	}
	painted := paintFrame(frame)
	if strings.Contains(painted, "\x1b[K") {
		t.Errorf("redraw erases after a line: %q", painted)
	}
	if !strings.Contains(painted, "14:05\n") {
		t.Errorf("the clock is not followed by a line end: %q", painted)
	}
	for i, line := range strings.Split(strings.TrimSuffix(strings.TrimPrefix(painted, "\x1b[H"), "\x1b[J"), "\n") {
		if !strings.HasPrefix(line, "\x1b[2K") {
			t.Errorf("line %d has no erase before it: %q", i, line)
		}
	}
}

// TestPaintedFramesLeaveTheLastColumn: in what paintFrame writes, the wide
// header and the rows of the tickets box may fill the pane's last cell and every
// other line is at most width-1 cells, for the board (compact and full) and the
// detail view, with and without colours.
func TestPaintedFramesLeaveTheLastColumn(t *testing.T) {
	long := strings.Repeat("x", 300) + "\n" + strings.Repeat("長", 100)
	for _, width := range []int{40, 60, 80, 100} {
		for _, color := range []bool{false, true} {
			frames := map[string]string{
				"compact": paintFrame(draw.Render(frameSnapshot(), width, 14, frameNow(), color)),
				"full":    paintFrame(draw.Render(frameSnapshot(), width, 40, frameNow(), color)),
				"header":  paintFrame(draw.Render(headerSnap(), width, 24, frameNow(), color)),
				"detail":  paintFrame(draw.RenderDetail("T-1", long, 0, width, 12, color)),
			}
			for name, painted := range frames {
				for i, line := range paintedLines(painted) {
					limit := width - 1
					if i == 0 || isBoxRow(line) {
						limit = width
					}
					if n := draw.Cells(ansiRE.ReplaceAllString(line, "")); n > limit {
						t.Errorf("%s %d (colour %v) line %d: %d cells, want at most %d: %q", name, width, color, i, n, limit, line)
					}
				}
			}
		}
	}
}

// TestPaintedRowKeepsItsLastCharacter: a row built to fill the whole width ends
// one cell before the edge with its last character, which the erase of the next
// line does not touch.
func TestPaintedRowKeepsItsLastCharacter(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100} {
		text := strings.Repeat("x", width-2) + "Z" + strings.Repeat("y", 40)
		painted := paintFrame(draw.RenderDetail("T-1", text, 0, width, 8, false))
		want := "\x1b[2K" + strings.Repeat("x", width-2) + "Z" + "\n"
		if !strings.Contains(painted, want) {
			t.Errorf("width %d: no row ends with Z before the erase: %q", width, painted)
		}
		// Every wrapped row is full: width-1 cells.
		rows := paintedLines(painted)
		if n := draw.Cells(rows[1]); n != width-1 {
			t.Errorf("width %d: first text row has %d cells, want %d", width, n, width-1)
		}
	}
	// A title row of the board that fills the width keeps its tail. At 60
	// columns the body is the card box, so the title row fills the pane and its
	// tail is the box's right border.
	s := frameSnapshot()
	s.Groups[1].Items[1].Title = strings.Repeat("t", 200)
	painted := paintFrame(draw.Render(s, 60, 40, frameNow(), false))
	if !strings.Contains(painted, "… │\n\x1b[2K") {
		t.Errorf("title row lost its tail: %q", painted)
	}
	// Width 1 keeps its minimum: one cell.
	for _, line := range strings.Split(draw.Render(headerSnap(), 1, 5, headerNow(), false), "\n") {
		if draw.Cells(line) > 1 {
			t.Errorf("width 1: %q", line)
		}
	}
}

// TestEmojiRowsStayWithinTheCellLimit: a row with wide emoji is cut by cells,
// not runes: no painted line of the board (full, compact) or the detail view is
// wider than the wide header's pane or a row of the tickets box, or, for every
// other line, width-1 cells, whatever a title or detail line holds.
func TestEmojiRowsStayWithinTheCellLimit(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100} {
		s := frameSnapshot()
		s.Groups[1].Items[1].Title = strings.Repeat("📦", 80)
		s.Groups[0].Items[0].Title = strings.Repeat("x", width-2) + "📦"
		text := strings.Repeat("x", width-2) + "📦" + "\n" + strings.Repeat("📦", 100)
		frames := map[string]string{
			"full":    paintFrame(draw.Render(s, width, 40, frameNow(), false)),
			"compact": paintFrame(draw.Render(s, width, 14, frameNow(), true)),
			"detail":  paintFrame(draw.RenderDetail("T-1", text, 0, width, 12, false)),
		}
		for name, painted := range frames {
			for i, line := range paintedLines(painted) {
				limit := width - 1
				if i == 0 || isBoxRow(line) {
					limit = width
				}
				if n := draw.Cells(ansiRE.ReplaceAllString(line, "")); n > limit {
					t.Errorf("%s %d line %d: %d cells, want at most %d: %q", name, width, i, n, limit, line)
				}
			}
		}
	}
}
