package draw

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// headingLine matches the section headings the frame still draws: TEAM and
// ACTIVITY. The counted group headings and FLOW (last 3) are gone.
var headingLine = regexp.MustCompile(`^(TEAM|ACTIVITY)$`)

// removedHeadings are the headings the board no longer draws.
var removedHeadings = []string{"NEEDS YOU (", "FLOW (", "DONE (", "CLOSED ("}

// orphanSnapshot is frameSnapshot with a CLOSED group of five items and a DONE
// group of five.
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

// TestRenderNoRemovedHeadingOrShortColumn: over every width from 1 to 120 and
// every height from 1 to 50, no frame draws a counted group heading, the FLOW
// (last 3) heading, or a single-letter stage column.
func TestRenderNoRemovedHeadingOrShortColumn(t *testing.T) {
	s, now := orphanSnapshot(), frameNow()
	for w := 1; w <= 120; w++ {
		for h := 1; h <= 50; h++ {
			frame := Render(s, w, h, now, false)
			for _, gone := range removedHeadings {
				if strings.Contains(frame, gone) {
					t.Fatalf("%dx%d: frame has the removed heading %q:\n%s", w, h, gone, frame)
				}
			}
			if strings.Contains(frame, " w t f r l") {
				t.Fatalf("%dx%d: frame has single-letter stage columns:\n%s", w, h, frame)
			}
		}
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
		"T-4 ✗ verify  fix the login                           5m09s",
		"    └ stopped: verify: blocking, the retry never clears th…",
		"T-6 ▸ test    add the board                           1m09s",
		"    └ code-writer pi/qwen · test running",
		"T-7 ▸ write   tidy the ledger notes and the board d…  0m29s",
		"    └ code-writer opencode/nemotron · writing",
		"done: 5  T-3  landed",
		"14:04:40 T-7 dispatch code-writer opencode / nemotron",
		"14:04:30 T-6 test go test: running",
		"14:04:05 T-6 dispatch code-writer pi / qwen",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got := Render(orphanSnapshot(), 60, 14, frameNow(), false); got != want {
		t.Errorf("frame 60x14 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}
