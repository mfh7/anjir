package draw

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestRenderViewGoldenScrolledList: a compact list of ten FLOW tasks in 60 by 14,
// with the last task selected through Apply. The body starts at row 2 (Top 2):
// the team line and the NEEDS YOU heading scroll out of the body, and the
// header and the status line stay.
func TestRenderViewGoldenScrolledList(t *testing.T) {
	s := frameSnapshot()
	for i := 20; i < 28; i++ {
		s.Groups[1].Items = append(s.Groups[1].Items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "queued task", Tier: "one-shot", Status: "working",
			Stages: []board.Stage{{Name: "write", State: board.StateActive}},
			Line:   board.Line{Kind: "dispatch", Text: "x"},
		})
	}
	v, _ := View{}.Place(s, 14).Apply(term.KeyEnd, s, BodyRoom(s, 14))
	if v.Selected != "T-27" || v.Top != 2 {
		t.Fatalf("End: selected %q, Top %d; want T-27 and 2", v.Selected, v.Top)
	}
	got := RenderView(s, v, 60, 14, frameNow(), false)
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ AnjiR!  📦 shop  · test  🐕 off",
		"  T-4  fix the login  reviewed  5m09s",
		"FLOW (10)",
		"  T-6  add the board  one-shot  1m09s",
		"  T-7  tidy the ledger notes and the boar…  reviewed  0m29s",
		"  T-20  queued task  one-shot",
		"  T-21  queued task  one-shot",
		"  T-22  queued task  one-shot",
		"  T-23  queued task  one-shot",
		"  T-24  queued task  one-shot",
		"  T-25  queued task  one-shot",
		"  T-26  queued task  one-shot",
		"> T-27  queued task  one-shot",
		"watchdog: running (heartbeat 12s ago)",
	}, "\n")
	if got != want {
		t.Errorf("scrolled frame mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// trimLines is the frame with the trailing blanks of each line removed.
func trimLines(frame string) string {
	lines := strings.Split(frame, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Join(lines, "\n")
}

// sgrRE matches the styles of a frame.
var sgrRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestRenderViewColorKeepsPlainText: with colors, every frame of the golden set
// is the plain frame once its styles are removed, the selected row is in reverse
// video from its first column to the width, and no other task row is.
func TestRenderViewColorKeepsPlainText(t *testing.T) {
	s := frameSnapshot()
	for _, size := range [][2]int{{100, 40}, {80, 24}, {60, 14}} {
		// The compact layout has no row for CLOSED, and its DONE summary is not
		// a task row. In a full frame whose body does not fit beside the feed,
		// DONE and CLOSED are shortened first, so their older tasks have no row
		// on screen there either.
		sels := []string{"T-4", "T-6", "T-7"}
		if size[1] >= 40 {
			sels = []string{"T-4", "T-1", "T-5", "T-6", "T-7"}
		}
		for _, sel := range sels {
			v := View{Selected: sel}
			plain := RenderView(s, v, size[0], size[1], frameNow(), false)
			colored := RenderView(s, v, size[0], size[1], frameNow(), true)
			// The selected row is padded with blanks to the width, so trailing
			// blanks are not compared.
			if got := trimLines(sgrRE.ReplaceAllString(colored, "")); got != trimLines(plain) {
				t.Errorf("%dx%d %s: colored frame without its styles differs from the plain frame", size[0], size[1], sel)
			}
			marked := 0
			for _, line := range strings.Split(colored, "\n") {
				if !strings.Contains(line, "\x1b[7m") {
					continue
				}
				marked++
				if !strings.HasPrefix(line, "\x1b[7m> ") {
					t.Errorf("%dx%d %s: reverse row does not start with the marker: %q", size[0], size[1], sel, line)
				}
				if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != size[0]-1 {
					t.Errorf("%dx%d %s: reverse row is %d runes, want %d", size[0], size[1], sel, n, size[0]-1)
				}
			}
			if marked != 1 {
				t.Errorf("%dx%d %s: %d reverse rows, want 1", size[0], size[1], sel, marked)
			}
		}
	}
}
