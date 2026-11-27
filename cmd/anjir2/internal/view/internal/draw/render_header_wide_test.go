package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The wide header goldens come from the D-628 mockup's Main, Idle and Busy
// frames, through the extractor command of the BL2a brief (run 2026-11-22):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && for f in Main Idle Busy; do
//	python3 -I ../rows.py $f.dc.html | python3 -I -c "import sys,re; r=[l.rstrip('\n')[4:-1]
//	for l in sys.stdin]; a,_,b=r[0].partition(' · in sync* · clean*'); b=b.lstrip(' ');
//	print(repr(a+' '*(len(r[0])-len(a)-len(b))+b)); print(repr(re.sub(r'   ◎ \d+ odd
//	output','',r[1]).rstrip())); print(repr(r[-1].rstrip()))"; done
//
// The header rows of its output were the mockup's without the BL7b "in sync"
// and "clean" items: the extractor cut them out at their annotation stars. BL7b
// restored both marks as read-only facts, and D-1195 replaced them again with
// the icon form the user chose: "🌿" for the branch, arrows for the base sync,
// "✎" for the checkout state, "✓ test", "🐕" and "💾". The annotation stars
// themselves do not return, and the logo and the other rows are unchanged.
//
// The header rows are the mockup's with "AnjiR! " after the bear and 7 blanks
// fewer in the padding: the mockup drew the bear and the repository without the
// letters, and D-846/D-57 put the coloured logo back in the first row.

// wideZone is the mockup's clock zone.
func wideZone() *time.Location { return time.FixedZone("WIB", 7*3600) }

// wideNow is the Main frame's clock: 05:41 on the mockup's day.
func wideNow() time.Time {
	return time.Date(2026, 11, 22, 5, 41, 0, 0, wideZone())
}

// wideSnapAt is the mockup's board at now: repository anjir2, branch main, the
// given sha, a passing test, 32 GiB of free disk and a heartbeat age old.
func wideSnapAt(sha string, age time.Duration, now time.Time) board.Snapshot {
	return board.Snapshot{
		Repo: "/x/anjir2",
		Header: board.Header{
			Branch: "main", Sha: sha, Test: board.TestPass,
			HasDisk: true, DiskFree: 32 * gib,
		},
		WatchdogState: watchdogstate.WatchdogState{
			LockHeld: true, HasHeartbeat: true, Last: now.Add(-age),
		},
	}
}

// wideHeader is the first line of a frame of s at width by height, plain.
func wideHeader(s board.Snapshot, width, height int, now time.Time) string {
	return strings.Split(Render(s, width, height, now, false), "\n")[0]
}

// TestWideHeaderMatchesMockup: the first line of the Main, Idle and Busy frames
// is the mockup's header with the logo's "AnjiR! " after the bear (D-846, D-57),
// at 110 cells. header row: icon form, D-1195 replaces the D-628 mockup's words.
func TestWideHeaderMatchesMockup(t *testing.T) {
	mainNow := wideNow()
	idleNow := time.Date(2026, 11, 22, 4, 30, 0, 0, wideZone())
	busyNow := time.Date(2026, 11, 22, 4, 10, 0, 0, wideZone())
	cases := []struct {
		name          string
		snap          board.Snapshot
		width, height int
		now           time.Time
		want          string
	}{
		{
			"main", withSync(wideSnapAt("96ad306", 7*time.Second, mainNow)), 110, 37, mainNow,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                            ✓ test   🐕 ●   💾 32G   05:41",
		},
		{
			"idle", withSync(wideSnapAt("96ad306", 9*time.Second, idleNow)), 110, 26, idleNow,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306                                            ✓ test   🐕 ●   💾 32G   04:30",
		},
		{
			"busy", withSync(wideSnapAt("9075d2b", 4*time.Second, busyNow)), 110, 52, busyNow,
			"ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 9075d2b                                            ✓ test   🐕 ●   💾 32G   04:10",
		},
	}
	for _, c := range cases {
		if got := wideHeader(c.snap, c.width, c.height, c.now); got != c.want {
			t.Errorf("%s header\n got: %q\nwant: %q", c.name, got, c.want)
		}
	}
}

