package view

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

const gib = 1 << 30

// logoSGR is the logo as it is written with colours on: the mascot, then each
// of the six characters of "AnjiR!" in its own bold 24-bit colour.
const logoSGR = "ʕ•ᴥ•ʔ " +
	"\x1b[1;38;2;243;139;168mA\x1b[0m" +
	"\x1b[1;38;2;250;179;135mn\x1b[0m" +
	"\x1b[1;38;2;249;226;175mj\x1b[0m" +
	"\x1b[1;38;2;166;227;161mi\x1b[0m" +
	"\x1b[1;38;2;137;220;235mR\x1b[0m" +
	"\x1b[1;38;2;203;166;247m!\x1b[0m"

// headerNow is the clock of the header tests.
func headerNow() time.Time { return at(14, 5, 9) }

// headerSnap is a board whose header has every field.
func headerSnap() board.Snapshot {
	return board.Snapshot{
		Repo: "/r/anjir",
		Header: board.Header{
			Version: "v0.3.0+4", Branch: "main",
			HasUpstream: true, Ahead: 2, Behind: 1, Dirty: 3,
			Test: board.TestPass, HasDisk: true, DiskFree: 18 * gib, MinFreeDiskGB: 5,
		},
		WatchdogState: watchdogstate.WatchdogState{
			LockHeld: true, HasHeartbeat: true, Last: headerNow().Add(-12 * time.Second),
		},
	}
}

// headerLine is the first line of a frame.
func headerLine(s board.Snapshot, width int, color bool) string {
	return strings.Split(Render(s, width, 24, headerNow(), color), "\n")[0]
}

const fullPlain = "ʕ•ᴥ•ʔ AnjiR!  📦 anjir  🏷️ v0.3.0+4  🌿 main ↑2↓1 ✎3  ✔ test  🐕 12s  💾 18G"

// TestHeaderColorExact: at 80 columns with colours the line is the logo with
// one SGR per letter, then the fields; the passing test and the fresh heartbeat
// are green, and a disk well above the floor is plain.
func TestHeaderColorExact(t *testing.T) {
	want := logoSGR + "  📦 anjir  🏷️ v0.3.0+4  🌿 main ↑2↓1 ✎3  " +
		"\x1b[32m✔ test\x1b[0m  \x1b[32m🐕 12s\x1b[0m  💾 18G"
	if got := headerLine(headerSnap(), 80, true); got != want {
		t.Errorf("header\n got: %q\nwant: %q", got, want)
	}
}

// TestHeaderPlainExact: without colours the same symbols and text, and no
// escape sequence at all, not even on the logo.
func TestHeaderPlainExact(t *testing.T) {
	got := headerLine(headerSnap(), 80, false)
	if got != fullPlain {
		t.Errorf("header\n got: %q\nwant: %q", got, fullPlain)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("plain header has an escape sequence: %q", got)
	}
	// The tag glyph carries U+FE0F so a terminal draws it two cells wide.
	if !strings.Contains(got, "🏷\ufe0f v0.3.0+4") {
		t.Errorf("tag glyph lacks U+FE0F: %q", got)
	}
}

// TestHeaderBranchArrowsAndDirty: the arrows show only with an upstream and a
// nonzero count; the pencil only with a dirty file.
func TestHeaderBranchArrowsAndDirty(t *testing.T) {
	cases := []struct {
		name string
		h    board.Header
		want string
	}{
		{"ahead and behind", board.Header{Branch: "main", HasUpstream: true, Ahead: 2, Behind: 1}, "🌿 main ↑2↓1"},
		{"only ahead", board.Header{Branch: "main", HasUpstream: true, Ahead: 3}, "🌿 main ↑3↓0"},
		{"only behind", board.Header{Branch: "main", HasUpstream: true, Behind: 4}, "🌿 main ↑0↓4"},
		{"in sync", board.Header{Branch: "main", HasUpstream: true}, "🌿 main"},
		{"no upstream", board.Header{Branch: "main", Ahead: 2, Behind: 1}, "🌿 main"},
		{"dirty", board.Header{Branch: "main", Dirty: 5}, "🌿 main ✎5"},
		{"clean", board.Header{Branch: "main", Dirty: 0}, "🌿 main"},
		{"all", board.Header{Branch: "dev", HasUpstream: true, Ahead: 1, Behind: 1, Dirty: 1}, "🌿 dev ↑1↓1 ✎1"},
	}
	for _, c := range cases {
		if got := branchText(c.h); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if strings.Contains(c.want, "✎0") || strings.Contains(branchText(c.h), "✎0") {
			t.Errorf("%s: shows ✎0", c.name)
		}
	}
}

