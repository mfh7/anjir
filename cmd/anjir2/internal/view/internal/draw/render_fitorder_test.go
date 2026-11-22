package draw

import (
	"fmt"
	"strings"
	"testing"
)

// stubBox is a box of the fit stub: a top border titled title, n content rows
// named "<name> <n>", then the bottom border.
func stubBox(title, name string, n, width int) []row {
	rows := []row{boxTop([]part{{title, ""}}, width, "")}
	for i := 1; i <= n; i++ {
		rows = append(rows, boxRow([]part{{fmt.Sprintf("%s %d", name, i), ""}}, width, ""))
	}
	return append(rows, boxBottom(width, ""))
}

// stubPair is the stub's seats box (6 rows) beside the providers box (7 rows):
// the pair is 7 rows, so giving up the providers half frees one row.
func stubPair() []row {
	return boxPair(stubBox("seats", "seat", 4, 54), stubBox("providers", "provider", 5, 54), 54, 110)
}

// stubSections is the fit stub of the approved mockup's shape: header 1, strip
// 1, needs 7 with a gap, tickets 10 with a gap, the pair 7 with a gap, landed 8
// with a gap, footer 1: 39 rows. The tickets box holds three detail rows, one of
// T-571 and two of T-572.
func stubSections() []section {
	header := section{rows: []row{{parts: []part{{"header", ""}}}}}
	strip := section{rows: []row{{parts: []part{{"strip", ""}}}}}
	needs := section{rows: stubBox("needs", "needs", 5, 110), gap: true}

	tickets := []row{
		boxTop([]part{{"tickets", ""}}, 110, ""),
		{parts: []part{{"T-571 title", ""}}},
		{parts: []part{{"T-571 detail", ""}}, drop: dropJoinRow, id: "T-571"},
		{parts: []part{{"T-572 title", ""}}},
		{parts: []part{{"T-572 detail a", ""}}, drop: dropJoinRow, id: "T-572"},
		{parts: []part{{"T-572 detail b", ""}}, drop: dropJoinRow, id: "T-572"},
		{parts: []part{{"filler 1", ""}}},
		{parts: []part{{"filler 2", ""}}},
		{parts: []part{{"filler 3", ""}}},
		boxBottom(110, ""),
	}
	return []section{
		header,
		strip,
		needs,
		{rows: tickets, gap: true},
		{rows: stubPair(), step: stepSeats, gap: true},
		{rows: stubBox("landed", "landed", 6, 110), step: stepLanded, gap: true},
		{rows: []row{{parts: []part{{"footer", ""}}}}},
	}
}

// rowTexts is the plain text of every row.
func rowTexts(rows []row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = rowText(r)
	}
	return out
}

// rowIndex is the index of the first row that holds want, or -1.
func rowIndex(rows []row, want string) int {
	for i, text := range rowTexts(rows) {
		if strings.Contains(text, want) {
			return i
		}
	}
	return -1
}

func TestFitOrderSteps(t *testing.T) {
	steps := []struct {
		budget  int
		want    int
		must    []string
		mustNot []string
	}{
		{39, 39, nil, nil},
		{38, 38, nil, nil},
		{37, 37, nil, nil},
		{36, 36, nil, nil},
		{35, 35, nil, nil},
		{34, 34, []string{"landed 1", "landed 5"}, []string{"landed 6"}},
		{30, 30, []string{"landed 1"}, []string{"landed 2"}},
		{29, 27, nil, []string{"landed 1"}},
		{27, 27, nil, nil},
		{26, 26, []string{"seat 1"}, []string{"provider 1"}},
		{25, 20, nil, []string{"seat 1"}},
		{20, 20, nil, nil},
		{19, 19, nil, []string{"T-571 detail"}},
		{18, 18, []string{"T-572 detail b"}, []string{"T-572 detail a"}},
		{17, 17, nil, []string{"T-571 detail", "T-572 detail a", "T-572 detail b"}},
		{16, 17, nil, nil},
	}
	for _, c := range steps {
		t.Run(fmt.Sprintf("budget=%d", c.budget), func(t *testing.T) {
			rows := fitSections(stubSections(), c.budget)
			if len(rows) != c.want {
				t.Errorf("budget %d drew %d rows, want %d", c.budget, len(rows), c.want)
			}
			for _, want := range c.must {
				if rowIndex(rows, want) < 0 {
					t.Errorf("budget %d dropped %q, want it drawn", c.budget, want)
				}
			}
			for _, want := range c.mustNot {
				if rowIndex(rows, want) >= 0 {
					t.Errorf("budget %d kept %q, want it dropped", c.budget, want)
				}
			}
		})
	}
}

