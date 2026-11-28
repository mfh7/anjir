package draw

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// pasteSnap is a reduced fixture of the user's report
// (msgs/BOARDWIDTH-user-report.md): a code-writer on pi
// kenari/deepseek-v4-1-flash running T-827 and an openai lane with two
// accounts. Its seats box is 59 cells (the report's was 62), so the report's
// 30-cell providers half comes at 91 cells, not 94.
func pasteSnap() board.Snapshot {
	return board.Snapshot{
		Groups: []board.Group{{Name: "Running", Items: []board.Item{{ID: "T-827", Stages: []board.Stage{{Name: "fix", State: board.StateActive}}}}}},
		Team: []board.Member{
			{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "claude-sonnet-5-5", State: "idle"},
			{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "claude-opus-5-5", State: "idle"},
			{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "kenari/deepseek-v4-1-flash", Pane: "w1:p2", Task: "T-827", State: "working"},
			{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "pi", Model: "openai/gpt-6.1-sol", State: "idle"},
		},
		Providers: []board.Provider{
			{Model: "kenari/deepseek-v4-1-flash", Lane: "kenari", InUse: []string{"T-827"}, LastStart: providersTime(22, 5, 30)},
			{Model: "openai/gpt-6.1-sol", Lane: "openai", LastStart: providersTime(22, 5, 20)},
			{Model: "claude-sonnet-5-5", Lane: "claude", LastStart: providersTime(22, 5, 10)},
		},
		Usage: []quota.Line{
			{Lane: "kenari", Account: "pi", Window: "1mo", UsedPct: 2.1, HasUsedPct: true},
			{Lane: "kenari", Account: "pi", Window: "1wk", UsedPct: 8.6, HasUsedPct: true},
			{Lane: "openai", Account: "A", Window: "5h", UsedPct: 0, HasUsedPct: true},
			{Lane: "openai", Account: "A", Window: "1wk", UsedPct: 32, HasUsedPct: true},
			{Lane: "openai", Account: "B", Window: "5h", UsedPct: 0, HasUsedPct: true},
			{Lane: "openai", Account: "B", Window: "1wk", UsedPct: 100, HasUsedPct: true},
			{Lane: "claude", Account: "claude", Window: "5h", UsedPct: 25, HasUsedPct: true},
			{Lane: "claude", Account: "claude", Window: "1wk", UsedPct: 58, HasUsedPct: true},
		},
	}
}

