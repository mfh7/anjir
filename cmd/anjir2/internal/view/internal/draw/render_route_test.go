package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// TestRoutedStopRows: a routed stop's join row and card row name its route
// without the NEEDS YOU colour, and it leaves the needs count; an unrouted
// stop keeps today's "stopped:" row in that colour.
func TestRoutedStopRows(t *testing.T) {
	routed := board.Item{ID: "T-1", Status: "stopped", Line: board.Line{Kind: "escalate", Text: "tests fail"}, Route: "D-7: continue after T-9"}
	plain := board.Item{ID: "T-2", Status: "stopped", Line: board.Line{Kind: "escalate", Text: "tests fail"}}
	s := board.Snapshot{Groups: []board.Group{
		{Name: board.GroupNeeds, Items: []board.Item{plain}},
		{Name: board.GroupWorking, Items: []board.Item{routed}},
	}}

	r, ok := joinRow(s, routed, 2, 80, false)
	if !ok || rowText(r) != "  └ stopped, routed D-7: continue after T-9" {
		t.Errorf("routed join row = %q, %v", rowText(r), ok)
	}
	for _, p := range r.parts {
		if p.sgr == groupSGR[board.GroupNeeds] {
			t.Errorf("routed join row has the NEEDS YOU colour: %+v", r.parts)
		}
	}
	r, ok = joinRow(s, plain, 2, 80, false)
	if !ok || rowText(r) != "  └ stopped: tests fail" || r.parts[0].sgr != groupSGR[board.GroupNeeds] {
		t.Errorf("unrouted join row = %q (%+v), %v", rowText(r), r.parts, ok)
	}

	rows := cardDetailRows(s, routed, 60)
	if len(rows) != 1 || !strings.Contains(rowText(rows[0]), "next D-7: continue after T-9") {
		t.Errorf("routed card rows = %q", rowTexts(rows))
	}
	if rows := cardDetailRows(s, plain, 60); len(rows) != 0 {
		t.Errorf("unrouted card rows = %q, want none", rowTexts(rows))
	}

	if n := needsCount(s); n != 1 {
		t.Errorf("needsCount = %d, want 1 (the routed stop is not counted)", n)
	}
	if got := needsTasks(s); len(got) != 1 || got[0].ID != "T-2" {
		t.Errorf("needsTasks = %+v, want only T-2", got)
	}
}

// TestRoutedStopWide: in a wide frame the tickets box draws a routed stop's
// route under "next" and no "now" row, the NEEDS YOU box leaves it out, the
// strip does not count it as running, and a stale watchdog draws no marker for
// it; an unrouted stop keeps the marker.
func TestRoutedStopWide(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	routed := board.Item{ID: "T-1", Title: "Routed task", Tier: "one-shot", Status: "stopped", Run: "code-writer pi / kenari/deepseek-v4-1-flash", Created: now.Add(-time.Hour), Line: board.Line{Kind: "escalate", Text: "tests fail"}, Route: "D-7: continue after T-9"}
	s := board.Snapshot{Groups: []board.Group{
		{Name: board.GroupNeeds},
		{Name: board.GroupWorking, Items: []board.Item{routed}},
	}}

	box := plainBox(ticketsBox(s, []board.Item{routed}, 110, now, false))
	var next, nowRow bool
	for _, line := range box {
		if strings.Contains(line, "next  stopped, routed D-7: continue after T-9") {
			next = true
		}
		if strings.Contains(line, "now ") {
			nowRow = true
		}
	}
	if !next || nowRow {
		t.Errorf("tickets box (next row %v, now row %v):\n%s", next, nowRow, strings.Join(box, "\n"))
	}

	frame := Render(s, 160, 40, now, false)
	if !strings.Contains(frame, "stopped, routed D-7: continue after T-9") {
		t.Errorf("wide frame does not show the route:\n%s", frame)
	}
	if strings.Contains(frame, "needs you") {
		t.Errorf("wide frame draws a NEEDS YOU box for a routed stop:\n%s", frame)
	}
	for _, c := range stripCounts(s, "landed today") {
		if strings.Contains(c.part.text, "running") && c.n != 0 {
			t.Errorf("strip running count = %d, want 0 for a routed stop", c.n)
		}
	}

	s.Watchdog = watchdogstate.Watchdog{Line: "watchdog stale", Stale: true}
	if rows := staleMarker(s, []board.Item{routed}); rows != nil {
		t.Errorf("stale marker for a routed stop = %q, want none", rowTexts(rows))
	}
	plain := routed
	plain.ID, plain.Route = "T-2", ""
	if rows := staleMarker(s, []board.Item{routed, plain}); len(rows) != 1 {
		t.Errorf("stale marker with an unrouted stop = %q, want one row", rowTexts(rows))
	}
}
