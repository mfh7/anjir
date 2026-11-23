package draw

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// The styles of the wide header, from the approved mockup's colour table.
const (
	// sgrWideBear is the bear's #f3c063 bold, the same style as an active
	// stage.
	sgrWideBear = "\x1b[1;33m"
	// sgrWideBranch is the branch's #c4a2f6 bold, the same style as the NEEDS
	// YOU group of a ledger row.
	sgrWideBranch = "\x1b[1;35m"
)

// wideGap is the number of blanks between two items of the wide header's right
// group, and between the left group and the right one.
const wideGap = 3

// headerPartsWide is the first row of a wide frame: the mascot and the logo,
// then the repository, the branch and the sha on the left; the test, the
// watchdog, the free disk and the clock on the right, three blanks apart, the
// clock ending at the pane's last cell. A short line drops the right group's
// items whole from its left end, the test first, then the watchdog, then the
// disk, never the clock; when the left group, the gap and the clock still do
// not fit, the left group is cut with "…", which takes the sha, the branch and
// the repository before the logo. The parts are at most width cells, so the
// line never wraps.
func headerPartsWide(s board.Snapshot, width int, now time.Time) []part {
	left := wideLeftParts(s)
	items := wideRightItems(s, now)
	leftWidth := partsWidth(left)
	// Keep the clock, and take the items before it from the right while the
	// line still fits: each item added only makes the line longer, so the
	// first keep that fits is the widest one.
	keep := len(items)
	for keep > 1 && leftWidth+wideGap+groupWidth(items[len(items)-keep:]) > width {
		keep--
	}
	right := items[len(items)-keep:]
	rightWidth := groupWidth(right)
	// Even the clock alone does not fit beside the whole left group: cut the
	// left group, with "…" at the cut.
	if leftWidth+wideGap+rightWidth > width {
		left = cutPartsEll(left, max(width-wideGap-rightWidth, 0))
		leftWidth = partsWidth(left)
	}
	parts := make([]part, 0, len(left)+len(right)+2)
	parts = append(parts, left...)
	parts = append(parts, part{strings.Repeat(" ", max(width-leftWidth-rightWidth, 0)), ""})
	for i, item := range right {
		if i > 0 {
			parts = append(parts, part{strings.Repeat(" ", wideGap), ""})
		}
		parts = append(parts, item...)
	}
	return parts
}

// wideLeftParts is the left group of the wide header: the bear, a blank and the
// six letters of "AnjiR!", then the repository, the branch and the sha, each
// after its own separator. A piece that is empty leaves its separator out too.
func wideLeftParts(s board.Snapshot) []part {
	parts := []part{{strings.TrimSuffix(mascot, " "), sgrWideBear}, {" ", ""}}
	for _, l := range logoLetters {
		parts = append(parts, part{l.ch, l.sgr})
	}
	if s.Repo != "" {
		parts = append(parts, part{" " + sanitize(filepath.Base(s.Repo)), bold})
	}
	if s.Header.Branch != "" {
		parts = append(parts, part{"  " + sanitize(s.Header.Branch), sgrWideBranch})
	}
	if s.Header.Sha != "" {
		parts = append(parts, part{" " + sanitize(s.Header.Sha), dim})
	}
	return parts
}

// wideRightItems is the right group of the wide header in screen order: the
// test, the watchdog, the free disk and the clock. An item with no value is
// left out.
func wideRightItems(s board.Snapshot, now time.Time) [][]part {
	items := make([][]part, 0, 4)
	if item := wideTestItem(s.Header.Test); item != nil {
		items = append(items, item)
	}
	items = append(items, wideWatchdogItem(s.WatchdogState, now))
	if item := wideDiskItem(s.Header); item != nil {
		items = append(items, item)
	}
	return append(items, []part{{clockText(now), dim}})
}

// clockText is the header's clock: the local hour and minute.
func clockText(now time.Time) string { return now.Format("15:04") }

// wideTestItem is "tests ✓ pass" or "tests ✗ fail", or nil when no task has
// landed.
func wideTestItem(result string) []part {
	switch result {
	case board.TestPass:
		return []part{{"tests ", dim}, {"✓ pass", green}}
	case board.TestFail:
		return []part{{"tests ", dim}, {"✗ fail", red}}
	}
	return nil
}

// wideWatchdogItem is "watchdog ○ off" when no watchdog runs, else
// "watchdog ● on <age>"; the mark is green, yellow or red by the heartbeat's
// level.
func wideWatchdogItem(w watchdogstate.WatchdogState, now time.Time) []part {
	text, level := w.HeartbeatAge(now)
	if text == "off" {
		return []part{{"watchdog ", dim}, {"○ off", red}}
	}
	sgr := green
	switch level {
	case watchdogstate.HeartYellow:
		sgr = yellow
	case watchdogstate.HeartRed:
		sgr = red
	}
	return []part{{"watchdog ", dim}, {"● on", sgr}, {" " + text, dim}}
}

// wideDiskItem is "disk <free> free": red below the project's floor, yellow
// below twice the floor, plain above; nil when the free space is unknown.
func wideDiskItem(h board.Header) []part {
	if !h.HasDisk {
		return nil
	}
	const gib = 1 << 30
	floor := uint64(max(h.MinFreeDiskGB, 0)) * gib
	sgr := ""
	switch {
	case h.DiskFree < floor:
		sgr = red
	case h.DiskFree < 2*floor:
		sgr = yellow
	}
	text := fmt.Sprintf("%d GiB free", h.DiskFree/gib)
	if h.DiskFree < gib {
		text = fmt.Sprintf("%d MiB free", h.DiskFree>>20)
	}
	return []part{{"disk ", dim}, {text, sgr}}
}

// groupWidth is the width of items in cells, the gaps between them included.
func groupWidth(items [][]part) int {
	n := 0
	for i, item := range items {
		if i > 0 {
			n += wideGap
		}
		n += partsWidth(item)
	}
	return n
}
