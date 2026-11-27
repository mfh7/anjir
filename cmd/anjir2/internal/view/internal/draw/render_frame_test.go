package draw

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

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

// frameFull100 is the frame of frameSnapshot at 100 by 40, plain: the wide
// header, the count strip (the zero odd-output count of BL4d2 in it), the blank
// line under it, the needs-you box of the stopped T-4, one blank, the tickets
// box, one blank, the seats box at its own width, and the footer. The box rows
// fill the pane's width.
func frameFull100() []string {
	return []string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                                                     🐕 off   14:05",
		" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
		"",
		// The needs-you box of T-4, four rows, and the blank under it.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────────────────────────╮",
		"│ ■ T-4  fix the login                                                    stopped at verify · 5m09 │",
		"│   next  anjir2 continue T-4  picks it up at verify      anjir2 close T-4  ends it                │",
		"╰──────────────────────────────────────────────────────────────────────────────────────────────────╯",
		"",
		"╭─ tickets · 3 open ───────────────────────────────────────────────────────────────────────────────╮",
		"│   task  title                   brief    write    test     review    fix   verify land     total │",
		"│ ■ T-4   fix the login           –        ✓        ✓        ✓         –     ■      ·         5m09 │",
		"│ ▸ T-6   add the board           –        ✓        ▸        –         –     –      ·         1m09 │",
		"│         now   code-writer · pi qwen                                                              │",
		"│ ▸ T-7   tidy the ledger notes … –        ▸        ·        ·         –     –      ·         0m29 │",
		"│         now   code-writer · opencode nemotron                                                    │",
		"│                                                                                                  │",
		"│ ✓ done  ▸ running  ■ stopped  ✗ failed  ◆ ready  ↻ applying  · next  – not needed  (time per st… │",
		"╰──────────────────────────────────────────────────────────────────────────────────────────────────╯",
		"",
		// The seats box the wide body ends with: one row per member, the box at
		// its own width, half of the pane being one cell narrower.
		"╭─ seats ────────────────────────────────────────╮",
		"│ ? manager        claude              unknown   │",
		"│ ✗ architect      claude              gone      │",
		"│ ● code-writer    pi qwen             T-6 test  │",
		"│ ● code-writer    opencode nemotron   T-7 write │",
		"│ ○ code-reviewer  claude sonnet       idle      │",
		"╰────────────────────────────────────────────────╯",
		" ↑↓ select   enter details   h history   esc back   q quit                             board 100×40",
	}
}