// TestHeaderTestResult: ✔ and ✘ follow the last landed task; · when none has
// landed.
func TestHeaderTestResult(t *testing.T) {
	for _, c := range []struct{ in, text, sgr string }{
		{board.TestPass, "✔ test", green},
		{board.TestFail, "✘ test", red},
		{"", "· test", dim},
	} {
		if got := testField(c.in); got.text != c.text || got.sgr != c.sgr {
			t.Errorf("test %q: %q/%q, want %q/%q", c.in, got.text, got.sgr, c.text, c.sgr)
		}
	}
	s := headerSnap()
	s.Header.Test = board.TestFail
	if got := headerLine(s, 80, false); !strings.Contains(got, "✘ test") {
		t.Errorf("failed test missing in %q", got)
	}
}

// TestHeaderHeartbeatThresholds: green when fresh, yellow above two watchdog
// intervals, red when stale, "off" in red when no watchdog runs.
func TestHeaderHeartbeatThresholds(t *testing.T) {
	now := headerNow()
	run := func(age time.Duration, stale bool) watchdogstate.WatchdogState {
		return watchdogstate.WatchdogState{LockHeld: true, HasHeartbeat: true, Last: now.Add(-age), Stale: stale}
	}
	cases := []struct {
		name string
		w    watchdogstate.WatchdogState
		text string
		sgr  string
	}{
		{"fresh", run(12*time.Second, false), "🐕 12s", green},
		{"two intervals exactly", run(60*time.Second, false), "🐕 1m", green},
		{"yellow", run(61*time.Second, false), "🐕 1m", yellow},
		{"stale", run(11*time.Minute, true), "🐕 11m", red},
		{"not running", watchdogstate.WatchdogState{}, "🐕 off", red},
		{"stale heartbeat without lock", watchdogstate.WatchdogState{HasHeartbeat: true, Stale: true, Last: now.Add(-time.Hour)}, "🐕 off", red},
		{"no tick yet", watchdogstate.WatchdogState{LockHeld: true}, "🐕 --", yellow},
		{"own interval", watchdogstate.WatchdogState{LockHeld: true, HasHeartbeat: true, Last: now.Add(-25 * time.Second), Interval: 10 * time.Second}, "🐕 25s", yellow},
	}
	for _, c := range cases {
		if got := heartField(c.w, now); got.text != c.text || got.sgr != c.sgr {
			t.Errorf("%s: %q/%q, want %q/%q", c.name, got.text, got.sgr, c.text, c.sgr)
		}
	}
}

// TestHeaderDiskThresholds: red below the floor, yellow below twice the floor,
// plain above; the floor is the project's min_free_disk_gb.
func TestHeaderDiskThresholds(t *testing.T) {
	cases := []struct {
		free uint64
		min  int
		text string
		sgr  string
	}{
		{4 * gib, 5, "💾 4G", red},
		{5 * gib, 5, "💾 5G", yellow},
		{9 * gib, 5, "💾 9G", yellow},
		{10 * gib, 5, "💾 10G", ""},
		{18 * gib, 5, "💾 18G", ""},
		{1 * gib, 0, "💾 1G", ""},
		{512 << 20, 0, "💾 512M", ""},
	}
	for _, c := range cases {
		got := diskField(board.Header{HasDisk: true, DiskFree: c.free, MinFreeDiskGB: c.min})
		if got.text != c.text || got.sgr != c.sgr {
			t.Errorf("free %d, min %d: %q/%q, want %q/%q", c.free, c.min, got.text, got.sgr, c.text, c.sgr)
		}
	}
	// An unknown disk leaves the field out.
	s := headerSnap()
	s.Header.HasDisk = false
	if got := headerLine(s, 80, false); strings.Contains(got, "💾") {
		t.Errorf("unknown disk still shown: %q", got)
	}
}

