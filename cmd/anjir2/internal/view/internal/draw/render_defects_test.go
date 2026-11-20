package draw

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/board"
)

// headingLine matches the section headings of the frame: TEAM, ACTIVITY and the
// counted group headings.
var headingLine = regexp.MustCompile(`^(TEAM|ACTIVITY|(NEEDS YOU|FLOW|DONE|CLOSED) \(\d+\))$`)

// orphanSnapshot is frameSnapshot with a CLOSED group of five items and a DONE
// group of five. At 80 by 24 its CLOSED heading lands on the last row the frame
// keeps before the status line, so the frame has no room for its rows.
func orphanSnapshot() board.Snapshot {
	s := frameSnapshot()
	closed := &s.Groups[3].Items
	for _, id := range []string{"T-8", "T-9", "T-10", "T-11"} {
		*closed = append(*closed, board.Item{
			ID: id, Title: "retired idea", Tier: "one-shot", Status: "closed",
			Created: at(12, 0, 0), Finished: at(12, 30, 0),
			Line: board.Line{Kind: "close", Text: "no longer needed"},
		})
	}
	done := &s.Groups[2].Items
	*done = append(*done,
		board.Item{ID: "T-12", Title: "late fix", Tier: "one-shot", Status: "done",
			Created: at(13, 40, 0), Finished: at(13, 50, 0),
			Line: board.Line{Kind: "merge", Text: "landed on main"}},
		board.Item{ID: "T-13", Title: "late docs", Tier: "one-shot", Status: "done",
			Created: at(13, 45, 0), Finished: at(13, 55, 0),
			Line: board.Line{Kind: "merge", Text: "landed on main"}},
	)
	return s
}

// checkHeadingsHaveRows fails when a heading is the last line before the status
// line, or is followed by a blank line or another heading.
func checkHeadingsHaveRows(t *testing.T, label string, lines []string) {
	t.Helper()
	for i, line := range lines {
		if !headingLine.MatchString(line) {
			continue
		}
		if i+1 >= len(lines)-1 || lines[i+1] == "" || headingLine.MatchString(lines[i+1]) {
			t.Errorf("%s: heading %q has no row under it:\n%s", label, line, strings.Join(lines, "\n"))
			return
		}
	}
}

// TestRenderNoOrphanHeading: over every height from 5 to 40 at two widths, no
// heading of the frame is left without a row under it.
func TestRenderNoOrphanHeading(t *testing.T) {
	s, now := orphanSnapshot(), frameNow()
	for _, width := range []int{80, 100} {
		for h := 5; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, now, false), "\n")
			checkHeadingsHaveRows(t, "width "+strconv.Itoa(width)+" height "+strconv.Itoa(h), lines)
		}
	}
}