// TestRenderFrame100x40: the full frame on a large pane, plain. Every section
// is in order, with no blank line but the one under the strip; the body is the
// tickets box, which fills the pane's width.
func TestRenderFrame100x40(t *testing.T) {
	want := strings.Join(frameFull100(), "\n")
	if got := Render(frameSnapshot(), 100, 40, frameNow(), false); got != want {
		t.Errorf("frame 100x40 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFrame80x24: the same board on the usual terminal. The pane is too
// narrow for the tickets box's columns, so the body is the narrow ticket card
// box under the needs-you box: the wide header, the count strip (the zero
// odd-output count of BL4d2 in it), the blank line under it, the needs box of
// T-4, then a card per task with its detail rows, and the footer. The body is
// longer than the room, so the fit gives up both gaps and then the seats box,
// and the needs box sits right on the card box.
func TestRenderFrame80x24(t *testing.T) {
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                                 🐕 off   14:05",
		" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
		"",
		// The needs-you box of T-4, with no blank under it: the fit gives the
		// gaps up before the cards.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────╮",
		"│ ■ T-4  fix the login                                stopped at verify · 5m09 │",
		"│   next  anjir2 continue T-4  picks it up at verify      anjir2 close T-4  e… │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		"╭─ tickets · 3 open ───────────────────────────────────────────────────────────╮",
		"│ ■ T-4   verify stopped                                                  5m09 │",
		"│   fix the login                                                              │",
		"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·                            │",
		"│ ▸ T-6   test                                                            1m09 │",
		"│   add the board                                                              │",
		"│   write ✓ › test ▸ › land ·                                                  │",
		"│   now  code-writer · qwen                                                    │",
		"│ ▸ T-7   write                                                           0m29 │",
		"│   tidy the ledger notes and the board docs for the next release              │",
		"│   write ▸ › test · › review · › land ·                                       │",
		"│   now  code-writer · nemotron                                                │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		" ↑↓ select   enter details   h history   esc back   q quit          board 80×24",
	}, "\n")
	if got := Render(frameSnapshot(), 80, 24, frameNow(), false); got != want {
		t.Errorf("frame 80x24 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFrame60x14: the compact narrow layout: the two-line header, the
// narrow count strip, the narrow needs-you box of T-4 with its gap given up by
// the fit, the narrow ticket card box with its rows from the top, and the narrow
// footer last. The room still cuts the box before its bottom border. Nothing is
// drawn below the footer.
func TestRenderFrame60x14(t *testing.T) {
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
		"🐕 off",
		" NEEDS YOU 1    ▸ 2 running",
		// The narrow needs-you box of T-4, six rows, with no blank under it: the
		// fit gives the gap up first.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────╮",
		"│ ■ T-4                                  stopped at verify │",
		"│   fix the login · 5m09                                   │",
		"│   next  anjir2 continue T-4  at verify                   │",
		"│         anjir2 close T-4     ends it                     │",
		"╰──────────────────────────────────────────────────────────╯",
		"╭─ tickets · 3 open ───────────────────────────────────────╮",
		"│ ■ T-4   verify stopped                              5m09 │",
		"│   fix the login                                          │",
		"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·        │",
		" ↑↓ select  enter details  h history  q quit          60×14",
	}, "\n")
	if got := Render(frameSnapshot(), 60, 14, frameNow(), false); got != want {
		t.Errorf("frame 60x14 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFrame60x40: a narrow pane at full height: the two-line header, the
// narrow count strip, the blank line under it, the narrow needs-you box of T-4,
// one blank, the whole narrow ticket card box, and the narrow footer. No seat
// strip, landed line, ledger line or watchdog line.
func TestRenderFrame60x40(t *testing.T) {
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
		"🐕 off",
		" NEEDS YOU 1    ▸ 2 running",
		"",
		// The narrow needs-you box of T-4 and the blank under it.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────╮",
		"│ ■ T-4                                  stopped at verify │",
		"│   fix the login · 5m09                                   │",
		"│   next  anjir2 continue T-4  at verify                   │",
		"│         anjir2 close T-4     ends it                     │",
		"╰──────────────────────────────────────────────────────────╯",
		"",
		"╭─ tickets · 3 open ───────────────────────────────────────╮",
		"│ ■ T-4   verify stopped                              5m09 │",
		"│   fix the login                                          │",
		"│   write ✓ › test ✓ › review ✓ › verify ■ › land ·        │",
		"│ ▸ T-6   test                                        1m09 │",
		"│   add the board                                          │",
		"│   write ✓ › test ▸ › land ·                              │",
		"│   now  code-writer · qwen                                │",
		"│ ▸ T-7   write                                       0m29 │",
		"│   tidy the ledger notes and the board docs for the next… │",
		"│   write ▸ › test · › review · › land ·                   │",
		"│   now  code-writer · nemotron                            │",
		"╰──────────────────────────────────────────────────────────╯",
		"",
		// The seats box under a blank (BL5e2). The board has no provider, so
		// no providers box follows it.
		"╭─ seats ──────────────────────────────────────────────────╮",
		"│ ? manager       claude              unknown              │",
		"│ ✗ architect     claude              gone                 │",
		"│ ● code-writer   qwen                T-6                  │",
		"│ ● code-writer   nemotron            T-7                  │",
		"│ ○ code-reviewer sonnet              idle                 │",
		"╰──────────────────────────────────────────────────────────╯",
		" ↑↓ select  enter details  h history  q quit          60×40",
	}, "\n")
	if got := Render(frameSnapshot(), 60, 40, frameNow(), false); got != want {
		t.Errorf("frame 60x40 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFrameColorKeepsPlainText: with colors the frame has the escape codes
// of the states, and with them removed it is the plain frame.
func TestRenderFrameColorKeepsPlainText(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	plain := Render(s, 100, 40, now, false)
	colored := Render(s, 100, 40, now, true)
	for _, code := range []string{"\x1b[32m", "\x1b[31m", "\x1b[1;33m", "\x1b[2m"} {
		if !strings.Contains(colored, code) {
			t.Errorf("colored frame lacks the style %q", code)
		}
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(colored, ""); got != plain {
		t.Errorf("colored frame without its codes differs from the plain frame\n got:\n%s\nwant:\n%s", got, plain)
	}
}

// TestRenderNarrowByNameRows: at width 40 the body is the narrow ticket card
// box: one head row per task with its stage, its title and its total, and no grid
// header and no by-name row. The name stays, as BL3c kept
// TestWideFrameBelowBoxKeepsTodayBody, because it pins the frame that drew the
// by-name rows until BL3e2.
func TestRenderNarrowByNameRows(t *testing.T) {
	lines := strings.Split(Render(frameSnapshot(), 40, 30, frameNow(), false), "\n")
	for _, want := range []string{
		"│ ■ T-4   verify stopped          5m09 │",
		"│ ▸ T-6   test                    1m09 │",
		"│ ▸ T-7   write                   0m29 │",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("narrow frame lacks the card head row %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "task  ") || strings.HasPrefix(line, "T-4  ") || strings.HasPrefix(line, "T-4 ✗") {
			t.Errorf("narrow frame draws a grid header or a by-name row: %q", line)
		}
	}
}

// TestRenderLongTitleCutToTheRow: a title too long for its row is cut with "…".
// At 40, 60 and 80 the row is the card's title row, under T-7's head row, cut to
// the box's inner width, so the row is exactly the pane's runes and ends with the
// box's right border; the head row keeps its total at the end.
func TestRenderLongTitleCutToTheRow(t *testing.T) {
	s := frameSnapshot()
	s.Groups[1].Items[1].Title = strings.Repeat("長", 200)
	for _, width := range []int{40, 60, 80} {
		lines := strings.Split(Render(s, width, 40, frameNow(), false), "\n")
		head := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "│ ▸ T-7") })
		if head < 0 || head+1 >= len(lines) {
			t.Fatalf("width %d: no T-7 head row:\n%s", width, strings.Join(lines, "\n"))
		}
		if row := lines[head+1]; utf8.RuneCountInString(row) != width || !strings.Contains(row, "…") || !strings.HasSuffix(row, " │") {
			t.Errorf("width %d: T-7 title row is not the cut title in its box: %q", width, row)
		}
		if row := lines[head]; !strings.HasSuffix(row, "0m29 │") {
			t.Errorf("width %d: T-7 head row lacks its total: %q", width, row)
		}
	}
}

// TestRenderSanitizesTeamModel: a control character in a member's model never
// reaches the terminal; it becomes a space. The model shows on the task's
// "now" row of the box.
func TestRenderSanitizesTeamModel(t *testing.T) {
	s := frameSnapshot()
	s.Team[2].Model = "qwen\x1b[31m\x07x"
	got := Render(s, 100, 40, frameNow(), false)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Errorf("control character reached the frame: %q", got)
	}
	if !strings.Contains(got, "now   code-writer · pi qwen [31m x") {
		t.Errorf("sanitized model not in the now row:\n%s", got)
	}
}

// TestRenderErrKeptInCompact: a read error stays at the top of a compact frame,
// under the two header lines.
func TestRenderErrKeptInCompact(t *testing.T) {
	s := frameSnapshot()
	s.Err = "database is locked"
	lines := strings.Split(Render(s, 60, 12, frameNow(), false), "\n")
	if len(lines) > 12 || lines[2] != "error: database is locked" {
		t.Errorf("compact frame with an error: %d lines, line 2 = %q", len(lines), lines[2])
	}
}

// TestRenderCompactDropsInOrder: a compact narrow frame that does not fit gives
// up the card detail rows of the lowest task ids first. A stopped task has none
// (Q6 a), so T-6's and T-7's "now" rows go. The needs-you box of T-4 takes the
// top six body rows at every height, so the heights below are the ones whose
// room still reaches the rows they pin. The strip, the narrow footer and T-4's
// head row stay, and the box keeps its rows from the top until the room cuts it.
func TestRenderCompactDropsInOrder(t *testing.T) {
	frame := func(h int) string { return Render(frameSnapshot(), 60, h, frameNow(), false) }
	if got := frame(24); !strings.Contains(got, "now  code-writer · qwen") || !strings.Contains(got, "now  code-writer · nemotron") {
		t.Errorf("height 24 should keep both now rows:\n%s", got)
	}
	if got := frame(23); strings.Contains(got, "now  code-writer · qwen") || !strings.Contains(got, "now  code-writer · nemotron") {
		t.Errorf("height 23: want T-6's now row dropped and T-7's kept:\n%s", got)
	}
	if got := frame(22); strings.Contains(got, "now  code-writer · qwen") || strings.Contains(got, "now  code-writer · nemotron") {
		t.Errorf("height 22: want both now rows dropped:\n%s", got)
	} else if lines := strings.Split(got, "\n"); !strings.HasPrefix(lines[len(lines)-2], "╰") {
		t.Errorf("height 22: want the box bottom above the footer:\n%s", got)
	}
	// The needs box's own bottom stays; the card box's is the one the room cuts.
	bottoms := 0
	for _, l := range strings.Split(frame(21), "\n") {
		if strings.HasPrefix(l, "╰") {
			bottoms++
		}
	}
	if bottoms != 1 {
		t.Errorf("height 21: %d box bottoms, want only the needs box's: the room cuts the card box before its bottom\n%s",
			bottoms, frame(21))
	}
	for _, h := range []int{16, 15, 14, 13, 12} {
		lines := strings.Split(frame(h), "\n")
		if !slices.Contains(lines, " NEEDS YOU 1    ▸ 2 running") || !strings.HasPrefix(lines[len(lines)-1], " ↑↓ select  enter details  h history  q quit") {
			t.Errorf("height %d lost the strip or the narrow footer:\n%s", h, strings.Join(lines, "\n"))
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "│ ■ T-4") }) {
			t.Errorf("height %d lost T-4's head row:\n%s", h, strings.Join(lines, "\n"))
		}
		if slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "landed") }) {
			t.Errorf("height %d draws a landed line:\n%s", h, strings.Join(lines, "\n"))
		}
	}
}

