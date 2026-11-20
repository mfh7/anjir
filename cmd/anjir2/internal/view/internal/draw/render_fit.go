package draw

import (
	"fmt"
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

const (
	// keepFinishedRows is how many rows of DONE and CLOSED a full layout keeps
	// before it gives up the rest to one "+N more" row.
	keepFinishedRows = 2
	// maxCompactFeed is the most activity entries the compact layout shows.
	maxCompactFeed = 3
)

// fitFull shortens a full layout body to budget rows: DONE first, then CLOSED,
// each to its newest keepFinishedRows task rows plus one "+N more" row. A body
// still too long is scrolled by the caller; nothing else is cut here.
func fitFull(body []row, budget int, s board.Snapshot) []row {
	for len(body) > budget {
		short, cut := shortenFinished(body, s, board.GroupDone)
		if !cut {
			short, cut = shortenFinished(body, s, board.GroupClosed)
		}
		if !cut {
			return body
		}
		body = short
	}
	return body
}

// shortenFinished cuts the group name of s in body to its keepFinishedRows
// newest task rows and one "+N more" row where the first cut row stood. The
// tasks s shows under FLOW (last 3) are not part of the group here, so their
// rows stay. It reports whether it changed anything; a group already that
// short leaves body alone.
func shortenFinished(body []row, s board.Snapshot, name string) ([]row, bool) {
	var items []board.Item
	for _, g := range s.Groups {
		if g.Name == name {
			items = withoutIDs(g.Items, s.FlowLast)
			break
		}
	}
	if len(items) <= keepFinishedRows {
		return body, false
	}
	keep := newestFinished(items, keepFinishedRows)
	hidden := make(map[string]bool, len(items)-keepFinishedRows)
	for _, it := range items {
		if !keep[it.ID] {
			hidden[it.ID] = true
		}
	}
	out := make([]row, 0, len(body)-len(hidden)+1)
	at := -1
	for _, r := range body {
		if r.title && hidden[r.id] {
			if at < 0 {
				at = len(out)
			}
			continue
		}
		out = append(out, r)
	}
	if at < 0 {
		return body, false
	}
	more := row{parts: []part{{fmt.Sprintf("+%d more", len(hidden)), dim}}}
	return slices.Insert(out, at, more), true
}

// newestFinished returns the ids of the n tasks that ended last, with the
// higher id on a tie. A task that never finished counts from its creation
// time.
func newestFinished(items []board.Item, n int) map[string]bool {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b board.Item) int {
		if c := finishedEnd(b).Compare(finishedEnd(a)); c != 0 {
			return c
		}
		return board.IDCmp(b.ID, a.ID)
	})
	keep := make(map[string]bool, n)
	for _, it := range sorted[:min(n, len(sorted))] {
		keep[it.ID] = true
	}
	return keep
}

// finishedEnd is the time the task ended; its creation time when it never
// finished.
func finishedEnd(it board.Item) time.Time {
	if it.Finished.IsZero() {
		return it.Created
	}
	return it.Finished
}

// compactActivity is the compact layout's feed: up to limit, at most
// maxCompactFeed, of the newest entries, newest first, without the blank line
// and the heading of the full feed.
func compactActivity(entries []board.Entry, limit int, now time.Time) []row {
	limit = min(limit, maxCompactFeed, len(entries))
	if limit <= 0 {
		return nil
	}
	out := make([]row, 0, limit)
	for i := len(entries) - 1; i >= len(entries)-limit; i-- {
		out = append(out, row{parts: entryParts(entries[i], now.Location())})
	}
	return out
}

// activityBlock is the feed: a blank line, the heading, and up to limit
// entries, newest first.
func activityBlock(entries []board.Entry, limit int, now time.Time) []row {
	block := []row{{}, {parts: []part{{"ACTIVITY", bold}}, heading: true}}
	if len(entries) == 0 {
		return append(block, row{parts: []part{{"no events yet", dim}}})
	}
	start := max(len(entries)-limit, 0)
	for i := len(entries) - 1; i >= start; i-- {
		block = append(block, row{parts: entryParts(entries[i], now.Location())})
	}
	return block
}

// entryParts is one feed row: "<hh:mm:ss> <task> <kind> <line>".
func entryParts(e board.Entry, loc *time.Location) []part {
	ts := "--:--:--"
	if !e.Time.IsZero() {
		ts = e.Time.In(loc).Format("15:04:05")
	}
	return []part{
		{ts, dim},
		{" " + e.Task, bold},
		{" " + e.Kind, kindSGR[e.Kind]},
		{" " + e.Line, ""},
	}
}
