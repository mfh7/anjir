package draw

import (
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"

	"github.com/mfh7/anjir/v2/internal/board"
)

// at builds a clock time on the test day, UTC.
func at(h, m, s int) time.Time {
	return time.Date(2026, 11, 10, h, m, s, 0, time.UTC)
}

// fixture is a board with one item in each group and six feed entries. It has
// no team, so its frames show no seat strip.
func fixture() (board.Snapshot, time.Time) {
	s := board.Snapshot{
		Repo: "/r/x",
		Groups: []board.Group{
			{Name: board.GroupNeeds, Items: []board.Item{{
				ID: "T-4", Title: "fix the login", Tier: "reviewed", Status: "stopped",
				Run: "code-writer claude / sonnet", Created: at(14, 0, 0), Finished: at(14, 3, 0),
				Line: board.Line{Kind: "escalate", Text: "watchdog: waiting for folder trust"},
			}}},
			{Name: board.GroupWorking, Items: []board.Item{{
				ID: "T-5", Title: "add the board", Tier: "one-shot", Status: "working",
				Run: "code-writer pi / qwen", Created: at(14, 4, 0),
				Line: board.Line{Kind: "test", Text: "go test: running"},
			}}},
			{Name: board.GroupDone, Items: []board.Item{{
				ID: "T-3", Title: "old change", Tier: "one-shot", Status: "done",
				Run: "code-writer claude / sonnet", Created: at(13, 0, 0), Finished: at(13, 30, 0),
				Line: board.Line{Kind: "merge", Text: "landed on main"},
			}}},
			{Name: board.GroupClosed, Items: []board.Item{{
				ID: "T-2", Title: "closed task", Tier: "one-shot", Status: "closed",
				Run: "code-writer opencode / nemotron", Created: at(12, 0, 0), Finished: at(12, 30, 0),
				Line: board.Line{Kind: "close", Text: "no longer needed"},
			}}},
		},
		Activity: []board.Entry{
			{Time: at(12, 30, 0), Task: "T-2", Kind: "close", Line: "no longer needed"},
			{Time: at(13, 31, 0), Task: "T-3", Kind: "merge", Line: "landed on main"},
			{Time: at(14, 0, 10), Task: "T-4", Kind: "tier", Line: "reviewed: touches several modules"},
			{Time: at(14, 3, 0), Task: "T-4", Kind: "escalate", Line: "watchdog: waiting for folder trust"},
			{Time: at(14, 4, 5), Task: "T-5", Kind: "dispatch", Line: "code-writer pi / qwen"},
			{Time: at(14, 4, 30), Task: "T-5", Kind: "test", Line: "go test: running"},
		},
	}
	return s, at(14, 5, 9)
}