// TestRenderNoOrphanHeadingAt80x24: the CLOSED heading would be the last row
// before the status line; it is dropped, and the frame ends with the DONE rows.
func TestRenderNoOrphanHeadingAt80x24(t *testing.T) {
	want := strings.Join([]string{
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
		"T-7  tidy the ledger notes and the board docs for the next re…  reviewed  0m29s",
		"    write ▸  test ·  review ·  land ·",
		"",
		"ACTIVITY",
		"14:04:40 T-7 dispatch code-writer opencode / nemotron",
		"14:04:30 T-6 test go test: running",
		"14:04:05 T-6 dispatch code-writer pi / qwen",
		"14:03:00 T-4 escalate verify: blocking, the retry never clears the session",
		"14:00:00 T-4 tier reviewed: touches several modules",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got := Render(orphanSnapshot(), 80, 24, frameNow(), false); got != want {
		t.Errorf("frame 80x24 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderActivityHeadingHasEntries: at every height from 17 to 40 the ACTIVITY
// heading, when drawn, has an entry under it, and the feed is drawn at some
// height.
func TestRenderActivityHeadingHasEntries(t *testing.T) {
	s, now := orphanSnapshot(), frameNow()
	feeds := 0
	for _, width := range []int{80, 100} {
		for h := 17; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, now, false), "\n")
			for i, line := range lines {
				if line != "ACTIVITY" {
					continue
				}
				feeds++
				if i+1 >= len(lines)-1 || lines[i+1] == "" || headingLine.MatchString(lines[i+1]) {
					t.Errorf("%dx%d: ACTIVITY has no entry under it:\n%s", width, h, strings.Join(lines, "\n"))
				}
			}
		}
	}
	if feeds == 0 {
		t.Error("no frame in the grid drew the activity feed")
	}
}

// fiveStageItem is a task with the five stages of the stage row tests.
func fiveStageItem() board.Item {
	return board.Item{
		ID: "T-4", Title: "fix the login", Tier: "reviewed", Status: "stopped",
		Created: at(14, 0, 0),
		Stages: []board.Stage{
			{Name: "write", State: board.StateDone},
			{Name: "test", State: board.StateDone},
			{Name: "review", State: board.StateDone, Note: "ok"},
			{Name: "verify", State: board.StateFailed},
			{Name: "land", State: board.StateWaiting},
		},
	}
}

// TestStageRowWholeStages: at widths 30 to 60 the stage row is at most the
// width, and it is either all five stages or whole stages ending in "…" right
// after the last one shown. It never ends inside a stage.
func TestStageRowWholeStages(t *testing.T) {
	allowed := []string{"write ✓", "test ✓", "review ✓ (ok)", "verify ✗", "land ·"}
	full := "    write ✓  test ✓  review ✓ (ok)  verify ✗  land ·"
	want := map[int]string{
		30: "    write ✓  test ✓…",
		40: "    write ✓  test ✓  review ✓ (ok)…",
		50: "    write ✓  test ✓  review ✓ (ok)  verify ✗…",
		60: full,
	}
	for _, width := range []int{30, 40, 50, 60} {
		line := fit(stageRow(fiveStageItem(), width).parts, width, false)
		if n := utf8.RuneCountInString(line); n > width {
			t.Errorf("width %d: stage row has %d runes: %q", width, n, line)
		}
		if line != want[width] {
			t.Errorf("width %d: stage row\n got: %q\nwant: %q", width, line, want[width])
		}
		body := strings.TrimPrefix(line, "    ")
		body = strings.TrimSuffix(body, "…")
		for _, piece := range strings.Split(body, "  ") {
			if !slices.Contains(allowed, piece) {
				t.Errorf("width %d: piece %q is not a whole stage in %q", width, piece, line)
			}
		}
		if !strings.HasSuffix(line, "…") && line != full {
			t.Errorf("width %d: row neither whole nor ends in …: %q", width, line)
		}
	}
}

// TestStageRowNoStageFits: when not even the first stage fits, the row is the
// indent and "…".
func TestStageRowNoStageFits(t *testing.T) {
	if got := fit(stageRow(fiveStageItem(), 9).parts, 9, false); got != "    …" {
		t.Errorf("width 9: stage row = %q, want the indent and …", got)
	}
}

// TestRenderColorKeepsPlainTextAtSizes: with colors the frame, without its
// escape codes, is the plain frame, at the compact, usual and large sizes.
func TestRenderColorKeepsPlainTextAtSizes(t *testing.T) {
	s, now := orphanSnapshot(), frameNow()
	codes := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for _, size := range [][2]int{{60, 14}, {80, 24}, {100, 40}} {
		plain := Render(s, size[0], size[1], now, false)
		colored := Render(s, size[0], size[1], now, true)
		if got := codes.ReplaceAllString(colored, ""); got != plain {
			t.Errorf("%dx%d: colored frame without its codes differs from the plain frame\n got:\n%s\nwant:\n%s",
				size[0], size[1], got, plain)
		}
	}
}

// TestRenderOrphanSnapshotPlain60x14 is the compact frame of the orphan snapshot,
// for the record of the frame at 60 by 14.
func TestRenderOrphanSnapshotPlain60x14(t *testing.T) {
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
		"done: 5  T-3  landed",
		"14:04:40 T-7 dispatch code-writer opencode / nemotron",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got := Render(orphanSnapshot(), 60, 14, frameNow(), false); got != want {
		t.Errorf("frame 60x14 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}
