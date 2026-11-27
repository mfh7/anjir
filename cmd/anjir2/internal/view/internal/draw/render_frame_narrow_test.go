package draw

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The narrow goldens come from the D-628 mockup's Narrow and BusyNarrow frames,
// through the extractor command of the BL3d brief (run 2026-11-23):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && for f in Narrow BusyNarrow; do python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys,re; r=[l.rstrip('\n')[4:-1] for l in sys.stdin]; a,b=re.sub(r' · in sync\*| · clean\*','',r[0]).rsplit(' ',1); a=a.rstrip(' '); print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); [print(repr(x.rstrip())) for x in (r[1],r[2],r[-1])]"; done
//
// Its lines were the header's first line without the BL7b items, re-padded to
// the last cell, then the second header line, the strip and the footer. BL7b
// restored the "in sync" and "clean" marks as read-only facts, and D-1195
// replaced them again with the icon form: the branch, the state facts, the test,
// the watchdog and the disk. The BusyNarrow frame knows its checkout state but
// not its sync, so its first line has no state fact at all. The narrow frame is
// 60 cells wide; the frames tag themselves 60×44 and 60×74. The header's first
// line carries "AnjiR! " after the bear, which the mockup left out and
// D-846/D-57 put back, so its padding is 7 blanks shorter.

// narrowGolden is one mockup frame as the narrow rows draw it.
type narrowGolden struct {
	name          string
	snap          board.Snapshot
	now           time.Time
	width, height int
	header        [2]string
	strip         string
	footer        string
}

// narrowGoldens are the two narrow frames of the mockup.
func narrowGoldens() []narrowGolden {
	return []narrowGolden{
		{
			name: "narrow", snap: withSync(wideSnapAt("96ad306", 7*time.Second, wideNow())),
			now: wideNow(), width: 60, height: 44,
			header: [2]string{
				"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                   05:41",
				"✓ test  🐕 ●  💾 32G",
			},
			strip:  " NEEDS YOU 1    ▸ 1 running   ✓ 7 today",
			footer: " ↑↓ select  enter details  h history  q quit          60×44",
		},
		{
			name: "busy", snap: withClean(wideSnapAt("9075d2b", 4*time.Second, busyNow())),
			now: busyNow(), width: 60, height: 74,
			header: [2]string{
				"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 9075d2b                   04:10",
				"✓ test  🐕 ●  💾 32G",
			},
			strip:  " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready",
			footer: " ↑↓ select  enter details  h history  q quit          60×74",
		},
	}
}

// TestNarrowHeaderMatchesMockup: the two header lines of the Narrow and Busy
// frames are the mockup's with the logo's "AnjiR! " after the bear on the first
// one (D-846, D-57). header row: icon form, D-1195 replaces the D-628 mockup's
// words.
func TestNarrowHeaderMatchesMockup(t *testing.T) {
	for _, g := range narrowGoldens() {
		t.Run(g.name, func(t *testing.T) {
			rows := narrowHeaderRows(g.snap, g.width, g.now)
			if len(rows) != 2 {
				t.Fatalf("header rows = %d, want 2", len(rows))
			}
			for i, want := range g.header {
				line := plainRow(rows[i])
				if line != want {
					t.Errorf("header line %d\n got: %q\nwant: %q", i+1, line, want)
				}
				if i == 0 {
					if n := Cells(line); n != g.width {
						t.Errorf("header line 1 is %d cells, want %d", n, g.width)
					}
				}
			}
		})
	}
}

// plainRow is the plain text of a row.
func plainRow(r row) string { return plainText(r.parts) }

// TestNarrowHeaderShortLines: a short line cuts the left group with "…" and
// keeps the clock on the first line; the second line drops whole items from its
// left end, the test first, then the disk; the watchdog stays.
func TestNarrowHeaderShortLines(t *testing.T) {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
	beat := partsWidth(wideWatchdogItem(s.WatchdogState, now))
	// The left group is 36 cells and the clock 5, so the three-blank gap and the
	// clock need 44 cells before the left group is cut; the full second line is
	// 21 cells.
	steps := []struct {
		to   int
		want string
	}{
		{5, ""},
		{12, "🐕 ●"},
		{20, "🐕 ●  💾 32G"},
		{60, "✓ test  🐕 ●  💾 32G"},
	}
	for width := 10; width <= 60; width++ {
		rows := narrowHeaderRows(s, width, now)
		line1 := plainRow(rows[0])
		if n := Cells(line1); n != width {
			t.Errorf("width %d: line 1 is %d cells: %q", width, n, line1)
		}
		if !strings.Contains(line1, "05:41") {
			t.Errorf("width %d: line 1 lost the clock: %q", width, line1)
		}
		if wantCut := width < 44; strings.Contains(line1, "…") != wantCut {
			t.Errorf("width %d: line 1 cut is %v, want %v: %q", width, !wantCut, wantCut, line1)
		}
		line2 := plainRow(rows[1])
		if n := Cells(line2); n > width-1 {
			t.Errorf("width %d: line 2 is %d cells: %q", width, n, line2)
		}
		if LineWidth(width) >= beat && !strings.Contains(line2, "🐕 ") {
			t.Errorf("width %d: line 2 lost the watchdog: %q", width, line2)
		}
		var want string
		for _, st := range steps {
			if width <= st.to {
				want = st.want
				break
			}
		}
		if line2 != want {
			t.Errorf("width %d line 2\n got: %q\nwant: %q", width, line2, want)
		}
	}
}