// TestHeaderMissingFieldsAreLeftOut: a read that failed leaves its field out; no
// error text appears.
func TestHeaderMissingFieldsAreLeftOut(t *testing.T) {
	s := board.Snapshot{Repo: "/r/anjir"}
	got := headerLine(s, 80, false)
	if want := "ʕ•ᴥ•ʔ AnjiR!  📦 anjir  · test  🐕 off"; got != want {
		t.Errorf("header\n got: %q\nwant: %q", got, want)
	}
	if strings.Contains(strings.ToLower(got), "error") {
		t.Errorf("error text in header: %q", got)
	}
}

// TestCellWidthTable: the five emoji are two cells, U+FE0F none, and the rest
// of the header's glyphs one.
func TestCellWidthTable(t *testing.T) {
	for _, r := range "📦🏷🌿🐕💾" {
		if cellWidth(r) != 2 {
			t.Errorf("%q: %d cells, want 2", r, cellWidth(r))
		}
	}
	if cellWidth('\ufe0f') != 0 {
		t.Error("U+FE0F adds a cell")
	}
	for _, r := range "ʕ•ᴥ•ʔAnjiR!✔✘✎↑↓· x" {
		if cellWidth(r) != 1 {
			t.Errorf("%q: %d cells, want 1", r, cellWidth(r))
		}
	}
	if n := cells("🏷️ v1"); n != 5 {
		t.Errorf("cells(tag field) = %d, want 5", n)
	}
	if got := cutCells("📦📦📦", 5); got != "📦📦" {
		t.Errorf("cutCells = %q, want two whole emoji", got)
	}
}

// TestHeaderDropsFromTheRight: as the width shrinks the fields leave in the
// order of D-84: version, repository, disk, test, heartbeat, branch, and the
// logo last, cut by cells. The fields that stay keep their place on screen. A
// field is whole or absent, and the line never exceeds width-1 cells. (The name
// is the old one, from when the fields dropped from the right.)
func TestHeaderDropsFromTheRight(t *testing.T) {
	const logo = "ʕ•ᴥ•ʔ AnjiR!"
	text := map[string]string{
		"repo": "  📦 anjir", "version": "  🏷️ v0.3.0+4", "branch": "  🌿 main ↑2↓1 ✎3",
		"test": "  ✔ test", "heart": "  🐕 12s", "disk": "  💾 18G",
	}
	screen := []string{"repo", "version", "branch", "test", "heart", "disk"}
	keep := []string{"branch", "heart", "test", "disk", "repo", "version"}
	if logo+strings.Join([]string{text["repo"], text["version"], text["branch"], text["test"], text["heart"], text["disk"]}, "") != fullPlain {
		t.Fatal("test table out of date")
	}
	prev := len(keep)
	for width := 80; width >= 10; width-- {
		got := headerLine(headerSnap(), width, false)
		if strings.Contains(got, "\n") {
			t.Errorf("width %d: header wraps", width)
		}
		if n := cells(got); n > width-1 {
			t.Errorf("width %d: %d cells %q", width, n, got)
		}
		// The fields that stay: the longest prefix of keep that fits.
		shown := map[string]bool{}
		used := cells(logo)
		k := 0
		if used <= width-1 {
			for _, key := range keep {
				used += cells(text[key])
				if used > width-1 {
					break
				}
				shown[key] = true
				k++
			}
			want := logo
			for _, key := range screen {
				if shown[key] {
					want += text[key]
				}
			}
			if got != want {
				t.Errorf("width %d: %q, want %q", width, got, want)
			}
		} else if !strings.HasPrefix(logo, got) || cells(got) != width-1 {
			t.Errorf("width %d: %q is not the logo cut by cells", width, got)
		}
		if k > prev {
			t.Errorf("width %d: %d fields, more than at a larger width (%d)", width, k, prev)
		}
		prev = k
	}
	// Each field is the last to leave in its own width range: with the fields
	// of keep[:i+1] and no more, the line has exactly those.
	for i := range keep {
		used := cells(logo)
		for _, k := range keep[:i+1] {
			used += cells(text[k])
		}
		got := headerLine(headerSnap(), used+1, false)
		for j, other := range keep {
			if has := strings.Contains(got, strings.TrimSpace(text[other])); has != (j <= i) {
				t.Errorf("width %d: %q, field %s shown=%v", used+1, got, other, has)
			}
		}
	}
	if got := headerLine(headerSnap(), 13, false); got != logo {
		t.Errorf("width 13: %q, want the logo only", got)
	}
	if got := headerLine(headerSnap(), 10, false); got != "ʕ•ᴥ•ʔ Anj" {
		t.Errorf("width 10: %q, want the logo cut by cells", got)
	}
	// With colours a cut logo keeps its letters' styles and never splits one.
	if got := headerLine(headerSnap(), 10, true); got != strings.Join([]string{
		"ʕ•ᴥ•ʔ ", "\x1b[1;38;2;243;139;168mA\x1b[0m", "\x1b[1;38;2;250;179;135mn\x1b[0m", "\x1b[1;38;2;249;226;175mj\x1b[0m",
	}, "") {
		t.Errorf("width 10 colour: %q", got)
	}
}

