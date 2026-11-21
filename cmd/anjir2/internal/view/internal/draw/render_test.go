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
// no team, so its frames show no TEAM section.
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

// TestRenderGolden: the whole full frame at 80 by 24: the one-line header, the
// open tasks as a grid (its stages are all "-", the fixture has none), the
// finished rows, and the feed with all six entries, newest first.
func TestRenderGolden(t *testing.T) {
	s, now := fixture()
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 x  · test  🐕 off",
		"",
		"task  title                  tier      write test review fix verify land   time",
		"T-4   fix the login          reviewed    -    -     -     -    -     -    3m00s",
		"      └ stopped: watchdog: waiting for folder trust",
		"T-5   add the board          one-shot    -    -     -     -    -     -    1m09s",
		"      └ code-writer pi/qwen",
		"",
		"✓ T-3  old change  30m00s  landed",
		"- T-2  closed task  30m00s  no longer needed",
		"",
		"ACTIVITY",
		"14:04:30 T-5 test go test: running",
		"14:04:05 T-5 dispatch code-writer pi / qwen",
		"14:03:00 T-4 escalate watchdog: waiting for folder trust",
		"14:00:10 T-4 tier reviewed: touches several modules",
		"13:31:00 T-3 merge landed on main",
		"12:30:00 T-2 close no longer needed",
	}, "\n")
	if got := Render(s, 80, 24, now, false); got != want {
		t.Errorf("frame mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderFeedFillsRemainingHeight: a full frame of height 17 gives the feed
// the rows left after the groups: a blank line, its heading and the five
// newest entries. Height 16 is the compact layout, which has no feed.
func TestRenderFeedFillsRemainingHeight(t *testing.T) {
	s, now := fixture()
	lines := strings.Split(Render(s, 80, 17, now, false), "\n")
	if len(lines) != 17 || lines[10] != "" || lines[11] != "ACTIVITY" || lines[12] != "14:04:30 T-5 test go test: running" {
		t.Errorf("height 17: %d lines, want the feed with its newest entry first:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if got := Render(s, 80, 16, now, false); strings.Contains(got, "ACTIVITY") || len(strings.Split(got, "\n")) > 16 {
		t.Errorf("height 16: want the compact frame with no feed:\n%s", got)
	}
}

// TestRenderNeverExceedsHeight: a short terminal keeps only the first lines.
// The compact layout of this fixture is the header, the by-name rows with their
// "└" rows and the done row (nine lines), so it stops there.
func TestRenderNeverExceedsHeight(t *testing.T) {
	s, now := fixture()
	for h := 1; h <= 25; h++ {
		if n := len(strings.Split(Render(s, 80, h, now, false), "\n")); n > h {
			t.Errorf("height %d: %d lines", h, n)
		}
	}
	if n := len(strings.Split(Render(s, 80, 10, now, false), "\n")); n != 9 {
		t.Errorf("height 10: %d lines, want the 5 compact body rows and 3 feed rows", n)
	}
}

// TestRenderCutsTitleByRunes: a title of multi-byte runes is cut to the room
// left, by runes, with the ellipsis at the cut, and the row is exactly the
// width in runes. At 61 columns the body is the by-name rows: "<id> <symbol>
// <stage>  <title>  <time>".
func TestRenderCutsTitleByRunes(t *testing.T) {
	s, now := fixture()
	s.Groups[0].Items[0].Title = strings.Repeat("日本語", 20)
	lines := strings.Split(Render(s, 61, 20, now, false), "\n") // lines are cut to width-1
	// Room for the title: 60 - 9 ("T-4 - -  ") - 7 ("  3m00s") = 44.
	want := "T-4 - -  " + strings.Repeat("日本語", 14) + "日…  3m00s"
	if lines[2] != want {
		t.Errorf("line = %q\nwant   %q", lines[2], want)
	}
	if n := utf8.RuneCountInString(lines[2]); n != 60 {
		t.Errorf("line has %d runes, want 60", n)
	}
	if !utf8.ValidString(lines[2]) {
		t.Error("line is not valid UTF-8")
	}
}

// TestRenderLinesFitWidth: every line of a frame is at most width runes, also
// for a feed line that is longer than the terminal.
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
// the codes removed the frame is the plain frame.
func TestRenderColorKeepsText(t *testing.T) {
	s, now := fixture()
	plain := Render(s, 80, 20, now, false)
	colored := Render(s, 80, 20, now, true)
	if !strings.Contains(colored, "\x1b[1;35m") || !strings.Contains(colored, "\x1b[1;31m") {
		t.Error("colored frame has no group or kind color")
	}
	if got := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAllString(colored, ""); got != plain {
		t.Errorf("colored text differs from the plain frame\n got: %q\nwant: %q", got, plain)
	}
	if strings.Contains(plain, "\x1b") {
		t.Error("plain frame contains an escape byte")
	}
}

// TestRenderEmptyLedger: no tasks shows the message under the header, then the
// feed's heading and its "no events yet".
func TestRenderEmptyLedger(t *testing.T) {
	s := board.Snapshot{Repo: "/r/x", Empty: true}
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 x  · test  🐕 off",
		"no anjir2 tasks yet in /r/x",
		"",
		"ACTIVITY",
		"no events yet",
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

// closedSnapshot is a CLOSED group with one task of the given title and the
// reason "x", and no clock, so the row has no elapsed time.
func closedSnapshot(title string) board.Snapshot {
	return board.Snapshot{
		Repo: "/r/x",
		Groups: []board.Group{{Name: board.GroupClosed, Items: []board.Item{{
			ID: "T-2", Title: title, Status: "closed",
			Line: board.Line{Kind: "close", Text: "x"},
		}}}},
	}
}

// TestRenderClosedTaskTitleFits: a closed task whose title fits is kept whole:
// "- <id>  <title>  <reason>", with the reason after two spaces.
func TestRenderClosedTaskTitleFits(t *testing.T) {
	s := closedSnapshot("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz12345678")
	lines := strings.Split(Render(s, 80, 24, at(14, 5, 9), false), "\n")
	// Line 0 is the header, line 1 the CLOSED heading, line 2 the task.
	want := "- T-2  ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz12345678  x"
	if lines[2] != want {
		t.Errorf("closed task line\n got: %q\nwant: %q", lines[2], want)
	}
	// "- T-2  " (7) + title (60) + "  x" (3) = 70
	if n := utf8.RuneCountInString(lines[2]); n != 70 {
		t.Errorf("line has %d runes, want 70", n)
	}
}

// TestRenderClosedTaskTitleDoesNotFit: a closed task with a title that does
// not fit is cut with "…", the reason stays, and the row is exactly the width.
func TestRenderClosedTaskTitleDoesNotFit(t *testing.T) {
	s := closedSnapshot("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz12345678901234567890")
	lines := strings.Split(Render(s, 81, 24, at(14, 5, 9), false), "\n") // cut to width-1
	if n := utf8.RuneCountInString(lines[2]); n != 80 {
		t.Errorf("line has %d runes, want 80", n)
	}
	if !strings.HasSuffix(lines[2], "…  x") {
		t.Errorf("line does not end with \"…  x\": %q", lines[2])
	}
}

// TestRenderClosedTaskTitleBoundary: at the width where the title just fits it
// is whole; one column less and it is cut by one rune.
func TestRenderClosedTaskTitleBoundary(t *testing.T) {
	s := closedSnapshot("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz12345678")
	// At width 71 (cut to 70) the row is exactly the title, so nothing is cut.
	lines := strings.Split(Render(s, 71, 24, at(14, 5, 9), false), "\n")
	if n := utf8.RuneCountInString(lines[2]); n != 70 || strings.Contains(lines[2], "…") {
		t.Errorf("width 70: %d runes, line %q; want 70 runes uncut", n, lines[2])
	}
	// At width 70 (cut to 69) the title is cut by one rune, with the ellipsis.
	lines = strings.Split(Render(s, 70, 24, at(14, 5, 9), false), "\n")
	if n := utf8.RuneCountInString(lines[2]); n != 69 || !strings.Contains(lines[2], "…") {
		t.Errorf("width 69: %d runes, line %q; want 69 runes with the ellipsis", n, lines[2])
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