func TestFitOrderProvidersBeforeSeatsInPair(t *testing.T) {
	t.Run("pair", func(t *testing.T) {
		rows := fitSections([]section{{rows: stubPair(), step: stepSeats}}, 6)
		if len(rows) != 6 {
			t.Fatalf("budget 6 drew %d rows, want the 6-row seats box", len(rows))
		}
		if rowIndex(rows, "seat 1") < 0 {
			t.Error("the seats box left with the providers half")
		}
		if rowIndex(rows, "provider 1") >= 0 {
			t.Error("the providers half stayed")
		}
		if got := fitSections([]section{{rows: stubPair(), step: stepSeats}}, 5); len(got) != 0 {
			t.Errorf("budget 5 drew %d rows, want none", len(got))
		}
	})

	t.Run("equal-heights", func(t *testing.T) {
		// The providers half frees no row when both boxes are as tall, so the
		// seats box goes in the same pass.
		pair := boxPair(stubBox("seats", "seat", 4, 54), stubBox("providers", "provider", 4, 54), 54, 110)
		if got := fitSections([]section{{rows: pair, step: stepSeats}}, 5); len(got) != 0 {
			t.Errorf("budget 5 drew %d rows, want none", len(got))
		}
	})

	t.Run("stacked", func(t *testing.T) {
		stacked := func() []section {
			return []section{
				{rows: stubBox("seats", "seat", 4, 110), step: stepSeats},
				{rows: stubBox("providers", "provider", 3, 110), step: stepProviders},
				{rows: stubBox("landed", "landed", 2, 110), step: stepLanded},
			}
		}
		if rows := fitSections(stacked(), 14); len(rows) != 14 || rowIndex(rows, "landed 1") < 0 || rowIndex(rows, "landed 2") >= 0 {
			t.Errorf("budget 14 drew %d rows, want 14 with one landed row left", len(rows))
		}
		if rows := fitSections(stacked(), 13); len(rows) != 11 || rowIndex(rows, "landed 1") >= 0 {
			t.Errorf("budget 13 drew %d rows, want 11 without the landed box", len(rows))
		}
		rows := fitSections(stacked(), 10)
		if len(rows) != 6 || rowIndex(rows, "seat 1") < 0 || rowIndex(rows, "provider 1") >= 0 {
			t.Errorf("budget 10 drew %d rows, want the 6-row seats box alone", len(rows))
		}
		if got := fitSections(stacked(), 5); len(got) != 0 {
			t.Errorf("budget 5 drew %d rows, want none", len(got))
		}
	})
}

func TestFitOrderKeepsDetailBoxBorders(t *testing.T) {
	// A stepDetail box is a box like any other: its borders are not detail
	// rows, because a detail row is a row whose own drop is dropJoinRow. They
	// have no id, so a fit that took them would drop the top border first and
	// break the box.
	detailBox := func() []section {
		return []section{{
			rows: []row{
				boxTop([]part{{"tickets", ""}}, 40, ""),
				{parts: []part{{"T-571 now", ""}}, drop: dropJoinRow, id: "T-571"},
				{parts: []part{{"T-572 now", ""}}, drop: dropJoinRow, id: "T-572"},
				boxBottom(40, ""),
			},
			step: stepDetail,
		}}
	}
	for budget := 0; budget <= 4; budget++ {
		rows := fitSections(detailBox(), budget)
		if len(rows) < 2 {
			t.Fatalf("budget %d drew %d rows, want the two borders", budget, len(rows))
		}
		if got := rowText(rows[0]); !strings.HasPrefix(got, "╭") {
			t.Errorf("budget %d lost the top border: first row %q", budget, got)
		}
		if got := rowText(rows[len(rows)-1]); !strings.HasPrefix(got, "╰") {
			t.Errorf("budget %d lost the bottom border: last row %q", budget, got)
		}
	}
}

func TestFitOrderNeverDrops(t *testing.T) {
	stub := stubSections()
	markers := []string{
		"header",
		"strip",
		rowText(stub[2].rows[0]),
		rowText(stub[3].rows[0]),
		"footer",
	}
	for budget := 0; budget <= 40; budget++ {
		rows := fitSections(stubSections(), budget)
		last := -1
		for _, want := range markers {
			i := rowIndex(rows, want)
			if i < 0 {
				t.Fatalf("budget %d dropped %q", budget, want)
			}
			if i <= last {
				t.Fatalf("budget %d draws %q out of order", budget, want)
			}
			last = i
		}
	}
}