// TestHeaderDropPriorityAt62: with typical values (version v0.0.4+12, branch
// main ↑1↓0 ✎2) the header at 62 cells shows the logo, the branch, the test,
// the heartbeat and the disk, in their usual order; the version is the first to
// go, and the repository goes next.
func TestHeaderDropPriorityAt62(t *testing.T) {
	s := headerSnap()
	s.Header.Version = "v0.0.4+12"
	s.Header.Ahead, s.Header.Behind, s.Header.Dirty = 1, 0, 2
	plain := func(width int) string {
		var b strings.Builder
		for _, p := range headerParts(s, width, headerNow()) {
			b.WriteString(p.text)
		}
		return b.String()
	}
	want62 := "ʕ•ᴥ•ʔ AnjiR!  🌿 main ↑1↓0 ✎2  ✔ test  🐕 12s  💾 18G"
	if got := plain(62); got != want62 {
		t.Errorf("62 cells: %q, want %q", got, want62)
	}
	if got := headerLine(s, 63, false); got != want62 {
		t.Errorf("pane 63: %q, want %q", got, want62)
	}
	// The repository returns before the version does.
	if got := plain(63); got != "ʕ•ᴥ•ʔ AnjiR!  📦 anjir  🌿 main ↑1↓0 ✎2  ✔ test  🐕 12s  💾 18G" {
		t.Errorf("63 cells: %q", got)
	}
	// Shrinking: disk, test, heartbeat, branch leave in this order.
	steps := []struct {
		width int
		want  string
	}{
		{52, "ʕ•ᴥ•ʔ AnjiR!  🌿 main ↑1↓0 ✎2  ✔ test  🐕 12s"},
		{44, "ʕ•ᴥ•ʔ AnjiR!  🌿 main ↑1↓0 ✎2  🐕 12s"},
		{36, "ʕ•ᴥ•ʔ AnjiR!  🌿 main ↑1↓0 ✎2"},
		{28, "ʕ•ᴥ•ʔ AnjiR!"},
		{8, "ʕ•ᴥ•ʔ An"},
	}
	for _, st := range steps {
		if got := plain(st.width); got != st.want {
			t.Errorf("%d cells: %q, want %q", st.width, got, st.want)
		}
	}
}

// TestHeaderFitsAt60: at 60 columns the whole line fits for typical values.
func TestHeaderFitsAt60(t *testing.T) {
	s := board.Snapshot{
		Repo:   "/r/x",
		Header: board.Header{Version: "v1", Branch: "main", Test: board.TestPass, HasDisk: true, DiskFree: 9 * gib, MinFreeDiskGB: 5},
		WatchdogState: watchdogstate.WatchdogState{
			LockHeld: true, HasHeartbeat: true, Last: headerNow().Add(-3 * time.Second),
		},
	}
	want := "ʕ•ᴥ•ʔ AnjiR!  📦 x  🏷️ v1  🌿 main  ✔ test  🐕 3s  💾 9G"
	if got := headerLine(s, 60, false); got != want {
		t.Errorf("header at 60\n got: %q\nwant: %q", got, want)
	}
}

// TestHeaderHasNoClockAndNoOldTitle: no clock text, and the product name only
// as the logo.
func TestHeaderHasNoClockAndNoOldTitle(t *testing.T) {
	clock := regexp.MustCompile(`\d\d:\d\d:\d\d`)
	for _, width := range []int{30, 60, 80, 120} {
		got := headerLine(headerSnap(), width, false)
		if clock.MatchString(got) {
			t.Errorf("width %d: clock in header %q", width, got)
		}
		if strings.Contains(got, "anjir2") {
			t.Errorf("width %d: the old title is back: %q", width, got)
		}
	}
}