// TestAccountRowsKeepTheirLineBesideLongSeats: in the reported frame the old
// split left the providers box 30 cells and moved account B's usage to its
// own row. The providers box now takes the 32 cells its account rows need
// with their percents in columns (D-1583), the seats box gives two cells of
// its model column, and every other row is
// whole. Lane rows wrap by the same rule at the wider box, so a lane head that
// wrapped at 30 cells (openai in use by T-1000) now keeps its line.
func TestAccountRowsKeepTheirLineBesideLongSeats(t *testing.T) {
	want := []string{
		"╭─ seats ───────────────────────────────────────────────╮  ╭─ providers ──────────────────╮",
		"│ ○ manager       claude sonnet-5-5           idle      │  │ ✓ kenari                     │",
		"│ ○ architect     claude opus-5-5             idle      │  │     2% 1mo · 8% 1wk · in us… │",
		"│ ● code-writer   pi kenari/deepseek-v4-1-fl… T-827 fix │  │ ✓ openai                     │",
		"│ ○ code-reviewer pi openai/gpt-6.1-sol       idle      │  │     A       0% 5h ·  32% 1wk │",
		"╰───────────────────────────────────────────────────────╯  │     B       0% 5h · 100% 1wk │",
		"                                                           │ ✓ claude   25% 5h ·  58% 1wk │",
		"                                                           ╰──────────────────────────────╯",
	}
	secs := sideSections(pasteSnap(), 91, wideNow())
	if len(secs) != 1 {
		t.Fatalf("the frame has %d sections, want one pair", len(secs))
	}
	var got []string
	for _, r := range secs[0].rows {
		got = append(got, plainRow(r))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the pair is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	s := pasteSnap()
	s.Providers[1].InUse = []string{"T-1000"}
	want[3] = "│ ● code-writer   pi kenari/deepseek-v4-1-fl… T-827 fix │  │ ✓ openai   in use by T-1000  │"
	secs = sideSections(s, 91, wideNow())
	if len(secs) != 1 {
		t.Fatalf("with openai in use the frame has %d sections, want one pair", len(secs))
	}
	got = got[:0]
	for _, r := range secs[0].rows {
		got = append(got, plainRow(r))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("with openai in use the pair is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestStackedSeatsBoxUnchanged: outside the giving split the seats box is drawn
// as before: under its natural width it cuts the row end, not the model cell,
// and a wide frame that stacks keeps every seats row whole at the frame width.
func TestStackedSeatsBoxUnchanged(t *testing.T) {
	want := []string{
		"╭─ seats ──────────────────────────────────────────────╮",
		"│ ○ manager       claude sonnet-5-5             idle   │",
		"│ ○ architect     claude opus-5-5               idle   │",
		"│ ● code-writer   pi kenari/deepseek-v4-1-flash T-827… │",
		"│ ○ code-reviewer pi openai/gpt-6.1-sol         idle   │",
		"╰──────────────────────────────────────────────────────╯",
	}
	var got []string
	for _, r := range seatsBox(pasteSnap(), 56, false, true) {
		got = append(got, plainRow(r))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("seatsBox at 56 is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	secs := sideSections(pasteSnap(), 90, wideNow())
	if len(secs) != 2 {
		t.Fatalf("at 90 the frame has %d sections, want the two stacked boxes", len(secs))
	}
	writer := "│ ● code-writer   pi kenari/deepseek-v4-1-flash T-827 fix                                │"
	if got := plainRow(secs[0].rows[3]); got != writer {
		t.Errorf("at 90 the code-writer row is\n%q\nwant\n%q", got, writer)
	}
}

// TestSeatsBoxCutsOnlyModelCell: a seats box narrower than its natural width
// keeps every seat name and state whole and cuts only model cells, with "…",
// down to its floor, where the model column is 12 cells.
func TestSeatsBoxCutsOnlyModelCell(t *testing.T) {
	s := pasteSnap()
	if got := seatsWidth(s); got != 59 {
		t.Fatalf("seatsWidth = %d, want 59", got)
	}
	if got := seatsFloor(s); got != 41 {
		t.Fatalf("seatsFloor = %d, want 41 (59 less the model column's 30-12)", got)
	}
	for _, c := range []struct {
		width  int
		writer string
	}{
		{56, "│ ● code-writer   pi kenari/deepseek-v4-1-f… T-827 fix │"},
		{41, "│ ● code-writer   pi kenari/… T-827 fix │"},
	} {
		rows := seatsBoxGiving(s, c.width, false)
		for i, r := range rows {
			if got := Cells(plainRow(r)); got != c.width {
				t.Errorf("width %d: row %d is %d cells", c.width, i, got)
			}
		}
		if got := plainRow(rows[3]); got != c.writer {
			t.Errorf("width %d: the code-writer row is %q, want %q", c.width, got, c.writer)
		}
		for i, seat := range []string{"manager ", "architect ", "code-writer ", "code-reviewer "} {
			if !strings.Contains(plainRow(rows[i+1]), seat) {
				t.Errorf("width %d: row %d lost the seat %q", c.width, i+1, seat)
			}
		}
	}
}

// TestSplitKeptWhenSeatsCannotGive: a seats box whose width comes from its seat
// names and states, not its model column, cannot give a cell, so the split
// stays as before: providers 30 cells and account B's usage on its own row.
func TestSplitKeptWhenSeatsCannotGive(t *testing.T) {
	s := pasteSnap()
	for i := range s.Team {
		s.Team[i].Seat = "a-seat-name-of-thirty-cells-" + string(rune('a'+i)) + "x"
		s.Team[i].Agent = "pi"
		s.Team[i].Model = "m"
	}
	natural := seatsWidth(s)
	if natural != seatsFloor(s) {
		t.Fatalf("seatsFloor = %d, want the natural width %d", seatsFloor(s), natural)
	}
	secs := sideSections(s, natural+2+30, wideNow())
	if len(secs) != 1 {
		t.Fatalf("the frame has %d sections, want one pair", len(secs))
	}
	var b, usage bool
	for _, r := range secs[0].rows {
		line := plainRow(r)
		if Cells(line) != natural+2+30 {
			t.Errorf("row %q is %d cells", line, Cells(line))
		}
		right := strings.TrimSpace(string([]rune(line)[natural+2:]))
		b = b || right == "│     B                      │"
		usage = usage || right == "│      0% 5h · 100% 1wk      │"
	}
	if !b || !usage {
		t.Errorf("account B is not split over two rows at 30 cells (label %v, usage %v)", b, usage)
	}
}
