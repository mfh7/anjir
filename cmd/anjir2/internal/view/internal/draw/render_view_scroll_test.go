package draw

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestRenderViewGoldenScrolledList: a compact list of eleven tasks in 60 by 14,
// with the last task selected through Apply. The body is the narrow needs-you box
// of T-4 (six rows) over the narrow ticket card box, taller than the room: the
// fit gives up the card detail rows it can and the view scrolls to the selection,
// so the body is the box's last ten rows, the bottom border under them. The needs
// rows alone make End settle at Top 31. The two header lines, the strip and the
// narrow footer stay.
func TestRenderViewGoldenScrolledList(t *testing.T) {
	s := frameSnapshot()
	for i := 20; i < 28; i++ {
		s.Groups[1].Items = append(s.Groups[1].Items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "queued task", Tier: "one-shot", Status: "working",
			Stages: []board.Stage{{Name: "write", State: board.StateActive}},
			Line:   board.Line{Kind: "dispatch", Text: "x"},
		})
	}
	v, _ := View{}.Place(s, 60, 14).Apply(term.KeyEnd, s, BodyRoom(s, 60, 14))
	if v.Selected != "T-27" || v.Top != 31 {
		t.Fatalf("End: selected %q, Top %d; want T-27 and 31", v.Selected, v.Top)
	}
	got := RenderView(s, v, 60, 14, frameNow(), false)
	want := strings.Join([]string{
		"ʕ•ᴥ•ʔ shop                                             14:05",
		"watchdog ○ off",
		" NEEDS YOU 1    ▸ 10 running",
		"│ ▸ T-25  write                                            │",
		"│   queued task                                            │",
		"│   write ▸                                                │",
		"│ ▸ T-26  write                                            │",
		"│   queued task                                            │",
		"│   write ▸                                                │",
		"│ ▸>T-27  write                                            │",
		"│   queued task                                            │",
		"│   write ▸                                                │",
		"╰──────────────────────────────────────────────────────────╯",
		" ↑↓ select  enter details  q quit                     60×14",
	}, "\n")
	if got != want {
		t.Errorf("scrolled frame mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
}

// sgrRE matches the styles of a frame.
var sgrRE = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// TestRenderViewColorKeepsPlainText: with colors, every frame of the golden set
// is the plain frame once its styles are removed. A wide frame marks the selected
// task with ">" after the glyph in the plain frame and reverses the content of
// its box row, between the borders, with colours. The narrow frame draws the same
// card box, so its rule is the same: the blank after the glyph stays blank, and
// the coloured frame without its styles is the unselected plain frame.
func TestRenderViewColorKeepsPlainText(t *testing.T) {
	s := frameSnapshot()
	// The 60-column frame draws the card box. Its selected head row reverses only
	// the content between the borders, and only a plain frame writes the ">"
	// mark, so the coloured frame is the unselected plain one without its styles.
	// The body is the needs-you box of T-4 (six rows) over the card box, and the
	// room shows ten rows: the selection scrolls the body to its own Top, 0 for
	// T-4, 3 for T-6 and 7 for T-7, so the unselected frame is drawn at that Top.
	for _, sel := range []string{"T-4", "T-6", "T-7"} {
		top := 0
		switch sel {
		case "T-6":
			top = 3
		case "T-7":
			top = 7
		}
		unmarked := RenderView(s, View{Top: top}, 60, 14, frameNow(), false)
		colored := RenderView(s, View{Selected: sel, Top: top}, 60, 14, frameNow(), true)
		if got := sgrRE.ReplaceAllString(colored, ""); got != unmarked {
			t.Errorf("60x14 %s: colored frame without its styles differs from the unselected frame\n got:\n%s\nwant:\n%s", sel, got, unmarked)
		}
		marked := 0
		for _, line := range strings.Split(colored, "\n") {
			if !strings.Contains(line, reverseSGR) {
				continue
			}
			marked++
			if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
				t.Errorf("60x14 %s: the selected row reverses its border: %q", sel, line)
			}
			if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != 60 {
				t.Errorf("60x14 %s: reverse row is %d runes, want the pane's 60", sel, n)
			}
			if plain := sgrRE.ReplaceAllString(line, ""); !strings.Contains(plain, " "+sel+" ") {
				t.Errorf("60x14 %s: the reversed row is not the selected task: %q", sel, line)
			}
		}
		if marked != 1 {
			t.Errorf("60x14 %s: %d reverse rows, want 1", sel, marked)
		}
	}
	// The 80-column frame draws the card box too.
	unmarked := Render(s, 80, 24, frameNow(), false)
	for _, sel := range []string{"T-4", "T-6", "T-7"} {
		colored := RenderView(s, View{Selected: sel}, 80, 24, frameNow(), true)
		if got := sgrRE.ReplaceAllString(colored, ""); got != unmarked {
			t.Errorf("80x24 %s: colored frame without its styles differs from the unselected frame\n got:\n%s\nwant:\n%s", sel, got, unmarked)
		}
		marked := 0
		for _, line := range strings.Split(colored, "\n") {
			if !strings.Contains(line, reverseSGR) {
				continue
			}
			marked++
			if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
				t.Errorf("80x24 %s: the selected row reverses its border: %q", sel, line)
			}
			if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != 80 {
				t.Errorf("80x24 %s: reverse row is %d runes, want the pane's 80", sel, n)
			}
			if plain := sgrRE.ReplaceAllString(line, ""); !strings.Contains(plain, " "+sel+" ") {
				t.Errorf("80x24 %s: the reversed row is not the selected task: %q", sel, line)
			}
		}
		if marked != 1 {
			t.Errorf("80x24 %s: %d reverse rows, want 1", sel, marked)
		}
	}

	// The wide frames at 100 columns: the box keeps its borders and its width,
	// and the selection changes no other cell.
	unmarked = Render(s, 100, 40, frameNow(), false)
	for _, sel := range []string{"T-4", "T-6", "T-7"} {
		v := View{Selected: sel}
		plain := RenderView(s, v, 100, 40, frameNow(), false)
		colored := RenderView(s, v, 100, 40, frameNow(), true)
		if got := sgrRE.ReplaceAllString(colored, ""); got != unmarked {
			t.Errorf("100x40 %s: the colours of the selection change the text\n got:\n%s\nwant:\n%s", sel, got, unmarked)
		}
		if got := strings.Replace(plain, ">", " ", 1); got != unmarked {
			t.Errorf("100x40 %s: the plain mark changes another cell\n got:\n%s\nwant:\n%s", sel, got, unmarked)
		}
		marked := 0
		for _, line := range strings.Split(colored, "\n") {
			if !strings.Contains(line, "\x1b[7m") {
				continue
			}
			marked++
			if !strings.HasPrefix(line, dim+"│ "+reset) || !strings.HasSuffix(line, dim+" │"+reset) {
				t.Errorf("100x40 %s: the selected row reverses its border: %q", sel, line)
			}
			if n := utf8.RuneCountInString(sgrRE.ReplaceAllString(line, "")); n != 100 {
				t.Errorf("100x40 %s: reverse row is %d runes, want the pane's 100", sel, n)
			}
			if !strings.Contains(sgrRE.ReplaceAllString(line, ""), " "+sel+" ") {
				t.Errorf("100x40 %s: the reversed row is not the selected task: %q", sel, line)
			}
		}
		if marked != 1 {
			t.Errorf("100x40 %s: %d reverse rows, want 1", sel, marked)
		}
	}
}