// ansiRE matches the escape sequences paintFrame and the styles write.
var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// TestPaintedFramesLeaveTheLastColumn: in what paintFrame writes, no line is
// wider than width-1 cells, for the board (compact and full) and the detail
// view, with and without colours.
func TestPaintedFramesLeaveTheLastColumn(t *testing.T) {
	long := strings.Repeat("x", 300) + "\n" + strings.Repeat("長", 100)
	for _, width := range []int{40, 60, 80, 100} {
		for _, color := range []bool{false, true} {
			frames := map[string]string{
				"compact": paintFrame(Render(frameSnapshot(), width, 14, frameNow(), color)),
				"full":    paintFrame(Render(frameSnapshot(), width, 40, frameNow(), color)),
				"header":  paintFrame(Render(headerSnap(), width, 24, frameNow(), color)),
				"detail":  paintFrame(RenderDetail("T-1", long, 0, width, 12, color)),
			}
			for name, painted := range frames {
				body := strings.TrimSuffix(strings.TrimPrefix(painted, "\x1b[H"), "\x1b[K\x1b[J")
				for i, line := range strings.Split(body, "\x1b[K\n") {
					if n := cells(ansiRE.ReplaceAllString(line, "")); n > width-1 {
						t.Errorf("%s %d (colour %v) line %d: %d cells, want at most %d: %q", name, width, color, i, n, width-1, line)
					}
				}
			}
		}
	}
}

// TestPaintedRowKeepsItsLastCharacter: a row built to fill the whole width ends
// one cell before the edge with its last character, which the erase that
// paintFrame appends does not touch.
func TestPaintedRowKeepsItsLastCharacter(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100} {
		text := strings.Repeat("x", width-2) + "Z" + strings.Repeat("y", 40)
		painted := paintFrame(RenderDetail("T-1", text, 0, width, 8, false))
		want := strings.Repeat("x", width-2) + "Z" + "\x1b[K\n"
		if !strings.Contains(painted, "\n"+want) {
			t.Errorf("width %d: no row ends with Z before the erase: %q", width, painted)
		}
		// Every wrapped row is full: width-1 cells.
		rows := strings.Split(strings.TrimPrefix(painted, "\x1b[H"), "\x1b[K\n")
		if n := cells(rows[1]); n != width-1 {
			t.Errorf("width %d: first text row has %d cells, want %d", width, n, width-1)
		}
	}
	// A title row of the board that fills the width keeps its tail.
	s := frameSnapshot()
	s.Groups[1].Items[1].Title = strings.Repeat("t", 200)
	painted := paintFrame(Render(s, 60, 40, frameNow(), false))
	if !strings.Contains(painted, "…  reviewed  0m29s\x1b[K\n") {
		t.Errorf("title row lost its tail: %q", painted)
	}
	// Width 1 keeps its minimum: one cell.
	for _, line := range strings.Split(Render(headerSnap(), 1, 5, headerNow(), false), "\n") {
		if cells(line) > 1 {
			t.Errorf("width 1: %q", line)
		}
	}
}

// TestEmojiRowsStayWithinTheCellLimit: a row with wide emoji is cut by cells,
// not runes: no painted line of the board (full, compact) or the detail view is
// wider than width-1 cells, whatever a title or detail line holds.
func TestEmojiRowsStayWithinTheCellLimit(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100} {
		s := frameSnapshot()
		s.Groups[1].Items[1].Title = strings.Repeat("📦", 80)
		s.Groups[0].Items[0].Title = strings.Repeat("x", width-2) + "📦"
		text := strings.Repeat("x", width-2) + "📦" + "\n" + strings.Repeat("📦", 100)
		frames := map[string]string{
			"full":    paintFrame(Render(s, width, 40, frameNow(), false)),
			"compact": paintFrame(Render(s, width, 14, frameNow(), true)),
			"detail":  paintFrame(RenderDetail("T-1", text, 0, width, 12, false)),
		}
		for name, painted := range frames {
			body := strings.TrimSuffix(strings.TrimPrefix(painted, "\x1b[H"), "\x1b[K\x1b[J")
			for i, line := range strings.Split(body, "\x1b[K\n") {
				if n := cells(ansiRE.ReplaceAllString(line, "")); n > width-1 {
					t.Errorf("%s %d line %d: %d cells, want at most %d: %q", name, width, i, n, width-1, line)
				}
			}
		}
	}
}