// TestRenderGolden: the whole full frame at 80 by 24: the wide header, the
// count strip with the zero odd-output count of BL4d2, the blank line under it,
// the needs-you box of the stopped T-4, one blank, the open tasks as the narrow
// ticket card box, and the footer.
func TestRenderGolden(t *testing.T) {
	s, now := fixture()
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! x                                            watchdog ○ off   14:05",
		" NEEDS YOU 1    ▸ 1 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
		"",
		// The needs-you box of T-4, four rows, and the blank under it.
		"╭─ ! needs you ─ 1 stop ───────────────────────────────────────────────────────╮",
		"│ ■ T-4  fix the login                                          stopped · 3m00 │",
		"│   next  anjir2 continue T-4  picks it up      anjir2 close T-4  ends it      │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		"",
		"╭─ tickets · 2 open ───────────────────────────────────────────────────────────╮",
		"│ ■ T-4   stopped                                                         3m00 │",
		"│   fix the login                                                              │",
		"│ ▸ T-5                                                                   1m09 │",
		"│   add the board                                                              │",
		"│   now  code-writer · qwen                                                    │",
		"╰──────────────────────────────────────────────────────────────────────────────╯",
		" ↑↓ select   enter details   esc back   q quit                      board 80×24",
	}, "\n")
	if got := Render(s, 80, 24, now, false); got != want {
		t.Errorf("frame mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderNeverExceedsHeight: a short terminal keeps only the first lines.
// At height 10 the frame is the wide header, the count strip, the seven rows of
// the card box and the footer, and it stops there.
func TestRenderNeverExceedsHeight(t *testing.T) {
	s, now := fixture()
	for h := 1; h <= 25; h++ {
		if n := len(strings.Split(Render(s, 80, h, now, false), "\n")); n > h {
			t.Errorf("height %d: %d lines", h, n)
		}
	}
	if n := len(strings.Split(Render(s, 80, 10, now, false), "\n")); n != 10 {
		t.Errorf("height 10: %d lines, want the header, the strip, the seven-row card box and the footer", n)
	}
}

// TestRenderCutsTitleByRunes: a title of multi-byte runes is cut to the room
// left, by runes, with the ellipsis at the cut. At 61 columns the body is the
// card box under the needs-you box, and the title is the card's title row: two
// blanks and the title cut to the box's inner width, so the row is exactly the
// pane's 61 runes. The needs box's four rows and the blank under it push the
// card's title row to line 10; the needs head row cuts the same title too.
func TestRenderCutsTitleByRunes(t *testing.T) {
	s, now := fixture()
	s.Groups[0].Items[0].Title = strings.Repeat("日本語", 20)
	lines := strings.Split(Render(s, 61, 20, now, false), "\n")
	// The inner width is 57, so cardTitleRow cuts the title to 55 cells.
	want := "│   " + strings.Repeat("日本語", 18) + "… │"
	if lines[10] != want {
		t.Errorf("line = %q\nwant   %q", lines[10], want)
	}
	if n := utf8.RuneCountInString(lines[10]); n != 61 {
		t.Errorf("line has %d runes, want 61", n)
	}
	if !utf8.ValidString(lines[10]) {
		t.Error("line is not valid UTF-8")
	}
}

// TestRenderLinesFitWidth: every line of a frame is at most width runes, also
// for a ledger entry that is longer than the terminal.
func TestRenderLinesFitWidth(t *testing.T) {
	s, now := fixture()
	s.Activity[1].Line = strings.Repeat("ü", 200)
	for _, line := range strings.Split(Render(s, 40, 24, now, false), "\n") {
		if n := utf8.RuneCountInString(line); n > 40 {
			t.Errorf("line of %d runes at width 40: %q", n, line)
		}
	}
}

// TestRenderColorKeepsText: colors add escape codes around the same text; with
// the codes removed the frame is the plain frame. At 80 cells the card head's
// glyph and id take the stopped task's bold red, the now row names the seat in
// the seat colour, and the strip's label is reverse red; at 60 the same card head
// colour, since the narrow body is the card box too. The escalate colour of the
// ledger line is read from ledgerRow, since no frame draws the ledger line.
func TestRenderColorKeepsText(t *testing.T) {
	s, now := fixture()
	plain := Render(s, 80, 20, now, false)
	colored := Render(s, 80, 20, now, true)
	if !strings.Contains(colored, "\x1b[1;31m") || !strings.Contains(colored, "\x1b[35m") || !strings.Contains(colored, "\x1b[1;7;31m") {
		t.Error("colored frame has no card head colour, no seat colour or no reverse red strip label")
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(colored, ""); got != plain {
		t.Errorf("colored text differs from the plain frame\n got: %q\nwant: %q", got, plain)
	}
	narrowPlain := Render(s, 60, 20, now, false)
	narrowColored := Render(s, 60, 20, now, true)
	if !strings.Contains(narrowColored, "\x1b[1;31m") {
		t.Error("narrow colored frame has no card head colour")
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(narrowColored, ""); got != narrowPlain {
		t.Errorf("narrow colored text differs from the plain frame\n got: %q\nwant: %q", got, narrowPlain)
	}
	// The kind color of the ledger line: no frame draws it, so the line is read
	// from ledgerRow. One entry of the escalate kind is enough to pin the color.
	kind := s
	kind.Activity = []board.Entry{{Time: at(14, 3, 0), Task: "T-4", Kind: "escalate", Line: "x"}}
	if got := lineText(ledgerRow(kind, LineWidth(60), now), LineWidth(60), true); !strings.Contains(got, "\x1b[1;31m escalate") {
		t.Error("ledger line has no kind color")
	}
	if strings.Contains(plain, "\x1b") || strings.Contains(narrowPlain, "\x1b") {
		t.Error("plain frame contains an escape byte")
	}
}

// TestRenderEmptyLedger: no tasks shows the message under the header, then the
// strip with the zero odd-output count of BL4d2 and the blank line under it,
// with no ledger line in a wide frame.
func TestRenderEmptyLedger(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x", Empty: true}
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! x                                            watchdog ○ off   14:05",
		"no anjir2 tasks yet in /r/x",
		" NOTHING OPEN    ▸ 0 running   ◆ 0 ready   ? 0 open decisions   ◎ 0 odd output",
		"",
		" ↑↓ select   enter details   esc back   q quit                      board 80×24",
	}, "\n")
	if got := Render(s, 80, 24, at(14, 5, 9), false); got != want {
		t.Errorf("empty frame\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderReadError: a read error is shown in the frame.
func TestRenderReadError(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x", Empty: true, Err: "file is not a database"}
	if got := Render(s, 80, 24, at(14, 5, 9), false); !strings.Contains(got, "error: file is not a database") {
		t.Errorf("error line missing:\n%s", got)
	}
}

// TestRenderHidesEmptyGroups: a group with no items gets no heading.
func TestRenderHidesEmptyGroups(t *testing.T) {
	s, now := fixture()
	s.Groups[1].Items = nil
	if got := Render(s, 80, 24, now, false); strings.Contains(got, "FLOW (") {
		t.Errorf("empty FLOW group shown:\n%s", got)
	}
}

// TestRenderSanitizesLedgerText: escape sequences and line breaks in ledger text
// never reach the terminal: no escape byte, and no extra line. The frame has the
// same number of lines as the clean one.
func TestRenderSanitizesLedgerText(t *testing.T) {
	s, now := fixture()
	clean := len(strings.Split(Render(s, 80, 28, now, false), "\n"))
	s.Groups[1].Items[0].Title = "bad\x1b[2Jtitle\nnext"
	s.Activity[4].Line = "x\x1b]0;evil\x07y"
	got := Render(s, 80, 28, now, false)
	if strings.Contains(got, "\x1b") || strings.Contains(got, "\x07") {
		t.Errorf("control character reached the frame: %q", got)
	}
	if n := len(strings.Split(got, "\n")); n != clean {
		t.Errorf("frame has %d lines, want %d (a line break in a title would add one)", n, clean)
	}
}

// TestRenderElapsedForDoneAndRunning: a done task shows its duration, a running
// one the time since creation.
func TestRenderElapsedForDoneAndRunning(t *testing.T) {
	now := at(15, 0, 0)
	done := board.Item{ID: "T-1", Created: at(14, 0, 0), Finished: at(14, 2, 5)}
	running := board.Item{ID: "T-2", Created: at(13, 0, 0)}
	if got := elapsed(done, now); got != "2m05s" {
		t.Errorf("done elapsed = %q, want 2m05s", got)
	}
	if got := elapsed(running, now); got != "2h00m" {
		t.Errorf("running elapsed = %q, want 2h00m", got)
	}
	if got := elapsed(board.Item{ID: "T-3"}, now); got != "" {
		t.Errorf("no creation time: elapsed = %q, want empty", got)
	}
}

// TestCutAndFit: cut counts runes, and fit puts a style around each piece after
// the cut, so an escape sequence is never split.
func TestCutAndFit(t *testing.T) {
	if got := cut("日本語abc", 2); got != "日本" {
		t.Errorf("cut = %q, want 日本", got)
	}
	if got := cut("abc", 0); got != "" {
		t.Errorf("cut to 0 = %q", got)
	}
	if got := fit([]part{{"abcdef", "\x1b[1m"}, {"gh", ""}}, 4, true); got != "\x1b[1mabcd\x1b[0m" {
		t.Errorf("fit = %q", got)
	}
}

// TestBuildGroupsOnlyKnownStatuses keeps the test of an unknown status honest:
// it is not shown anywhere.
func TestBuildGroupsOnlyKnownStatuses(t *testing.T) {
	s := board.Build("/r", []ledger.Task{{ID: "T-1", Status: "weird", CreatedAt: "2026-11-10T10:00:00Z"}}, nil, nil)
	for _, g := range s.Groups {
		if len(g.Items) != 0 {
			t.Errorf("%s has %d items for an unknown status", g.Name, len(g.Items))
		}
	}
}

// TestClosedTaskInClosedGroupNotInNeedsYou tests that a closed task is in the
// CLOSED group, not in NEEDS YOU or DONE.
func TestClosedTaskInClosedGroupNotInNeedsYou(t *testing.T) {
	tasks := []ledger.Task{
		{ID: "T-1", Status: "closed", Title: "closed task", Tier: "one-shot", CreatedAt: "2026-11-10T10:00:00Z"},
		{ID: "T-2", Status: "stopped", Title: "stopped task", Tier: "one-shot", CreatedAt: "2026-11-10T10:00:00Z"},
	}
	s := board.Build("/r", tasks, nil, nil)
	for _, g := range s.Groups {
		switch g.Name {
		case board.GroupClosed:
			if len(g.Items) != 1 || g.Items[0].ID != "T-1" {
				t.Errorf("CLOSED group: want T-1, got %v", g.Items)
			}
		case board.GroupNeeds:
			if len(g.Items) != 1 || g.Items[0].ID != "T-2" {
				t.Errorf("NEEDS YOU group: want T-2, got %v", g.Items)
			}
		case board.GroupDone:
			if len(g.Items) != 0 {
				t.Errorf("DONE group should be empty, got %v", g.Items)
			}
		}
	}
}

// TestRenderWidthOne: a one-column terminal gets one-rune lines.
func TestRenderWidthOne(t *testing.T) {
	s, now := fixture()
	for _, line := range strings.Split(Render(s, 1, 24, now, false), "\n") {
		if n := utf8.RuneCountInString(line); n > 1 {
			t.Errorf("width 1: line of %d runes %q", n, line)
		}
	}
}

// TestElapsedHoursFormat: from one hour on, the elapsed time is hours and
// minutes; 3600 seconds is exactly 1h00m and 3900 seconds is 1h05m.
func TestElapsedHoursFormat(t *testing.T) {
	now := at(15, 0, 0)
	if got := elapsed(board.Item{Created: now.Add(-3600 * time.Second)}, now); got != "1h00m" {
		t.Errorf("3600s = %q, want 1h00m", got)
	}
	if got := elapsed(board.Item{Created: now.Add(-3900 * time.Second)}, now); got != "1h05m" {
		t.Errorf("3900s = %q, want 1h05m", got)
	}
}

// TestSanitizeControls: DEL and the C1 controls become spaces, as do the C0
// controls; printable runes stay.
func TestSanitizeControls(t *testing.T) {
	if got := sanitize("a\x7f\u0080\u009fb\x1bc"); got != "a   b c" {
		t.Errorf("sanitize = %q, want \"a   b c\"", got)
	}
	if got := sanitize("日本 x"); got != "日本 x" {
		t.Errorf("printable runes changed: %q", got)
	}
}

// closedSnapshot is a CLOSED group with one task of the given title and no
// clock, so the landed line has no time to draw.
func closedSnapshot() board.Snapshot {
	return board.Snapshot{
		Repo: "/r/x",
		Groups: []board.Group{{Name: board.GroupClosed, Items: []board.Item{{
			ID: "T-2", Title: "closed task", Status: "closed",
			Line: board.Line{Kind: "close", Text: "x"},
		}}}},
	}
}

// TestRenderClosedTaskOnTheLandedLine: a closed task is drawn as its id on the
// landed line, never cut, whatever its title says. No frame draws the landed
// line, so it is read from landedRow.
func TestRenderClosedTaskOnTheLandedLine(t *testing.T) {
	s := closedSnapshot()
	s.Groups[0].Items[0].Title = strings.Repeat("x", 200)
	if got, want := lineText(landedRow(s, LineWidth(60)), LineWidth(60), false), "closed  T-2"; got != want {
		t.Errorf("landed line\n got: %q\nwant: %q", got, want)
	}
}

// TestKindColorsOfAPIEvents: api-block is drawn like escalate, api-clear like
// report.
func TestKindColorsOfAPIEvents(t *testing.T) {
	if kindSGR["api-block"] == "" || kindSGR["api-block"] != kindSGR["escalate"] {
		t.Errorf("api-block color = %q, want escalate's %q", kindSGR["api-block"], kindSGR["escalate"])
	}
	if kindSGR["api-clear"] == "" || kindSGR["api-clear"] != kindSGR["report"] {
		t.Errorf("api-clear color = %q, want report's %q", kindSGR["api-clear"], kindSGR["report"])
	}
}
