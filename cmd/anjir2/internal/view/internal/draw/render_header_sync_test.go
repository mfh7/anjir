package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The header's state marks, the base sync and the checkout state, at the wide
// and narrow widths: their text, their drop order and their colour.

// withSync marks the header's base sync as known and in sync, and its checkout
// as known and clean.
func withSync(s board.Snapshot) board.Snapshot {
	s.Header.HasBaseSync, s.Header.BaseAhead, s.Header.BaseBehind = true, 0, 0
	return withClean(s)
}

// withClean marks the header's checkout as known and clean, and leaves the base
// sync as the fixture had it.
func withClean(s board.Snapshot) board.Snapshot {
	s.Header.HasDirty, s.Header.Dirty = true, 0
	return s
}

// mainSyncSnap is the mockup's Main board with both state facts known.
func mainSyncSnap(now time.Time) board.Snapshot {
	return withSync(wideSnapAt("96ad306", 7*time.Second, now))
}

// TestWideHeaderSyncAndClean: at 110 cells the state facts follow the sha, dim
// and in this order: the base sync then the checkout state. The base sync reads
// " ↑a", " ↓b" or " ↑a↓b" and the checkout " ✎n"; a branch in sync, a clean
// checkout or an unknown fact shows nothing, so those four frames are the row
// with no fact at all, byte for byte.
func TestWideHeaderSyncAndClean(t *testing.T) {
	now := wideNow()
	ahead := mainSyncSnap(now)
	ahead.Header.BaseAhead = 2
	behind := mainSyncSnap(now)
	behind.Header.BaseBehind = 3
	diverged := mainSyncSnap(now)
	diverged.Header.BaseAhead, diverged.Header.BaseBehind = 1, 2
	dirty := mainSyncSnap(now)
	dirty.Header.Dirty = 4
	syncOnly := wideSnapAt("96ad306", 7*time.Second, now)
	syncOnly.Header.HasBaseSync = true
	cases := []struct {
		name string
		s    board.Snapshot
		want string
	}{
		{
			"in sync and clean", mainSyncSnap(now),
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                           ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"ahead", ahead,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↑2                                        ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"behind", behind,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↓3                                        ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"diverged", diverged,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↑1↓2                                      ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"dirty", dirty,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ✎4                                        ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"clean only", withClean(wideSnapAt("96ad306", 7*time.Second, now)),
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                           ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"sync only", syncOnly,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                           ✓ test   🐕 7s   💾 32G   05:41",
		},
		{
			"both unknown", wideSnapAt("96ad306", 7*time.Second, now),
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                           ✓ test   🐕 7s   💾 32G   05:41",
		},
	}
	for _, c := range cases {
		if got := wideHeader(c.s, 110, 37, now); got != c.want {
			t.Errorf("%s\n got: %q\nwant: %q", c.name, got, c.want)
		}
	}
}

