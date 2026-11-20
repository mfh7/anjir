package view

import (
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

// frameFull100 is the frame of frameSnapshot at 100 by 40, plain.
func frameFull100() []string {
	return []string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
		"TEAM",
		"? manager        claude / model not observed  unknown",
		"✗ architect      claude / model not observed  gone",
		"● code-writer    pi / qwen                    working  T-6",
		"● code-writer    opencode / nemotron          working  T-7",
		"○ code-reviewer  claude / sonnet              idle",
		"NEEDS YOU (1)",
		"T-4  fix the login  reviewed  5m09s",
		"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
		"    escalate verify: blocking, the retry never clears the session",
		"FLOW (2)",
		"T-6  add the board  one-shot  1m09s",
		"    write ✓  test ▸  land ·",
		"T-7  tidy the ledger notes and the board docs for the next release  reviewed  0m29s",
		"    write ▸  test ·  review ·  land ·",
		"DONE (3)",
		"✓ T-3  old change  3m00s  landed",
		"✓ T-2  bump the ledger  22m10s  landed",
		"✓ T-1  rename the board  20m00s  landed",
		"CLOSED (1)",
		"- T-5  retired idea  30m00s  no longer needed",
		"",
		"ACTIVITY",
		"14:04:40 T-7 dispatch code-writer opencode / nemotron",
		"14:04:30 T-6 test go test: running",
		"14:04:05 T-6 dispatch code-writer pi / qwen",
		"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
		"14:00:00 T-4 tier reviewed: touches several modules",
		"13:52:10 T-2 merge landed on main",
		"13:20:00 T-1 merge landed on main",
		"watchdog: running (heartbeat 12s ago)",
	}
}