// TestNarrowHeaderColorExact: the two lines carry the mockup's colours piece by
// piece, and the plain text of the coloured line is the plain line.
func TestNarrowHeaderColorExact(t *testing.T) {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
	rows := narrowHeaderRows(s, 60, now)
	want1 := "\x1b[1;33mʕ•ᴥ•ʔ\x1b[0m" +
		" " +
		"\x1b[1;38;2;243;139;168mA\x1b[0m" +
		"\x1b[1;38;2;250;179;135mn\x1b[0m" +
		"\x1b[1;38;2;249;226;175mj\x1b[0m" +
		"\x1b[1;38;2;166;227;161mi\x1b[0m" +
		"\x1b[1;38;2;137;220;235mR\x1b[0m" +
		"\x1b[1;38;2;203;166;247m!\x1b[0m" +
		"\x1b[1m anjir2\x1b[0m" +
		"\x1b[1;35m  🌿 main\x1b[0m" +
		"\x1b[2m 96ad306\x1b[0m" +
		strings.Repeat(" ", 19) +
		"\x1b[2m05:41\x1b[0m"
	if got := fit(rows[0].parts, 60, true); got != want1 {
		t.Errorf("coloured header line 1\n got: %q\nwant: %q", got, want1)
	}
	want2 := "\x1b[32m✓ test\x1b[0m" +
		"  " +
		"\x1b[32m🐕 ●\x1b[0m" +
		"  " +
		"💾 32G"
	if got := fit(rows[1].parts, 59, true); got != want2 {
		t.Errorf("coloured header line 2\n got: %q\nwant: %q", got, want2)
	}
	for i, limit := range []int{60, 59} {
		colored := fit(rows[i].parts, limit, true)
		if plain := sgrRE.ReplaceAllString(colored, ""); plain != plainRow(rows[i]) {
			t.Errorf("header line %d: plain text of the coloured line\n got: %q\nwant: %q", i+1, plain, plainRow(rows[i]))
		}
	}
}

