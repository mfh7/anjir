package draw

import (
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// landedIDs is what the landed line holds. The DONE ids are the group's tasks
// in display order, newest end time first with the tie to the higher id,
// without the ids the idle grid shows. The CLOSED ids follow when a closed
// task is among the five newest finished of the two groups together, and they
// hold every closed task in display order, also without the idle grid's ids.
func landedIDs(s board.Snapshot) (done, closed []board.Item) {
	var doneG, closedG board.Group
	for _, g := range s.Groups {
		switch g.Name {
		case board.GroupDone:
			doneG = g
		case board.GroupClosed:
			closedG = g
		}
	}
	doneItems, closedItems := displayItems(doneG), displayItems(closedG)
	all := slices.Concat(doneItems, closedItems)
	slices.SortStableFunc(all, func(a, b board.Item) int {
		if c := finishedEnd(b).Compare(finishedEnd(a)); c != 0 {
			return c
		}
		return board.IDCmp(b.ID, a.ID)
	})
	closedIDs := make(map[string]bool, len(closedItems))
	for _, it := range closedItems {
		closedIDs[it.ID] = true
	}
	for _, it := range all[:min(5, len(all))] {
		if closedIDs[it.ID] {
			return withoutIDs(doneItems, s.FlowLast), withoutIDs(closedItems, s.FlowLast)
		}
	}
	return withoutIDs(doneItems, s.FlowLast), nil
}

// landedRow is the one landed line: "landed  <id> · <id>", then
// "   closed  <id> ·" after it when closed ids are shown; without done ids
// the line starts "closed  <id> ·". Whole ids as many as fit in width cells,
// never cut. The line is nil when it would hold no id.
func landedRow(s board.Snapshot, width int) []row {
	done, closed := landedIDs(s)
	if len(done)+len(closed) == 0 {
		return nil
	}
	var parts []part
	left := width
	ids := 0
	add := func(text, sgr string) bool {
		w := Cells(sanitize(text))
		if w > left {
			return false
		}
		left -= w
		parts = append(parts, part{text, sgr})
		return true
	}
	if len(done) > 0 && add("landed", bold) {
		for i, it := range done {
			sep := "  "
			if i > 0 {
				sep = " · "
			}
			if !add(sep+sanitize(it.ID), "") {
				break
			}
			ids++
		}
	}
	if ids == 0 {
		parts, left = nil, width
	}
	if len(closed) > 0 {
		// The label is drawn only when the first closed id fits after it; a
		// label alone would hold no id.
		label := "closed"
		if ids > 0 {
			label = "   closed"
		}
		if Cells(sanitize(label))+Cells("  "+sanitize(closed[0].ID)) <= left {
			add(label, bold)
			for i, it := range closed {
				sep := "  "
				if i > 0 {
					sep = " \u00b7 "
				}
				if !add(sep+sanitize(it.ID), "") {
					break
				}
				ids++
			}
		}
	}
	if ids == 0 {
		return nil
	}
	return []row{{parts: parts}}
}

// ledgerRow is the ledger line of the full layout: "ledger", then the newest
// entries, each "<HH:MM> <task> <kind>", joined by " · ", whole entries as
// many as fit in width cells. Without entries it reads "ledger  no events
// yet". The line text of an entry is not drawn.
func ledgerRow(s board.Snapshot, width int, now time.Time) []row {
	parts := []part{{"ledger", bold}}
	left := width - Cells("ledger")
	if len(s.Activity) == 0 {
		if text := "  no events yet"; Cells(text) <= left {
			parts = append(parts, part{text, dim})
		}
		return []row{{parts: parts}}
	}
	for i := len(s.Activity) - 1; i >= 0; i-- {
		ep := entryParts(s.Activity[i], now.Location())
		w := partsWidth(ep)
		sep := "  "
		if i < len(s.Activity)-1 {
			sep = " · "
		}
		sw := Cells(sep)
		if left < sw+w {
			break
		}
		left -= sw + w
		parts = append(parts, part{sep, ""})
		parts = append(parts, ep...)
	}
	return []row{{parts: parts}}
}

// entryParts is one ledger entry: "<HH:MM> <task> <kind>", the time dim (or
// "--:--" when the entry has none), the task bold, the kind in its color.
func entryParts(e board.Entry, loc *time.Location) []part {
	ts := "--:--"
	if !e.Time.IsZero() {
		ts = e.Time.In(loc).Format("15:04")
	}
	return []part{
		{ts, dim},
		{" " + sanitize(e.Task), bold},
		{" " + sanitize(e.Kind), kindSGR[e.Kind]},
	}
}

// finishedEnd is the time the task ended; its creation time when it never
// finished.
func finishedEnd(it board.Item) time.Time {
	if it.Finished.IsZero() {
		return it.Created
	}
	return it.Finished
}