// TestRenderShortFrameKeepsTheStrip: a frame with room for one fixed row only
// keeps the strip, which gives up after the body; with room for two the first
// body row is there too, and that row is the needs-you box's top border, which
// now stands above the card box. The strip carries the zero odd-output count of
// BL4d2. The wide footer is the last line either way.
func TestRenderShortFrameKeepsTheStrip(t *testing.T) {
	for h, want := range map[int][]string{
		3: {
			"ʕ•ᴥ•ʔ AnjiR! shop                                                 🐕 off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			" ↑↓ select   enter details   h history   esc back   q quit           board 80×3",
		},
		4: {
			"ʕ•ᴥ•ʔ AnjiR! shop                                                 🐕 off   14:05",
			" NEEDS YOU 1    ▸ 2 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
			"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────╮",
			" ↑↓ select   enter details   h history   esc back   q quit           board 80×4",
		},
	} {
		if got := strings.Split(Render(frameSnapshot(), 80, h, frameNow(), false), "\n"); !slices.Equal(got, want) {
			t.Errorf("height %d:\n got:\n%s\nwant:\n%s", h, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// TestRenderCompactKeepsHeaderAndStatus: at every compact height the first line
// is the narrow header's first line, 60 cells wide and ending with the clock,
// and the last line is the narrow footer tagged with the frame's height.
func TestRenderCompactKeepsHeaderAndStatus(t *testing.T) {
	for h := 3; h <= compactHeight; h++ {
		lines := strings.Split(Render(frameSnapshot(), 60, h, frameNow(), false), "\n")
		last := fmt.Sprintf("60×%d", h)
		if len(lines) > h || !strings.HasPrefix(lines[0], "ʕ•ᴥ•ʔ AnjiR! shop") || !strings.HasSuffix(lines[0], "14:05") {
			t.Errorf("height %d: %d lines, first %q", h, len(lines), lines[0])
			continue
		}
		if n := Cells(lines[0]); n != 60 {
			t.Errorf("height %d: the first line is %d cells, want 60: %q", h, n, lines[0])
		}
		if !strings.HasPrefix(lines[len(lines)-1], " ↑↓ select") || !strings.HasSuffix(lines[len(lines)-1], last) {
			t.Errorf("height %d: the last line is not the narrow footer: %q", h, lines[len(lines)-1])
		}
	}
}

// TestRenderNeverExceedsSizeGrid: over every width from 1 to 120 and every
// height from 1 to 50, no frame is taller than its height or has a line wider
// than its width, in runes.
func TestRenderNeverExceedsSizeGrid(t *testing.T) {
	s, now := frameSnapshot(), frameNow()
	for w := 1; w <= 120; w++ {
		for h := 1; h <= 50; h++ {
			lines := strings.Split(Render(s, w, h, now, false), "\n")
			if len(lines) > h {
				t.Fatalf("%dx%d: %d lines", w, h, len(lines))
			}
			for _, line := range lines {
				if n := utf8.RuneCountInString(line); n > w {
					t.Fatalf("%dx%d: line of %d runes: %q", w, h, n, line)
				}
			}
		}
	}
}
