package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// detailsQuestions returns a snapshot with two open questions and no task:
// the second question carries no details.
func detailsQuestions(details []string) board.Snapshot {
	return board.Snapshot{
		Questions: []string{"D-1 what are the options?", "D-2 plain question"},
		Asked:     []time.Time{wideNow().Add(-3 * time.Minute), wideNow().Add(-2 * time.Minute)},
		Details:   details,
	}
}

// padBoxLine is a box content row with content padded to width cells.
func padBoxLine(content string, width int) string {
	pad := max(width-4-Cells(content), 0)
	return "│ " + content + strings.Repeat(" ", pad) + " │"
}

// boxContent is a plain box row's content, trimmed.
func boxContent(line string) string {
	line = strings.TrimPrefix(line, "│ ")
	line = strings.TrimSuffix(line, " │")
	return strings.TrimSpace(line)
}

// wantDetailsRows is the expected plain rows of needsDetailsRows, built from
// the folded lines: edge blank lines dropped, an interior blank line one blank
// row, every other line wrapped at room cells behind indent.
func wantDetailsRows(details string, room, width int, indent string) []string {
	folded := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(details)
	lines := strings.Split(folded, "\n")
	blank := func(s string) bool { return strings.TrimSpace(sanitize(s)) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	var rows []string
	for _, line := range lines {
		if blank(line) {
			rows = append(rows, padBoxLine("", width))
			continue
		}
		for _, chunk := range wrapWhole(sanitize(line), room) {
			rows = append(rows, padBoxLine(indent+chunk, width))
		}
	}
	return rows
}

// detailsItemRows is the head, question and answer command rows of a decision
// in the given form.
func detailsItemRows(s board.Snapshot, i, width int, narrow bool, now time.Time) []row {
	line := s.Questions[i]
	var asked time.Time
	if i < len(s.Asked) {
		asked = s.Asked[i]
	}
	if narrow {
		return narrowNeedsDecisionRows(line, asked, width, now)
	}
	return needsDecisionRows(line, asked, width, needsIDColumn(s, nil), now)
}

// detailsBoxWant is the full plain text of the box without details.
func detailsBoxWant(s board.Snapshot, width int, narrow bool, now time.Time) []string {
	const title = "! needs you ─ 2 decisions"
	top := "╭─ " + title + " " + strings.Repeat("─", width-5-Cells(title)) + "╮"
	bottom := "╰" + strings.Repeat("─", width-2) + "╯"
	out := []string{top}
	for i := range s.Questions {
		if i > 0 {
			out = append(out, padBoxLine("", width))
		}
		out = append(out, plainBox(detailsItemRows(s, i, width, narrow, now))...)
	}
	return append(out, bottom)
}

// TestNeedsBoxDetails: the needs-you box draws a question's details in full
// under its answer command, in both forms, folding CRLF, keeping interior
// empty lines as one empty row, dropping edge empty lines, sanitizing each
// line and never cutting a long line or a wide character.
func TestNeedsBoxDetails(t *testing.T) {
	long := strings.Repeat("x", 300)
	details := "\n" + long + "\n\n   \nline\r\npaired\n\x1b[31mred\x1b[0m\n漢字 wide\n"
	now := wideNow()
	for _, tc := range []struct {
		name   string
		width  int
		narrow bool
		room   int
		indent string
	}{
		{"wide", 110, false, needsTextRoom(110), needsGutter},
		{"narrow", 60, true, narrowNeedsQuestionRoom(60), "  "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := detailsQuestions([]string{details})
			wantDetails := wantDetailsRows(details, tc.room, tc.width, tc.indent)
			want := detailsBoxWant(s, tc.width, tc.narrow, now)
			// Insert the detail rows after the first item and its command row.
			headLen := 1 + len(detailsItemRows(s, 0, tc.width, tc.narrow, now))
			want = slices.Insert(want, headLen, wantDetails...)

			got := plainBox(needsBox(s, tc.width, now))
			if !slices.Equal(got, want) {
				t.Fatalf("box rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			for i, line := range got {
				if Cells(line) != tc.width {
					t.Errorf("row %d is %d cells, want %d: %q", i, Cells(line), tc.width, line)
				}
			}
			detail := got[headLen : headLen+len(wantDetails)]
			if len(detail) == 0 {
				t.Fatal("no detail rows drawn")
			}
			blankRows := 0
			for _, line := range detail {
				if boxContent(line) == "" {
					blankRows++
				}
			}
			if blankRows != 2 {
				t.Errorf("detail blank rows = %d, want 2 (one interior empty line and one blanks-only line)", blankRows)
			}
			if boxContent(detail[0]) == "" {
				t.Errorf("the leading empty line drew a row: %q", detail[0])
			}
			if boxContent(detail[len(detail)-1]) == "" {
				t.Errorf("the trailing empty line drew a row: %q", detail[len(detail)-1])
			}
			// The long line is broken, never cut: its rows rejoin to the line.
			longRows := len(wrapWhole(sanitize(long), tc.room))
			if longRows < 2 {
				t.Fatalf("long line fits in one row at room %d", tc.room)
			}
			var joined strings.Builder
			for _, line := range detail[:longRows] {
				joined.WriteString(boxContent(line))
			}
			if joined.String() != long {
				t.Errorf("long line rows rejoin to %d cells, want %d", joined.Len(), len(long))
			}
			// The CRLF pair stays two lines, the CJK line stays whole, and no
			// escape character reaches the output.
			all := strings.Join(detail, "\n")
			for _, phrase := range []string{"line", "paired", "漢字 wide"} {
				if !strings.Contains(all, phrase) {
					t.Errorf("detail rows lack %q", phrase)
				}
			}
			if strings.Contains(strings.Join(got, "\n"), "\x1b") {
				t.Error("an escape character reached the box output")
			}
		})
	}
}

// TestNeedsBoxWithoutDetails: with Details nil, with Details all empty strings
// and with Details shorter than Questions the box draws exactly today's shape,
// head, question and answer command only.
func TestNeedsBoxWithoutDetails(t *testing.T) {
	now := wideNow()
	for _, tc := range []struct {
		name   string
		width  int
		narrow bool
	}{
		{"wide", 110, false},
		{"narrow", 60, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nilSnap := detailsQuestions(nil)
			emptySnap := detailsQuestions([]string{"", ""})
			shortSnap := detailsQuestions([]string{""})
			want := detailsBoxWant(nilSnap, tc.width, tc.narrow, now)
			gotNil := plainBox(needsBox(nilSnap, tc.width, now))
			gotEmpty := plainBox(needsBox(emptySnap, tc.width, now))
			gotShort := plainBox(needsBox(shortSnap, tc.width, now))
			if !slices.Equal(gotNil, want) {
				t.Errorf("Details nil rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(gotNil, "\n"), strings.Join(want, "\n"))
			}
			if !slices.Equal(gotNil, gotEmpty) {
				t.Errorf("Details all empty rows differ from nil\n got:\n%s\nnil:\n%s",
					strings.Join(gotEmpty, "\n"), strings.Join(gotNil, "\n"))
			}
			if !slices.Equal(gotNil, gotShort) {
				t.Errorf("short Details rows differ from nil\n got:\n%s\nnil:\n%s",
					strings.Join(gotShort, "\n"), strings.Join(gotNil, "\n"))
			}
		})
	}
}

// TestScrollReachesDetails: details of 60 lines on a 60x12 board are reachable
// through the scroll keys, and the last detail line comes on screen, with a
// task below the box and without one.
func TestScrollReachesDetails(t *testing.T) {
	const width, height = 60, 12
	const marker = "LAST_DETAIL_MARKER"
	var lines []string
	for i := 1; i < 60; i++ {
		lines = append(lines, fmt.Sprintf("detail line %02d", i))
	}
	lines = append(lines, marker+" detail line 60")
	s := needsMainSnap()
	s.Questions = []string{"D-1 first question", "D-2 second question"}
	s.Asked = nil
	s.Details = []string{strings.Join(lines, "\n"), ""}
	none := s
	none.Groups = nil
	for _, tc := range []struct {
		name string
		s    board.Snapshot
	}{{"tasks", s}, {"no task", none}} {
		t.Run(tc.name, func(t *testing.T) {
			room := BodyRoom(tc.s, width, height)
			v := View{}.Place(tc.s, width, height)
			press := func(k term.Key) {
				t.Helper()
				v, _ = v.Apply(k, tc.s, room)
				if p := v.Place(tc.s, width, height); p.Top != v.Top {
					t.Fatalf("Top %d after the next tick, want %d", p.Top, v.Top)
				}
			}
			seen := false
			look := func() {
				for line := range strings.SplitSeq(RenderView(tc.s, v, width, height, wideNow(), false), "\n") {
					if strings.Contains(line, marker) {
						seen = true
					}
				}
			}
			// Up first marks the view as scrolled, so Down scrolls the body
			// instead of moving the selection.
			press(term.KeyUp)
			for range 200 {
				look()
				if seen {
					break
				}
				press(term.KeyDown)
			}
			if !seen {
				t.Errorf("%q never on screen", marker)
			}
		})
	}
}