// TestSettleUsesTheGridRows: many working tasks in a pane wide enough for the
// grid: settling Place and then End puts the last task's row in the frame, with
// the selection marker. Settle and the render must use one row geometry, the
// frame's at its real width, so the grid header does not push the selection
// out of the window.
func TestSettleUsesTheGridRows(t *testing.T) {
	s := frameSnapshot()
	s.Team = nil
	s.Groups = []board.Group{{Name: board.GroupWorking}}
	for i := 9; i <= 34; i++ {
		s.Groups[0].Items = append(s.Groups[0].Items, board.Item{
			ID: fmt.Sprintf("T-%d", i), Title: "queued task", Tier: "one-shot", Status: "working",
			Created: at(14, 0, 0),
			Stages:  []board.Stage{{Name: "write", State: board.StateActive}},
		})
	}
	v, _ := View{}.Place(s, 100, 17).Apply(term.KeyEnd, s, BodyRoom(s, 100, 17))
	if v.Selected != "T-34" {
		t.Fatalf("End: selected %q, want T-34", v.Selected)
	}
	frame := RenderView(s, v, 100, 17, frameNow(), false)
	if !slices.ContainsFunc(strings.Split(frame, "\n"), func(l string) bool {
		return strings.Contains(l, "▸>T-34 ")
	}) {
		t.Errorf("the selected row is not in the frame:\n%s", frame)
	}
}
