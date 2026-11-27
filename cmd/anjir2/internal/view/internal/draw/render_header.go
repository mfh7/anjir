package draw

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// mascot is the small bear before the name.
const mascot = "ʕ•ᴥ•ʔ "

// logoLetters are the six characters of "AnjiR!", each with its own 24-bit
// colour, in bold.
var logoLetters = [6]struct{ ch, sgr string }{
	{"A", "\x1b[1;38;2;243;139;168m"},
	{"n", "\x1b[1;38;2;250;179;135m"},
	{"j", "\x1b[1;38;2;249;226;175m"},
	{"i", "\x1b[1;38;2;166;227;161m"},
	{"R", "\x1b[1;38;2;137;220;235m"},
	{"!", "\x1b[1;38;2;203;166;247m"},
}

// logoParts is the mascot and the name as parts, each letter in its colour.
func logoParts() []part {
	parts := []part{{mascot, ""}}
	for _, l := range logoLetters {
		parts = append(parts, part{l.ch, l.sgr})
	}
	return parts
}

// headerParts is the header line, as many whole fields as fit in width cells:
// the logo, then the repository, the version, the branch, the last test, the
// watchdog heartbeat and the free disk, each after two spaces. When they do not
// all fit, fields are left out in a fixed order: the version, the repository,
// the disk, the test, the heartbeat, the branch, and the logo last. The fields
// that stay keep their place on screen; a field is shown whole or not at all,
// and only a logo that alone does not fit is cut. The parts never exceed width
// cells, so the line never wraps.
func headerParts(s board.Snapshot, width int, now time.Time) []part {
	logo := logoParts()
	if width < cellsOf(logo) {
		return cutPartsCells(logo, width)
	}
	fields := headerFields(s, now)
	// keep lists the fields from the last to leave to the first to leave; the
	// shown ones are the longest prefix of it that fits.
	left := width - cellsOf(logo)
	shown := map[string]bool{}
	for _, key := range headerKeepOrder {
		f, ok := fields[key]
		if !ok {
			continue
		}
		need := 2 + Cells(f.text)
		if need > left {
			break
		}
		left -= need
		shown[key] = true
	}
	parts := logo
	for _, key := range headerScreenOrder {
		if shown[key] {
			parts = append(parts, part{"  ", ""}, fields[key])
		}
	}
	return parts
}

// Field keys of the header.
const (
	fieldRepo    = "repo"
	fieldVersion = "version"
	fieldBranch  = "branch"
	fieldTest    = "test"
	fieldHeart   = "heart"
	fieldDisk    = "disk"
)

// headerScreenOrder is the order of the fields on screen, after the logo.
var headerScreenOrder = []string{fieldRepo, fieldVersion, fieldBranch, fieldTest, fieldHeart, fieldDisk}

// headerKeepOrder is the order in which fields stay when the width is short:
// the branch, the heartbeat, the test, the disk, the repository, the version.
// The version is the first to go, the branch the last before the logo.
var headerKeepOrder = []string{fieldBranch, fieldHeart, fieldTest, fieldDisk, fieldRepo, fieldVersion}

// cellsOf is the width of parts in cells.
func cellsOf(parts []part) int {
	n := 0
	for _, p := range parts {
		n += Cells(p.text)
	}
	return n
}

// cutPartsCells keeps the first width cells of parts, each piece with its style.
func cutPartsCells(parts []part, width int) []part {
	var out []part
	for _, p := range parts {
		text := cutCells(p.text, width)
		if text == "" {
			break
		}
		width -= Cells(text)
		out = append(out, part{text, p.sgr})
	}
	return out
}

// headerFields are the fields after the logo, by key, each one part. A field
// with no value is left out.
func headerFields(s board.Snapshot, now time.Time) map[string]part {
	h := s.Header
	fs := map[string]part{}
	if s.Repo != "" {
		fs[fieldRepo] = part{"📦 " + sanitize(filepath.Base(s.Repo)), ""}
	}
	if h.Version != "" {
		fs[fieldVersion] = part{"🏷️ " + sanitize(h.Version), ""}
	}
	if h.Branch != "" {
		fs[fieldBranch] = part{branchText(h), ""}
	}
	fs[fieldTest] = testField(h.Test)
	fs[fieldHeart] = heartField(s.WatchdogState, now)
	if h.HasDisk {
		fs[fieldDisk] = diskField(h)
	}
	return fs
}

// branchText is "🌿 <branch>", with " ↑a↓b" when an upstream exists and the
// branch is ahead or behind it, and " ✎n" when n files are dirty.
func branchText(h board.Header) string {
	t := "🌿 " + sanitize(h.Branch)
	if h.HasUpstream && (h.Ahead != 0 || h.Behind != 0) {
		t += fmt.Sprintf(" ↑%d↓%d", h.Ahead, h.Behind)
	}
	if h.Dirty > 0 {
		t += fmt.Sprintf(" ✎%d", h.Dirty)
	}
	return t
}

// testField is the last landed task's test: green ✔, red ✘, or a dim · when no
// task has landed.
func testField(result string) part {
	switch result {
	case board.TestPass:
		return part{"✔ test", green}
	case board.TestFail:
		return part{"✘ test", red}
	}
	return part{"· test", dim}
}

// heartField is the watchdog's dot, "🐕 ●", coloured by the heartbeat's level:
// green on time, yellow late or before the first beat, red stale or with no
// watchdog. The age itself is for anjir2 status, not the header.
func heartField(w watchdogstate.WatchdogState, now time.Time) part {
	_, level := w.HeartbeatAge(now)
	sgr := green
	switch level {
	case watchdogstate.HeartYellow:
		sgr = yellow
	case watchdogstate.HeartRed:
		sgr = red
	}
	return part{heartOn, sgr}
}

// heartOn and heartOff are the two phases of the watchdog's dot; only an
// on-time watchdog shows heartOff, every other blink phase (View.Blink).
const (
	heartOn  = "🐕 ●"
	heartOff = "🐕 ○"
)

// blinkHeart draws the off phase of a green watchdog dot in head: the dot of a
// late, stale or stopped watchdog stays as it is.
func blinkHeart(head []row) {
	for i := range head {
		for j, p := range head[i].parts {
			if p.text == heartOn && p.sgr == green {
				head[i].parts[j].text = heartOff
			}
		}
	}
}

// diskField is "💾 <free>": red below the project's floor, yellow below twice
// the floor, plain above.
func diskField(h board.Header) part {
	const gib = 1 << 30
	floor := uint64(max(h.MinFreeDiskGB, 0)) * gib
	sgr := ""
	switch {
	case h.DiskFree < floor:
		sgr = red
	case h.DiskFree < 2*floor:
		sgr = yellow
	}
	text := fmt.Sprintf("%dG", h.DiskFree/gib)
	if h.DiskFree < gib {
		text = fmt.Sprintf("%dM", h.DiskFree>>20)
	}
	return part{"💾 " + text, sgr}
}
