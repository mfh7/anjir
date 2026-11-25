package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The watchdog-off goldens: while the red marker reads "off" the header keeps it
// and the clock, and drops the test before the disk. A running watchdog keeps
// today's drop order, which the goldens of render_header_wide_test.go pin.

// watchdogOffSnap is the mockup's board at wideNow with a passing test, 32 GiB
// free, the base in sync, a clean checkout and no watchdog running.
func watchdogOffSnap() board.Snapshot {
	s := wideSnapAt("970329b", 0, wideNow())
	s.WatchdogState = watchdogstate.WatchdogState{}
	s.Header.HasBaseSync, s.Header.HasDirty = true, true
	return s
}

// TestWideHeaderKeepsWatchdogOff: at a width where the wide header drops items
// the stopped watchdog and the clock stay, the test goes first and the disk
// second; the left group gives up its state facts and then is cut only when
// nothing fits beside it.
func TestWideHeaderKeepsWatchdogOff(t *testing.T) {
	now := wideNow()
	s := watchdogOffSnap()
	for _, c := range []struct {
		width int
		want  string
	}{
		{110, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · in sync · clean   tests ✓ pass   watchdog ○ off   disk 32 GiB free   05:41"},
		{100, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · in sync · clean        watchdog ○ off   disk 32 GiB free   05:41"},
		{80, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · in sync · clean       watchdog ○ off   05:41"},
		{76, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · in sync · clean   watchdog ○ off   05:41"},
		{75, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · in sync · clean  watchdog ○ off   05:41"},
		{72, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b · clean         watchdog ○ off   05:41"},
		{64, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b         watchdog ○ off   05:41"},
		{61, "ʕ•ᴥ•ʔ AnjiR! anjir2  main 970329b      watchdog ○ off   05:41"},
	} {
		if got := wideHeader(s, c.width, 24, now); got != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
	// A left group wider than the line is fitted beside the marker and the
	// clock, then cut with "…".
	long := s
	long.Repo = "/x/" + strings.Repeat("r", 100)
	want := "ʕ•ᴥ•ʔ AnjiR! " + strings.Repeat("r", 22) + "…   watchdog ○ off   05:41"
	if got := wideHeader(long, 61, 24, now); got != want {
		t.Errorf("61 cells, long left group\n got: %q\nwant: %q", got, want)
	}
	for width := wideWidth; width <= 200; width++ {
		line := wideHeader(s, width, 24, now)
		if n := Cells(line); n > width {
			t.Errorf("width %d: %d cells: %q", width, n, line)
		}
		if !strings.Contains(line, "watchdog ○ off") {
			t.Errorf("width %d: the marker is missing: %q", width, line)
		}
		if !strings.Contains(line, "05:41") {
			t.Errorf("width %d: the clock is missing: %q", width, line)
		}
	}
}

// TestNarrowHeaderKeepsWatchdogOff: the narrow second line keeps the stopped
// watchdog and drops the test before the disk; when the marker alone does not
// fit the line is empty.
func TestNarrowHeaderKeepsWatchdogOff(t *testing.T) {
	now := wideNow()
	s := watchdogOffSnap()
	line2 := func(width int) string {
		lines := strings.Split(Render(s, width, 24, now, false), "\n")
		if len(lines) < 2 {
			t.Fatalf("%d cells: %d lines", width, len(lines))
		}
		return lines[1]
	}
	for _, c := range []struct {
		width int
		want  string
	}{
		{59, "✓ tests pass  watchdog ○ off  disk 32 GiB"},
		{40, "watchdog ○ off  disk 32 GiB"},
		{28, "watchdog ○ off  disk 32 GiB"},
		{25, "watchdog ○ off"},
		{15, "watchdog ○ off"},
		{14, ""},
	} {
		if got := line2(c.width); got != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
	for width := 15; width <= 60; width++ {
		line := line2(width)
		if !strings.Contains(line, "watchdog ○ off") {
			t.Errorf("width %d: the marker is missing: %q", width, line)
		}
		if n := Cells(line); n > LineWidth(width) {
			t.Errorf("width %d: %d cells: %q", width, n, line)
		}
	}
}
