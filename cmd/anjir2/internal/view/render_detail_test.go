package view

import (
	"fmt"
	"strings"
	"testing"
)

// detailSample is the text of the detail golden frames: four lines, no
// trailing newline.
const detailSample = "Task: T-1 — Add the board\nStatus: working\n- worker pi / qwen\nDiffstat: 1 file changed"

// The golden frames of the detail view with color off: the sample at 100x40,
// 80x24 and 60x14. Each row is a line of the frame; the blank rows are the
// text room under the four lines, and the last row is the status line.

var detailFrame100x40 = []string{
	"anjir2  T-1  (detail)",
	"Task: T-1 — Add the board",
	"Status: working",
	"- worker pi / qwen",
	"Diffstat: 1 file changed",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"Esc/q back  ^C quit  ↑↓ PgUp PgDn Home End scroll  1-4/4",
}

var detailFrame80x24 = []string{
	"anjir2  T-1  (detail)",
	"Task: T-1 — Add the board",
	"Status: working",
	"- worker pi / qwen",
	"Diffstat: 1 file changed",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"Esc/q back  ^C quit  ↑↓ PgUp PgDn Home End scroll  1-4/4",
}

var detailFrame60x14 = []string{
	"anjir2  T-1  (detail)",
	"Task: T-1 — Add the board",
	"Status: working",
	"- worker pi / qwen",
	"Diffstat: 1 file changed",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"",
	"Esc/q back  ^C quit  ↑↓ PgUp PgDn Home End scroll  1-4/4",
}

// TestRenderDetailGolden: the three golden frames, byte for byte, with no
// escape code.
func TestRenderDetailGolden(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		want          []string
	}{
		{"100x40", 100, 40, detailFrame100x40},
		{"80x24", 80, 24, detailFrame80x24},
		{"60x14", 60, 14, detailFrame60x14},
	} {
		got := RenderDetail("T-1", detailSample, 0, tc.width, tc.height, false)
		if want := strings.Join(tc.want, "\n"); got != want {
			t.Errorf("%s frame mismatch\n got:\n%s\nwant:\n%s", tc.name, got, want)
		}
		if strings.Contains(got, "\x1b") {
			t.Errorf("%s: escape code with color off", tc.name)
		}
	}
}

// TestRenderDetailColor: with color on the header is bold and the status line
// dim, and each is reset at its end.
func TestRenderDetailColor(t *testing.T) {
	got := RenderDetail("T-1", "a\tb\x01c", 0, 40, 4, true)
	want := "\x1b[1manjir2  T-1  (detail)\x1b[0m\na    b?c\n\n\x1b[2mEsc/q back  ^C quit  1-1/1\x1b[0m"
	if got != want {
		t.Errorf("color frame:\n got %q\nwant %q", got, want)
	}
}

// TestRenderDetailWrapsLongLines: a line longer than the width is hard-wrapped
// every width runes, and the status line counts the wrapped lines.
func TestRenderDetailWrapsLongLines(t *testing.T) {
	got := RenderDetail("T-1", strings.Repeat("abcdefghij", 3), 0, 13, 6, false) // cut to 12
	want := strings.Join([]string{
		"anjir2  T-1 ",
		"abcdefghijab",
		"cdefghijabcd",
		"efghij",
		"",
		"Esc/q back  ",
	}, "\n")
	if got != want {
		t.Errorf("wrapped frame:\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderDetailTabAndControl: a tab is four spaces, another control byte is
// "?", and a rune is one column whatever its size in bytes.
func TestRenderDetailTabAndControl(t *testing.T) {
	got := RenderDetail("T-1", "a\tb\x01c\nü→x", 0, 80, 5, false)
	rows := strings.Split(got, "\n")
	if rows[1] != "a    b?c" || rows[2] != "ü→x" {
		t.Errorf("tab and control rows: %q, %q; want %q and %q", rows[1], rows[2], "a    b?c", "ü→x")
	}
}

// TestRenderDetailEmptyText: the empty text shows "(no detail)" and no lines.
func TestRenderDetailEmptyText(t *testing.T) {
	got := RenderDetail("T-1", "", 0, 80, 5, false)
	want := strings.Join([]string{
		"anjir2  T-1  (detail)",
		"(no detail)",
		"",
		"",
		"Esc/q back  ^C quit  ↑↓ PgUp PgDn Home End scroll  0-0/0",
	}, "\n")
	if got != want {
		t.Errorf("empty detail:\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderDetailScrolled: from top 3 the frame shows lines 4 to 6 and the
// status line says 4-6/8; a width below 60 drops the scroll keys from it.
func TestRenderDetailScrolled(t *testing.T) {
	got := RenderDetail("T-1", "1\n2\n3\n4\n5\n6\n7\n8", 3, 40, 5, false)
	want := strings.Join([]string{
		"anjir2  T-1  (detail)",
		"4",
		"5",
		"6",
		"Esc/q back  ^C quit  4-6/8",
	}, "\n")
	if got != want {
		t.Errorf("scrolled frame:\n got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderDetailTopClamps: a top past the end shows the last full page, and
// the frame never has more rows than its height, at any size.
func TestRenderDetailTopClamps(t *testing.T) {
	got := RenderDetail("T-1", "1\n2\n3\n4\n5\n6\n7\n8", 99, 40, 5, false)
	if !strings.Contains(got, "\n6\n7\n8\nEsc/q back  ^C quit  6-8/8") {
		t.Errorf("top past the end:\n%s", got)
	}
	for _, w := range []int{0, 1, 5, 60, 100} {
		for h := 1; h <= 30; h++ {
			if rows := strings.Count(RenderDetail("T-1", detailSample, 0, w, h, false), "\n") + 1; rows != h {
				t.Errorf("width %d height %d: %d rows, want %d", w, h, rows, h)
			}
		}
	}
	if rows := strings.Count(RenderDetail("T-1", detailSample, 0, 80, 0, false), "\n") + 1; rows != 24 {
		t.Errorf("height 0: %d rows, want 24", rows)
	}
}

// TestWrapDetailKeepsEveryRune: the wrapped lines, joined without any
// separator, are the text with its newlines removed, and each line is at most
// width runes.
func TestWrapDetailKeepsEveryRune(t *testing.T) {
	text := "alpha beta\n\ngamma-delta-epsilon\nlast"
	lines := wrapDetail(text, 5)
	if got := strings.Join(lines, ""); got != strings.ReplaceAll(text, "\n", "") {
		t.Errorf("joined wrapped lines %q, want %q", got, strings.ReplaceAll(text, "\n", ""))
	}
	for _, l := range lines {
		if n := runeLen(l); n > 5 {
			t.Errorf("line %q has %d runes, want at most 5", l, n)
		}
	}
	if n := len(wrapDetail(text, 5)); n != 8 {
		t.Errorf("wrapped line count %d, want 8", n)
	}
	if fmt.Sprint(wrapDetail("", 5)) != "[]" {
		t.Errorf("empty text has lines: %q", wrapDetail("", 5))
	}
}