// TestRenderFrame100x40: the full frame on a large pane, plain. Every section
// is in order, with no blank line but the one before the feed.
func TestRenderFrame100x40(t *testing.T) {
	want := strings.Join(frameFull100(), "\n")
	if got := Render(frameSnapshot(), 100, 40, frameNow(), false); got != want {
		t.Errorf("frame 100x40 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFrame80x24: the same board on the usual terminal. The feed keeps
// its six rows, so the body stops after FLOW and DONE and CLOSED scroll out; the
// T-7 title is cut with "…" and the row is exactly 79 runes.
func TestRenderFrame80x24(t *testing.T) {
	lines := frameFull100()[:16]
	lines[0] = "ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off"
	lines[14] = "T-7  tidy the ledger notes and the board docs for the next re…  reviewed  0m29s"
	lines = append(lines, frameFull100()[22:24]...)
	lines = append(lines, frameFull100()[24:29]...)
	lines = append(lines, frameFull100()[31])
	want := strings.Join(lines, "\n")
	if got := Render(frameSnapshot(), 80, 24, frameNow(), false); got != want {
		t.Errorf("frame 80x24 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
	if n := utf8.RuneCountInString(lines[14]); n != 79 {
		t.Errorf("T-7 row has %d runes, want 79", n)
	}
}

// TestRenderFrame60x14: the compact layout: one team row, the groups with their
// stages, one done row, and the status line last. Nothing is drawn below it.
func TestRenderFrame60x14(t *testing.T) {
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
		"team  ? unknown  ✗ gone  ● working  ● working  ○ idle",
		"NEEDS YOU (1)",
		"T-4  fix the login  reviewed  5m09s",
		"    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·",
		"    escalate verify: blocking, the retry never clears the s",
		"FLOW (2)",
		"T-6  add the board  one-shot  1m09s",
		"    write ✓  test ▸  land ·",
		"T-7  tidy the ledger notes and the board …  reviewed  0m29s",
		"    write ▸  test ·  review ·  land ·",
		"done: 3  T-3  landed",
		"14:04:40 T-7 dispatch code-writer opencode / nemotron",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got := Render(frameSnapshot(), 60, 14, frameNow(), false); got != want {
		t.Errorf("frame 60x14 mismatch\n got:\n%s\nwant:\n%s", got, want)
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

// TestRenderNarrowDropsTierAndElapsed: at width 40 the title rows have no tier
// and no elapsed time, and the team rows have no agent or model.
func TestRenderNarrowDropsTierAndElapsed(t *testing.T) {
	lines := strings.Split(Render(frameSnapshot(), 40, 30, frameNow(), false), "\n")
	for _, want := range []string{"T-4  fix the login", "T-6  add the board"} {
		if !slices.Contains(lines, want) {
			t.Errorf("narrow frame lacks the title row %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	for _, line := range lines[:8] {
		if strings.Contains(line, "qwen") || strings.Contains(line, "claude") || strings.Contains(line, "reviewed") {
			t.Errorf("narrow frame keeps agent, model or tier: %q", line)
		}
	}
}

// TestRenderLongTitleCutToTheRow: a title too long for its row is cut with "…"
// and the row is exactly width-1 runes, with the tier and elapsed time after it.
func TestRenderLongTitleCutToTheRow(t *testing.T) {
	s := frameSnapshot()
	s.Groups[1].Items[1].Title = strings.Repeat("長", 200)
	for _, width := range []int{60, 80, 100} {
		lines := strings.Split(Render(s, width, 40, frameNow(), false), "\n")
		var row string
		for _, line := range lines {
			if strings.HasPrefix(line, "T-7  ") {
				row = line
			}
		}
		if n := utf8.RuneCountInString(row); n != width-1 {
			t.Errorf("width %d: T-7 row has %d runes: %q", width, n, row)
		}
		if !strings.Contains(row, "…  reviewed  0m29s") {
			t.Errorf("width %d: T-7 row lacks the cut title and its tier and elapsed time: %q", width, row)
		}
	}
}

// TestRenderSanitizesTeamModel: a control character in a member's model never
// reaches the terminal; it becomes a space.
func TestRenderSanitizesTeamModel(t *testing.T) {
	s := frameSnapshot()
	s.Team[2].Model = "qwen\x1b[31m\x07x"
	got := Render(s, 100, 40, frameNow(), false)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Errorf("control character reached the frame: %q", got)
	}
	if !strings.Contains(got, "pi / qwen [31m x") {
		t.Errorf("sanitized model not in the team row:\n%s", got)
	}
}

// TestRenderErrKeptInCompact: a read error stays at the top of a compact frame,
// under the header.
func TestRenderErrKeptInCompact(t *testing.T) {
	s := frameSnapshot()
	s.Err = "database is locked"
	lines := strings.Split(Render(s, 60, 12, frameNow(), false), "\n")
	if len(lines) > 12 || lines[1] != "error: database is locked" {
		t.Errorf("compact frame with an error: %d lines, line 1 = %q", len(lines), lines[1])
	}
}

// TestRenderCompactDropsInOrder: a compact frame that does not fit drops the done
// row first, then the reason line, then the stage rows of the oldest task. The
// frame has twelve rows above its status line, so height 13 keeps them all.
func TestRenderCompactDropsInOrder(t *testing.T) {
	frame := func(h int) string { return Render(frameSnapshot(), 80, h, frameNow(), false) }
	if got := frame(13); !strings.Contains(got, "done: 3") || !strings.Contains(got, "escalate verify") || !strings.Contains(got, "write ✓  test ✓") {
		t.Errorf("height 13 should keep every row:\n%s", got)
	}
	if got := frame(12); strings.Contains(got, "done: 3") || !strings.Contains(got, "escalate verify") {
		t.Errorf("height 12: want the done row dropped and the reason kept:\n%s", got)
	}
	if got := frame(11); strings.Contains(got, "escalate verify") || !strings.Contains(got, "write ✓  test ✓") {
		t.Errorf("height 11: want the reason line dropped and T-4's stages kept:\n%s", got)
	}
	if got := frame(10); strings.Contains(got, "write ✓  test ✓") || !strings.Contains(got, "write ✓  test ▸") {
		t.Errorf("height 10: want T-4's stages dropped and T-6's kept:\n%s", got)
	}
	if got := frame(9); strings.Contains(got, "write ✓  test ▸") || !strings.Contains(got, "write ▸  test ·") {
		t.Errorf("height 9: want T-6's stages dropped and T-7's kept:\n%s", got)
	}
}

// TestRenderCompactKeepsHeaderAndStatus: at every compact height the header is
// the first line and the status line the last, and the frame is never taller
// than its height.
func TestRenderCompactKeepsHeaderAndStatus(t *testing.T) {
	for h := 3; h <= compactHeight; h++ {
		lines := strings.Split(Render(frameSnapshot(), 60, h, frameNow(), false), "\n")
		if len(lines) > h || !strings.HasPrefix(lines[0], "ʕ•ᴥ•ʔ AnjiR!  📦 shop") || lines[len(lines)-1] != "watchdog: running (heartbeat 12s ago)" {
			t.Errorf("height %d: %d lines, first %q, last %q", h, len(lines), lines[0], lines[len(lines)-1])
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