// TestNarrowHeaderStates: a failed test reads "✗ test", no landed task leaves
// the test item out, a stopped watchdog is a red dot "🐕 ●", a small disk shows
// "💾 512M" and goes red under the floor, and an unknown disk leaves the item
// out.
func TestNarrowHeaderStates(t *testing.T) {
	now := wideNow()
	line2 := func(s board.Snapshot) string { return plainRow(narrowHeaderRows(s, 60, now)[1]) }

	s := wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.Test = board.TestFail
	if got := line2(s); !strings.HasPrefix(got, "✗ test  ") {
		t.Errorf("failed test: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.Test = ""
	if got := line2(s); !strings.HasPrefix(got, "🐕 ") {
		t.Errorf("no landed task still shows a test: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.WatchdogState = watchdogstate.WatchdogState{}
	if got := fit(narrowHeaderRows(s, 60, now)[1].parts, 60, true); !strings.Contains(got, red+"🐕 ●"+reset) {
		t.Errorf("stopped watchdog is not a red dot: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.DiskFree = 512 << 20
	s.Header.MinFreeDiskGB = 5
	if got := line2(s); !strings.Contains(got, "💾 512M") {
		t.Errorf("small disk: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.HasDisk = false
	if got := line2(s); strings.Contains(got, "disk") || strings.Contains(got, "💾") {
		t.Errorf("unknown disk still shown: %q", got)
	}
}

// TestNarrowStripMatchesMockup: the strip of the Narrow and Busy boards is the
// mockup's narrow strip, byte for byte.
func TestNarrowStripMatchesMockup(t *testing.T) {
	for _, c := range []struct {
		name string
		s    board.Snapshot
		want string
	}{
		{"narrow", mainStripSnap(), " NEEDS YOU 1    ▸ 1 running   ✓ 7 today"},
		{"busy", busyStripSnap(), " NEEDS YOU 3    ▸ 2 running   ↻ 1 applying   ◆ 1 ready"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := plainText(narrowStripParts(c.s, 59)); got != c.want {
				t.Errorf("strip\n got: %q\nwant: %q", got, c.want)
			}
		})
	}
}

// TestNarrowStripLeavesOutZeros: every count at zero is left out, the label
// never goes, and the landed count is named "today".
func TestNarrowStripLeavesOutZeros(t *testing.T) {
	with := func(name string, items ...board.Item) board.Snapshot {
		s := board.Snapshot{Repo: "/r/x"}
		s.Groups = []board.Group{{Name: name, Items: items}}
		return s
	}
	working := board.Item{ID: "T-1", Status: "working", Stages: []board.Stage{{Name: "write", State: board.StateActive}}}
	applying := board.Item{ID: "T-2", Status: "working", Stages: []board.Stage{{Name: "land", State: board.StateActive}}}
	ready := board.Item{ID: "T-3", Status: "ready"}

	landed := board.Snapshot{Repo: "/r/x"}
	landed.LandedToday = 3

	decisions := board.Snapshot{Repo: "/r/x"}
	decisions.Questions = []string{"D-1 a"}

	for _, tc := range []struct {
		name string
		s    board.Snapshot
		want string
	}{
		{"nothing open", board.Snapshot{Repo: "/r/x"}, " NOTHING OPEN "},
		{"one running", with(board.GroupWorking, working),
			" NEEDS YOU 0    ▸ 1 running"},
		{"one applying", with(board.GroupWorking, applying),
			" NEEDS YOU 0    ↻ 1 applying"},
		{"two ready", with(board.GroupReady, ready, ready),
			" NEEDS YOU 0    ◆ 2 ready"},
		{"one decision", decisions,
			" NEEDS YOU 1    ? 1 open decision"},
		{"three landed", landed,
			" NOTHING OPEN    ✓ 3 today"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := plainText(narrowStripParts(tc.s, 59))
			if got != tc.want {
				t.Errorf("strip\n got: %q\nwant: %q", got, tc.want)
			}
			if strings.Contains(got, "landed today") {
				t.Errorf("the narrow strip says \"landed today\": %q", got)
			}
		})
	}
}

// TestNarrowFooterMatchesMockup: the last line of the Narrow and Busy frames is
// the mockup's narrow footer, byte for byte.
func TestNarrowFooterMatchesMockup(t *testing.T) {
	for _, g := range narrowGoldens() {
		t.Run(g.name, func(t *testing.T) {
			got := plainText(narrowFooterParts(g.width, g.height))
			if got != g.footer {
				t.Errorf("footer\n got: %q\nwant: %q", got, g.footer)
			}
			if n := Cells(got); n != LineWidth(g.width) {
				t.Errorf("footer is %d cells, want %d", n, LineWidth(g.width))
			}
		})
	}
}

// TestNarrowFooterFits: from 1 to 60 cells the size stays and whole hints drop
// from the right end, so the line never fills the pane's last column.
func TestNarrowFooterFits(t *testing.T) {
	const height = 24
	hints := narrowFooterItems
	shown := -1
	for width := 1; width <= 60; width++ {
		parts := narrowFooterParts(width, height)
		line := plainText(parts)
		tag := fmt.Sprintf("%d×%d", width, height)
		last := parts[len(parts)-1]
		if last.text != tag {
			t.Fatalf("width %d: the last part is %q, want the size %q", width, last.text, tag)
		}
		if n, limit := Cells(line), LineWidth(width); Cells(tag) <= limit && n > limit {
			t.Errorf("width %d: footer is %d cells, limit %d: %q", width, n, limit, line)
		}
		// The hints are a whole prefix of the footer's hints, never a cut.
		n := 0
		for i := range hints {
			if strings.HasPrefix(line, narrowHints(i+1)) {
				n = i + 1
			}
		}
		if n > 0 {
			body := strings.TrimSuffix(line, tag)
			if body != narrowHints(n)+strings.Repeat(" ", Cells(body)-Cells(narrowHints(n))) {
				t.Errorf("width %d: the hints are cut: %q", width, line)
			}
		}
		if n < shown {
			t.Errorf("width %d: the footer lost a hint as the line grew: %q", width, line)
		}
		shown = n
	}
}