// TestWideHeaderSyncDrops: a line too short drops the right group's items first,
// the test before the disk, and keeps the state facts whole; the widths below
// still hold every right item the line can carry, and no line is wider than the
// pane. A left group too wide for the pane drops the whole sync, then the whole
// checkout state, and only then is cut with "…".
func TestWideHeaderSyncDrops(t *testing.T) {
	now := wideNow()
	s := mainSyncSnap(now)
	// boundary is the same board with a longer repository name: at 62 cells its
	// left group fits beside the clock only one or two cells short of the gap.
	boundary := mainSyncSnap(now)
	boundary.Repo = "/x/rrrrrrrrrr"
	for _, c := range []struct {
		width int
		want  string
	}{
		{110, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                           ✓ test   🐕 7s   💾 32G   05:41"},
		{109, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                          ✓ test   🐕 7s   💾 32G   05:41"},
		{80, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306             ✓ test   🐕 7s   💾 32G   05:41"},
		{61, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306   🐕 7s   💾 32G   05:41"},
	} {
		if got := wideHeader(s, c.width, 24, now); got != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
	for width := 61; width <= 200; width++ {
		for _, snap := range []board.Snapshot{s, boundary} {
			line := wideHeader(snap, width, 24, now)
			if n := Cells(line); n > width {
				t.Errorf("width %d: %d cells: %q", width, n, line)
			}
			if !strings.Contains(line, "05:41") {
				t.Errorf("width %d: the clock is missing: %q", width, line)
			}
		}
	}
	// A left group wider than the line gives up the state facts whole before
	// the "…" cut, so the cut is the same as with no facts at all.
	long := mainSyncSnap(now)
	long.Repo = "/x/" + strings.Repeat("r", 100)
	want := "ʕ•ᴥ•ʔ AnjiR! " + strings.Repeat("r", 31) + "…   🐕 7s   05:41"
	if got := wideHeader(long, 61, 24, now); got != want {
		t.Errorf("61 cells, long left group\n got: %q\nwant: %q", got, want)
	}
	// The clock-only fallback keeps the full three-cell gap, so the clock is
	// never jammed against the facts. At 63 cells the same left group fits with
	// the gap and keeps both facts.
	for _, c := range []struct {
		width int
		want  string
	}{
		{62, "ʕ•ᴥ•ʔ AnjiR! rrrrrrrrrr  🌿 main 96ad306         🐕 7s   05:41"},
		{63, "ʕ•ᴥ•ʔ AnjiR! rrrrrrrrrr  🌿 main 96ad306 🐕 7s   💾 32G   05:41"},
		{64, "ʕ•ᴥ•ʔ AnjiR! rrrrrrrrrr  🌿 main 96ad306  🐕 7s   💾 32G   05:41"},
	} {
		if got := wideHeader(boundary, c.width, 24, now); got != c.want {
			t.Errorf("boundary %d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
}

// TestNarrowHeaderSyncDrops: the narrow first line keeps the three-cell clock
// gap, gives up the sync before the checkout state, and cuts the left group with
// "…" only after both facts are gone. No frame line leaves the pane; the clock
// is five cells, so a pane narrower than that draws the clock and the frame cuts
// it at the pane's edge.
func TestNarrowHeaderSyncDrops(t *testing.T) {
	now := wideNow()
	s := mainSyncSnap(now)
	for _, c := range []struct {
		width int
		want  string
	}{
		{60, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                   05:41"},
		{59, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                  05:41"},
		{55, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306              05:41"},
		{45, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306    05:41"},
		{40, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96…   05:41"},
	} {
		if got := plainRow(narrowHeaderRows(s, c.width, now)[0]); got != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
	for width := 1; width <= 60; width++ {
		line := plainRow(narrowHeaderRows(s, width, now)[0])
		// The clock is five cells and is never dropped, so a pane narrower than
		// that draws it and the frame cuts it at the pane's edge.
		if n, limit := Cells(line), max(width, 5); n > limit {
			t.Errorf("width %d: %d cells, limit %d: %q", width, n, limit, line)
		}
		frame := strings.Split(Render(s, width, 24, now, false), "\n")[0]
		if n := Cells(frame); n > width {
			t.Errorf("width %d: frame line is %d cells: %q", width, n, frame)
		}
		if width >= 5 && !strings.Contains(line, "05:41") {
			t.Errorf("width %d: the clock is missing: %q", width, line)
		}
	}
	// The state facts read the same on the narrow first line: " ↑a", " ↓b",
	// " ↑a↓b" and " ✎n", one dim part each.
	ahead := mainSyncSnap(now)
	ahead.Header.BaseAhead = 2
	behind := mainSyncSnap(now)
	behind.Header.BaseBehind = 3
	diverged := mainSyncSnap(now)
	diverged.Header.BaseAhead, diverged.Header.BaseBehind = 1, 2
	dirty := mainSyncSnap(now)
	dirty.Header.Dirty = 4
	for _, c := range []struct {
		name string
		s    board.Snapshot
		want string
	}{
		{"ahead", ahead, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↑2                05:41"},
		{"behind", behind, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↓3                05:41"},
		{"diverged", diverged, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ↑1↓2              05:41"},
		{"dirty", dirty, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306 ✎4                05:41"},
	} {
		if got := plainRow(narrowHeaderRows(c.s, 60, now)[0]); got != c.want {
			t.Errorf("%s\n got: %q\nwant: %q", c.name, got, c.want)
		}
	}
	// Unknown facts add nothing.
	plain := wideSnapAt("96ad306", 7*time.Second, now)
	if got, want := plainRow(narrowHeaderRows(plain, 60, now)[0]),
		"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                   05:41"; got != want {
		t.Errorf("both unknown\n got: %q\nwant: %q", got, want)
	}
	// BusyNarrow: the checkout state is known, the base sync is not.
	busy := withClean(wideSnapAt("9075d2b", 4*time.Second, busyNow()))
	if got, want := plainRow(narrowHeaderRows(busy, 60, busyNow())[0]),
		"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 9075d2b                   04:10"; got != want {
		t.Errorf("busy narrow\n got: %q\nwant: %q", got, want)
	}
}

// TestHeaderSyncColorExact: the state facts are one dim part each, right after
// the sha's dim part, the test and the watchdog one green part each and the disk
// one plain part, and the row's plain text equals the plain row. The bear, the
// logo letters and the branch keep their styles.
func TestHeaderSyncColorExact(t *testing.T) {
	now := wideNow()
	s := mainSyncSnap(now)
	want := "\x1b[1;33mʕ•ᴥ•ʔ\x1b[0m" +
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
		strings.Repeat(" ", 43) +
		"\x1b[32m✓ test\x1b[0m" +
		"   " +
		"\x1b[32m🐕 7s\x1b[0m" +
		"   " +
		"💾 32G" +
		"   " +
		"\x1b[2m05:41\x1b[0m"
	got := strings.Split(Render(s, 110, 37, now, true), "\n")[0]
	if got != want {
		t.Errorf("coloured header\n got: %q\nwant: %q", got, want)
	}
	if plain := sgrRE.ReplaceAllString(got, ""); plain != wideHeader(s, 110, 37, now) {
		t.Errorf("plain text of the coloured header\n got: %q\nwant: %q", plain, wideHeader(s, 110, 37, now))
	}
}
