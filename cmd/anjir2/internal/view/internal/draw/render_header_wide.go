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
// group.
const wideGap = 3

// wideJoin is the least number of blanks the wide header's keep-loop counts
// between the left group and the right one. It is not the gap the line draws: a
// line that has to cut its left group keeps wideGap before the clock.
const wideJoin = 1

// headerPartsWide is the first row of a wide frame: the mascot and the logo,
// then the repository, the branch, the sha and the state facts on the left; the
// test, the watchdog, the free disk and the clock on the right, three blanks
// apart, the clock ending at the pane's last cell. A short line drops the right
// group's items whole from its left end, the test first, then the disk, never the
// watchdog and never the clock. When nothing fits beside the left group with a
// one-blank join, the left group gives up its state facts and then is cut with
// "…", which takes the sha, the branch and the repository before the logo. The
// parts are at most width cells, so the line never wraps.
func headerPartsWide(s board.Snapshot, width int, now time.Time) []part {
	left := wideLeftParts(s)
	for _, item := range wideStateItems(s.Header) {
		left = append(left, item...)
	}
	leftWidth := partsWidth(left)
	items := wideRightItems(s, now)
	groups := wideOffGroups(items, headerWatchdogIndex(s.Header))
	// Take the widest candidate that fits: each wider one only makes the line
	// longer, so the first that fits is the widest.
	right := groups[len(groups)-1]
	fitted := false
	for _, group := range groups {
		if leftWidth+wideJoin+groupWidth(group) <= width {
			right = group
			fitted = true
			break
		}
	}
	rightWidth := groupWidth(right)
	// Nothing fits beside the whole left group, or the right group is the clock
	// alone and joins it closer than its own gap: fit the left group, which drops
	// the state facts and then cuts it with "…". The clock keeps that gap, never
	// a tighter one; a wider right group keeps the one-blank join.
	if !fitted || (len(right) == 1 && leftWidth+wideGap+rightWidth > width) {
		left = wideLeftFit(s, max(width-wideGap-rightWidth, 0))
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

// wideStateItems is the state facts of the wide header's left group in screen
// order: the base sync, then the checkout state. The base sync is " ↑a", " ↓b"
// or " ↑a↓b", the checkout is " ✎n", and each is one dim part with its own
// leading blank. A branch in sync, a clean checkout or an unknown fact adds
// nothing, so a failed read never turns into a state.
func wideStateItems(h board.Header) [][]part {
	items := make([][]part, 0, 2)
	if h.HasBaseSync && (h.BaseAhead > 0 || h.BaseBehind > 0) {
		text := " "
		if h.BaseAhead > 0 {
			text += fmt.Sprintf("↑%d", h.BaseAhead)
		}
		if h.BaseBehind > 0 {
			text += fmt.Sprintf("↓%d", h.BaseBehind)
		}
		items = append(items, []part{{text, dim}})
	}
	if h.HasDirty && h.Dirty > 0 {
		items = append(items, []part{{fmt.Sprintf(" ✎%d", h.Dirty), dim}})
	}
	return items
}

// wideLeftFit is the left group of the wide header fitted to room cells: the
// whole group with its state facts first, then without the base sync, then
// without the checkout state, then the original group cut with "…".
func wideLeftFit(s board.Snapshot, room int) []part {
	base := wideLeftParts(s)
	states := wideStateItems(s.Header)
	for drop := 0; drop <= len(states); drop++ {
		parts := make([]part, 0, len(base)+2)
		parts = append(parts, base...)
		for _, item := range states[drop:] {
			parts = append(parts, item...)
		}
		if partsWidth(parts) <= room {
			return parts
		}
	}
	return cutPartsEll(base, room)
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
		parts = append(parts, part{"  🌿 " + sanitize(s.Header.Branch), sgrWideBranch})
	}
	if s.Header.Sha != "" {
		parts = append(parts, part{" " + sanitize(s.Header.Sha), dim})
	}
	return parts
}

// headerSuffixes is items' suffixes, widest first, each keeping screen order.
func headerSuffixes(items [][]part) [][][]part {
	groups := make([][][]part, 0, len(items))
	for keep := len(items); keep > 0; keep-- {
		groups = append(groups, items[len(items)-keep:])
	}
	return groups
}

// wideOffGroups is the wide header's right group in both watchdog states, as
// candidate lists widest first: all items, then without the test, then the
// watchdog and the clock alone. The test goes before the disk, and the watchdog
// and the clock are never dropped.
func wideOffGroups(items [][]part, watchdog int) [][][]part {
	groups := [][][]part{items}
	if watchdog > 0 {
		groups = append(groups, items[watchdog:])
	}
	return append(groups, [][]part{items[watchdog], items[len(items)-1]})
}

// headerWatchdogIndex is the watchdog's position among the header's right
// items: after the test when a task has landed.
func headerWatchdogIndex(h board.Header) int {
	if h.Test == board.TestPass || h.Test == board.TestFail {
		return 1
	}
	return 0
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

// wideTestItem is "✓ test" or "✗ test" in one colour, or nil when no task has
// landed.
func wideTestItem(result string) []part {
	switch result {
	case board.TestPass:
		return []part{{"✓ test", green}}
	case board.TestFail:
		return []part{{"✗ test", red}}
	}
	return nil
}

// wideWatchdogItem is the header's watchdog field, one part: "🐕 <age>" in
// green, yellow or red by the heartbeat's level, "🐕 --" in yellow before the
// first beat, "🐕 off" in red when no watchdog runs.
func wideWatchdogItem(w watchdogstate.WatchdogState, now time.Time) []part {
	return []part{heartField(w, now)}
}

// wideDiskItem is the header's disk field, one part: "💾 <n>G", or "💾 <n>M"
// under 1 GiB, red below the project's floor, yellow below twice the floor,
// plain above; nil when the free space is unknown.
func wideDiskItem(h board.Header) []part {
	if !h.HasDisk {
		return nil
	}
	return []part{diskField(h)}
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
