package draw

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// headingLine matches the one section heading the frame still draws: the
// questions. The TEAM block, the feed and the counted group headings are gone.
var headingLine = regexp.MustCompile(`^(Questions waiting for the user)$`)

// removedHeadings are the headings and blocks the board no longer draws.
var removedHeadings = []string{"NEEDS YOU (", "FLOW (", "DONE (", "CLOSED (", "TEAM", "ACTIVITY"}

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

// checkHeadingsHaveRows fails the test when a heading is the last line before
// the status line, or is followed by a blank line or another heading.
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

// TestRenderNoOrphanHeading: over every height from 5 to 40 at two widths, the
// questions heading, when drawn, is not left without a row under it.
func TestRenderNoOrphanHeading(t *testing.T) {
	s, now := orphanSnapshot(), frameNow()
	s.Questions = []string{"may I rewrite the history of main?"}
	for _, width := range []int{80, 100} {
		for h := 5; h <= 40; h++ {
			lines := strings.Split(Render(s, width, h, now, false), "\n")
			checkHeadingsHaveRows(t, "width "+strconv.Itoa(width)+" height "+strconv.Itoa(h), lines)
		}
	}
}

// TestRenderNoRemovedHeadingOrShortColumn: over every width from 1 to 120 and
// every height from 1 to 50, no frame draws the old board's headings and
// blocks, or a single-letter stage column.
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
// for the record of the frame at 60 by 14: the two header lines, the narrow
// strip, the narrow needs-you box of T-4, the narrow ticket card box with the
// rows TestRenderFrame60x14 draws, and the narrow footer.
func TestRenderOrphanSnapshotPlain60x14(t *testing.T) {
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR! shop                                      14:05",
		"watchdog ○ off",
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
		" ↑↓ select  enter details  q quit                     60×14",
	}, "\n")
	if got := Render(orphanSnapshot(), 60, 14, frameNow(), false); got != want {
		t.Errorf("frame 60x14 mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}
