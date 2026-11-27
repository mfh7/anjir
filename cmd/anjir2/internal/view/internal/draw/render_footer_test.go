package draw

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The footer goldens come from the D-628 mockup's Main, Idle and Busy frames,
// through the extractor command of the BL2a brief (run 2026-11-22):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && for f in Main Idle Busy; do
//	python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys,re; r=[l.rstrip('\n')[4:-1]
//	for l in sys.stdin]; a,_,b=r[0].partition(' · in sync* · clean*'); b=b.lstrip(' ');
//	print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); print(repr(re.sub(r'   ◎ \d+ odd
//	output','',r[1]).rstrip())); print(repr(r[-1].rstrip()))"; done
//
// Its last line is the footer of each frame. A frame line carries no trailing
// blanks, so a golden is the extracted row with its one trailing blank
// removed.

// footerLastLine is the last line of the plain frame of s under v.
func footerLastLine(s board.Snapshot, v View, width, height int) string {
	lines := strings.Split(RenderView(s, v, width, height, frameNow(), false), "\n")
	return lines[len(lines)-1]
}

// TestWideFooterMatchesMockup: the last line of a 110-column frame is the
// mockup's footer, with the pane the view names and the frame's own size.
func TestWideFooterMatchesMockup(t *testing.T) {
	s, v := frameSnapshot(), View{Pane: "w8:p94"}
	for _, c := range []struct {
		height int
		want   string
	}{
		{37, " ↑↓ select   enter details   h history   esc back   q quit                              board w8:p94 · 110×37"},
		{26, " ↑↓ select   enter details   h history   esc back   q quit                              board w8:p94 · 110×26"},
		{52, " ↑↓ select   enter details   h history   esc back   q quit                              board w8:p94 · 110×52"},
	} {
		got := footerLastLine(s, v, 110, c.height)
		if got != c.want {
			t.Errorf("height %d footer\n got: %q\nwant: %q", c.height, got, c.want)
		}
		if n := Cells(got); n != 109 {
			t.Errorf("height %d footer is %d cells, want 109", c.height, n)
		}
	}
}

// TestWideFooterColorIsDim: with colours the footer carries the dim style on
// its key hints and its tag, and nothing else; the plain text is unchanged.
func TestWideFooterColorIsDim(t *testing.T) {
	s, v := frameSnapshot(), View{Pane: "w8:p94"}
	plain := footerLastLine(s, v, 110, 37)
	colored := strings.Split(RenderView(s, v, 110, 37, frameNow(), true), "\n")
	last := colored[len(colored)-1]
	if got := sgrRE.ReplaceAllString(last, ""); got != plain {
		t.Errorf("plain text of the coloured footer\n got: %q\nwant: %q", got, plain)
	}
	if !strings.HasPrefix(last, dim) {
		t.Errorf("footer's key hints are not dim: %q", last)
	}
	if !strings.Contains(last, dim+"board w8:p94 · 110×37"+reset) {
		t.Errorf("footer's tag is not dim: %q", last)
	}
	if n := strings.Count(last, dim); n != 2 {
		t.Errorf("%d dim pieces, want the key hints and the tag: %q", n, last)
	}
}

// TestWideFooterFits: a short line drops the key hints whole from the right
// end, three blanks between the two parts at least, and the tag always ends the
// line; a frame with no pane names the size alone. A narrow frame ends with the
// narrow footer instead.
func TestWideFooterFits(t *testing.T) {
	s, v := frameSnapshot(), View{Pane: "w8:p94"}
	for _, c := range []struct {
		width, height int
		want          string
	}{
		{80, 24, " ↑↓ select   enter details   h history   esc back          board w8:p94 · 80×24"},
		{61, 20, " ↑↓ select   enter details              board w8:p94 · 61×20"},
	} {
		got := footerLastLine(s, v, c.width, c.height)
		if got != c.want {
			t.Errorf("%dx%d footer\n got: %q\nwant: %q", c.width, c.height, got, c.want)
		}
		if n := Cells(got); n != c.width-1 {
			t.Errorf("%dx%d footer is %d cells, want %d", c.width, c.height, n, c.width-1)
		}
	}

	// No pane: the tag names the size alone.
	got := footerLastLine(s, View{}, 110, 37)
	if want := " ↑↓ select   enter details   h history   esc back   q quit                                       board 110×37"; got != want {
		t.Errorf("footer without a pane\n got: %q\nwant: %q", got, want)
	}

	// Every wide line ends with the tag and is cut one cell short of the pane.
	for width := wideWidth; width <= 140; width++ {
		line := footerLastLine(s, v, width, 24)
		if !strings.HasSuffix(line, footerTag("w8:p94", width, 24)) {
			t.Errorf("width %d: the tag is not at the end: %q", width, line)
		}
		if n := Cells(line); n > width-1 {
			t.Errorf("width %d: %d cells: %q", width, n, line)
		}
	}

	// A narrow frame ends with the narrow footer, not the wide one.
	if last, want := footerLastLine(s, v, 60, 24), " ↑↓ select  enter details  h history  q quit          60×24"; last != want {
		t.Errorf("narrow frame's last line = %q, want %q", last, want)
	}
}

// TestWideFrameHasNoWatchdogLine: no frame holds the watchdog status line, at
// any width from 61 to 140 and any height from 3 to 50; the narrow frame's last
// line is the narrow footer, and a stale watchdog is still marked right above
// the needs-you box, which stands above the tickets box.
func TestWideFrameHasNoWatchdogLine(t *testing.T) {
	s := frameSnapshot()
	for width := wideWidth; width <= 140; width++ {
		for h := 3; h <= 50; h++ {
			for _, line := range strings.Split(Render(s, width, h, frameNow(), false), "\n") {
				if strings.HasPrefix(line, "watchdog: ") {
					t.Fatalf("%dx%d: a wide frame draws the watchdog line: %q", width, h, line)
				}
			}
		}
	}
	lines := strings.Split(Render(s, 60, 24, frameNow(), false), "\n")
	if last, want := lines[len(lines)-1], plainText(narrowFooterParts(60, 24)); last != want {
		t.Errorf("narrow frame's last line = %q, want the narrow footer %q", last, want)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "watchdog: ") {
			t.Errorf("the narrow frame draws the status line: %q", line)
		}
	}

	s.Watchdog.Stale = true
	lines = strings.Split(Render(s, 110, 40, frameNow(), false), "\n")
	idx := slices.Index(lines, s.Watchdog.Line)
	if idx < 0 {
		t.Fatalf("no stale marker above the tasks:\n%s", strings.Join(lines, "\n"))
	}
	// The needs-you box of T-4 stands between the marker and the tickets box
	// now: a blank row, the needs box, a blank row, then the box.
	if next := lines[idx+1:]; len(next) < 2 || next[0] != "" || !strings.HasPrefix(next[1], "╭─ ! needs you") {
		t.Errorf("marker at %d is not above the needs box (%q):\n%s", idx, next, strings.Join(lines, "\n"))
	}
}