// TestWideHeaderColorExact: the Main header with colours, part by part: the bear
// yellow bold, then a blank and the six letters of "AnjiR!" each in its own
// colour, the repository bold, the branch bold magenta, the sha dim, the test
// and the fresh heartbeat green, the disk plain and the clock dim; the styles
// leave the plain text unchanged.
func TestWideHeaderColorExact(t *testing.T) {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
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
		strings.Repeat(" ", 44) +
		"\x1b[32m✓ test\x1b[0m" +
		"   " +
		"\x1b[32m🐕 ●\x1b[0m" +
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

// TestWideHeaderDropsFromTheLeftOfItsRightGroup: a short line drops the right
// group's items whole from its left end, the test first and then the disk; the
// watchdog and the clock stay. The watchdog is in every wide header from 61 to
// 200 cells wherever its item fits, and no line is wider than the pane.
func TestWideHeaderDropsFromTheLeftOfItsRightGroup(t *testing.T) {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
	for _, c := range []struct {
		width int
		want  string
	}{
		{80, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306              ✓ test   🐕 ●   💾 32G   05:41"},
		{61, "ʕ•ᴥ•ʔ AnjiR! anjir2  🌿 main 96ad306    🐕 ●   💾 32G   05:41"},
	} {
		if got := wideHeader(s, c.width, 24, now); got != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, got, c.want)
		}
	}
	for width := wideWidth; width <= 200; width++ {
		line := wideHeader(s, width, 24, now)
		if n := Cells(line); n > width {
			t.Errorf("width %d: %d cells: %q", width, n, line)
		}
		if !strings.Contains(line, "05:41") {
			t.Errorf("width %d: the clock is missing: %q", width, line)
		}
		if !strings.Contains(line, "🐕 ") {
			t.Errorf("width %d: the watchdog is missing: %q", width, line)
		}
	}
	// A left group wider than the line still drops the right group's items
	// first, then is cut with "…"; the watchdog and the clock stay.
	long := wideSnapAt("96ad306", 7*time.Second, now)
	long.Repo = "/x/" + strings.Repeat("r", 100)
	want := "ʕ•ᴥ•ʔ AnjiR! " + strings.Repeat("r", 32) + "…   🐕 ●   05:41"
	if got := wideHeader(long, 61, 24, now); got != want {
		t.Errorf("61 cells, long left group\n got: %q\nwant: %q", got, want)
	}
}

// TestWideHeaderStates: a failed test reads "✗ test", no landed task leaves the
// test item out, a stopped watchdog is a red dot "🐕 ●", one that has not
// beaten yet a yellow dot, a stale heartbeat a red dot, a small disk shows "💾 512M" and goes red
// under the floor, and an unknown disk leaves the item out.
func TestWideHeaderStates(t *testing.T) {
	now := wideNow()
	plain := func(s board.Snapshot) string { return wideHeader(s, 110, 24, now) }
	colored := func(s board.Snapshot) string {
		return strings.Split(Render(s, 110, 24, now, true), "\n")[0]
	}

	s := wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.Test = board.TestFail
	if got := plain(s); !strings.Contains(got, "✗ test") {
		t.Errorf("failed test: %q", got)
	}
	if got := colored(s); !strings.Contains(got, red+"✗ test"+reset) {
		t.Errorf("failed test is not red: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.Test = ""
	if got := plain(s); strings.Contains(got, "test") || strings.Contains(got, "✓") || strings.Contains(got, "✗") {
		t.Errorf("no landed task still shows a test: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.WatchdogState = watchdogstate.WatchdogState{}
	if got := colored(s); !strings.Contains(got, red+"🐕 ●"+reset) {
		t.Errorf("stopped watchdog is not a red dot: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.WatchdogState = watchdogstate.WatchdogState{LockHeld: true}
	if got := colored(s); !strings.Contains(got, yellow+"🐕 ●"+reset) {
		t.Errorf("no beat yet is not a yellow dot: %q", got)
	}

	s = wideSnapAt("96ad306", 11*time.Minute, now)
	s.WatchdogState.Stale = true
	if got := colored(s); !strings.Contains(got, red+"🐕 ●"+reset) {
		t.Errorf("stale heartbeat is not red: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.DiskFree = 512 << 20
	s.Header.MinFreeDiskGB = 5
	if got := plain(s); !strings.Contains(got, "💾 512M") {
		t.Errorf("small disk: %q", got)
	}
	if got := colored(s); !strings.Contains(got, red+"💾 512M"+reset) {
		t.Errorf("small disk is not red under the floor: %q", got)
	}

	s = wideSnapAt("96ad306", 7*time.Second, now)
	s.Header.HasDisk = false
	if got := plain(s); strings.Contains(got, "disk") || strings.Contains(got, "💾") {
		t.Errorf("unknown disk still shown: %q", got)
	}
}

// TestNarrowHeaderUnchanged: at 60 and 40 columns the first two lines are the
// narrow header's, byte for byte: the wide left group with the clock on the
// first line, the test, the watchdog and the disk on the second, and the second
// line dropping its left items when it is too short.
func TestNarrowHeaderUnchanged(t *testing.T) {
	want := map[int][2]string{
		60: {
			"ʕ•ᴥ•ʔ AnjiR! anjir  🌿 main                            14:05",
			"✓ test  🐕 ●  💾 18G",
		},
		40: {
			"ʕ•ᴥ•ʔ AnjiR! anjir  🌿 main        14:05",
			"✓ test  🐕 ●  💾 18G",
		},
	}
	for width, w := range want {
		lines := strings.Split(Render(headerSnap(), width, 24, headerNow(), false), "\n")
		if len(lines) < 2 {
			t.Fatalf("%d cells: %d lines", width, len(lines))
		}
		for i, line := range lines[:2] {
			if line != w[i] {
				t.Errorf("%d cells, line %d\n got: %q\nwant: %q", width, i+1, line, w[i])
			}
		}
	}
}
