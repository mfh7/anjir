package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// sideOffHours is the not_during line the mockup's Main frame draws under the
// providers: two zai models with the same window, so the box names them
// "zai/*".
func sideOffHours() []board.OffHours {
	window := []string{"Mon-Fri 13:00-17:00 +07:00"}
	return []board.OffHours{
		{Model: "zai/glm-5.3", Windows: window},
		{Model: "zai/glm-5.3-flash", Windows: window},
	}
}

// sidesMainSnap is the Main frame's board with both boxes' data: the seats
// team, the providers with their usage, and the off hours.
func sidesMainSnap() board.Snapshot {
	s := seatsMainSnap()
	s.Providers = providersMainSnap().Providers
	s.Usage = providersUsage()
	s.OffHours = sideOffHours()
	return s
}

// sidesEvenSnap is the Main frame's seats beside a providers box of the same
// six rows: three one-line lanes, no usage read yet, and the off row. The fit
// tests need two halves of one height; the Main providers box is taller since
// its blocked lanes wrap (D-1219).
func sidesEvenSnap() board.Snapshot {
	s := seatsMainSnap()
	s.Providers = []board.Provider{
		{Model: "kenari/glm-5-3", Lane: "kenari", InUse: []string{"T-572"}, LastStart: providersTime(22, 5, 20)},
		{Model: "zai/glm-5.3", Lane: "zai", LastStart: providersTime(22, 5, 10)},
		{Model: "openai/gpt-6.1-sol", Lane: "chatgpt", LastStart: providersTime(22, 5, 0)},
	}
	s.OffHours = sideOffHours()
	return s
}

// sidesBusySnap is the Busy frame's board with both boxes' data.
func sidesBusySnap() board.Snapshot {
	s := seatsBusySnap()
	s.Providers = providersBusySnap().Providers
	s.Usage = providersUsage()
	s.OffHours = sideOffHours()
	return s
}

// sidesIdleSnap is the Idle frame's board with both boxes' data.
func sidesIdleSnap() board.Snapshot {
	s := seatsIdleSnap()
	s.Providers = providersIdleSnap().Providers
	s.Usage = providersUsage()
	s.OffHours = sideOffHours()
	return s
}

// goldenRowOrBlank is golden's row i, or a blank row of its width below its
// last row.
func goldenRowOrBlank(golden []string, i int) string {
	if i < len(golden) {
		return golden[i]
	}
	return strings.Repeat(" ", Cells(golden[0]))
}

// TestSidePairMatchesMockup: at the wide frame's 110 cells the two boxes are one
// pair section, and every plain row is the seats row, two blanks and the
// providers row, byte for byte, the shorter box padded with blank rows. At 60 they stack in the narrow form, so no off
// row and no wide model cell appears.
func TestSidePairMatchesMockup(t *testing.T) {
	pairs := []struct {
		name      string
		snap      board.Snapshot
		now       time.Time
		seats     []string
		providers []string
	}{
		{"Main", sidesMainSnap(), wideNow(), mainSeatsGolden, mainProvidersOffGolden},
		{"Idle", sidesIdleSnap(), providersIdleNow(), idleSeatsGolden, idleProvidersOffGolden},
		{"Busy", sidesBusySnap(), busyNow(), busySeatsGolden, busyProvidersGolden},
	}
	for _, tc := range pairs {
		t.Run(tc.name, func(t *testing.T) {
			secs := sideSections(tc.snap, 110, tc.now)
			if len(secs) != 1 {
				t.Fatalf("the frame has %d sections, want one pair", len(secs))
			}
			if secs[0].step != stepSeats || !secs[0].gap {
				t.Errorf("the pair is step %d with gap %v, want stepSeats and a gap",
					secs[0].step, secs[0].gap)
			}
			// The shorter box is padded with blank rows of its own width: the
			// providers box is the taller one since its rows carry the usage
			// (D-1219).
			want := make([]string, max(len(tc.seats), len(tc.providers)))
			for i := range want {
				want[i] = goldenRowOrBlank(tc.seats, i) + "  " + goldenRowOrBlank(tc.providers, i)
			}
			if got := rowTexts(secs[0].rows); !slices.Equal(got, want) {
				t.Errorf("the pair rows differ\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}

	stacked := []struct {
		name      string
		snap      board.Snapshot
		now       time.Time
		seats     []string
		providers []string
	}{
		{"Main", sidesMainSnap(), wideNow(), narrowSeatsGolden, narrowProvidersGolden},
		{"Busy", sidesBusySnap(), busyNow(), busyNarrowSeatsGolden, busyNarrowProvidersGolden},
	}
	for _, tc := range stacked {
		t.Run(tc.name+" narrow", func(t *testing.T) {
			secs := sideSections(tc.snap, 60, tc.now)
			if len(secs) != 2 {
				t.Fatalf("the frame has %d sections, want the seats box and the providers box", len(secs))
			}
			if secs[0].step != stepSeats || !secs[0].gap {
				t.Errorf("the seats section is step %d with gap %v, want stepSeats and a gap",
					secs[0].step, secs[0].gap)
			}
			if secs[1].step != stepProviders || secs[1].gap {
				t.Errorf("the providers section is step %d with gap %v, want stepProviders and no gap",
					secs[1].step, secs[1].gap)
			}
			if got, want := rowTexts(secs[0].rows), tc.seats; !slices.Equal(got, want) {
				t.Errorf("the seats box differs\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			if got, want := rowTexts(secs[1].rows), tc.providers; !slices.Equal(got, want) {
				t.Errorf("the providers box differs\n got:\n%s\nwant:\n%s",
					strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			for _, line := range rowTexts(secs[1].rows) {
				if strings.Contains(line, "(not_during)") {
					t.Errorf("the narrow providers box draws an off row: %q", line)
				}
			}
		})
	}
}

// TestSidePairSplit: the split of each width. The pair appears once the right
// half keeps providersMinWidth cells, the left half is the seats box's natural
// width or half of the frame, and the two titles appear only when the frame
// splits in half.
func TestSidePairSplit(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		width  int
		pair   bool
		left   int
		titled bool
	}{
		{"Main at 61 stacks", sidesMainSnap(), 61, false, 0, false},
		{"Main at 80 stacks", sidesMainSnap(), 80, false, 0, false},
		{"Main at 97 pairs plain", sidesMainSnap(), 97, true, 53, false},
		{"Main at 110 pairs titled", sidesMainSnap(), 110, true, 54, true},
		{"Main at 140 pairs titled", sidesMainSnap(), 140, true, 69, true},
		{"Busy at 97 stacks", sidesBusySnap(), 97, false, 0, false},
		{"Busy at 110 pairs plain", sidesBusySnap(), 110, true, 66, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := wideNow()
			secs := sideSections(tc.snap, tc.width, now)
			if !tc.pair {
				if len(secs) != 2 {
					t.Fatalf("the frame has %d sections, want the two stacked boxes", len(secs))
				}
				if secs[0].step != stepSeats || !secs[0].gap {
					t.Errorf("the seats section is step %d with gap %v, want stepSeats and a gap",
						secs[0].step, secs[0].gap)
				}
				if secs[1].step != stepProviders || secs[1].gap {
					t.Errorf("the providers section is step %d with gap %v, want stepProviders and no gap",
						secs[1].step, secs[1].gap)
				}
				// The wide form of both boxes, each at the frame's width.
				for i, box := range [][]row{
					seatsBox(tc.snap, tc.width, false, true),
					providersBox(tc.snap, tc.width, false, true, now),
				} {
					if got, want := rowTexts(secs[i].rows), plainBox(box); !slices.Equal(got, want) {
						t.Errorf("section %d differs from the wide box\n got:\n%s\nwant:\n%s",
							i, strings.Join(got, "\n"), strings.Join(want, "\n"))
					}
				}
				if got := strings.Join(rowTexts(secs[0].rows), "\n"); !strings.Contains(got, "claude opus-5-5") {
					t.Errorf("the stacked seats box is not the wide form:\n%s", got)
				}
				return
			}

			if len(secs) != 1 {
				t.Fatalf("the frame has %d sections, want one pair", len(secs))
			}
			if secs[0].step != stepSeats || !secs[0].gap {
				t.Errorf("the pair is step %d with gap %v, want stepSeats and a gap",
					secs[0].step, secs[0].gap)
			}
			gotLeft, ok := pairLeftWidth(secs[0].rows)
			if !ok {
				t.Fatalf("the section is no pair:\n%s", strings.Join(rowTexts(secs[0].rows), "\n"))
			}
			if gotLeft != tc.left {
				t.Errorf("the left box is %d cells, want %d", gotLeft, tc.left)
			}
			top := rowText(secs[0].rows[0])
			if got := strings.Contains(top, "seats · who works"); got != tc.titled {
				t.Errorf("the seats title is titled=%v, want %v: %q", got, tc.titled, top)
			}
			if got := strings.Contains(top, "providers · quota and errors"); got != tc.titled {
				t.Errorf("the providers title is titled=%v, want %v: %q", got, tc.titled, top)
			}
			for i, line := range rowTexts(secs[0].rows) {
				if got := Cells(line); got != tc.width {
					t.Errorf("row %d is %d cells, want %d: %q", i, got, tc.width, line)
				}
			}
		})
	}
}

// TestSideOneBoxAlone: a board with one of the two boxes draws that box alone at
// the pair's width, in its own fit step; a board with neither draws no section.
func TestSideOneBoxAlone(t *testing.T) {
	noTeam := board.Snapshot{Providers: providersMainSnap().Providers, Usage: providersUsage()}
	noProviders := seatsMainSnap()

	t.Run("no team at 110", func(t *testing.T) {
		secs := sideSections(noTeam, 110, wideNow())
		if len(secs) != 1 {
			t.Fatalf("the frame has %d sections, want the providers box alone", len(secs))
		}
		if secs[0].step != stepProviders || !secs[0].gap {
			t.Errorf("the section is step %d with gap %v, want stepProviders and a gap",
				secs[0].step, secs[0].gap)
		}
		// The pair's right half, titled because the left half is half of the
		// frame.
		if got, want := rowTexts(secs[0].rows), mainProvidersGolden; !slices.Equal(got, want) {
			t.Errorf("the providers box differs\n got:\n%s\nwant:\n%s",
				strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("no team at 60", func(t *testing.T) {
		secs := sideSections(noTeam, 60, wideNow())
		if len(secs) != 1 {
			t.Fatalf("the frame has %d sections, want the providers box alone", len(secs))
		}
		if secs[0].step != stepProviders || !secs[0].gap {
			t.Errorf("the section is step %d with gap %v, want stepProviders and a gap",
				secs[0].step, secs[0].gap)
		}
		if got, want := rowTexts(secs[0].rows), narrowProvidersGolden; !slices.Equal(got, want) {
			t.Errorf("the providers box differs\n got:\n%s\nwant:\n%s",
				strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("no providers", func(t *testing.T) {
		secs := sideSections(noProviders, 110, wideNow())
		if len(secs) != 1 {
			t.Fatalf("the frame has %d sections, want the seats box alone", len(secs))
		}
		if secs[0].step != stepSeats || !secs[0].gap {
			t.Errorf("the section is step %d with gap %v, want stepSeats and a gap",
				secs[0].step, secs[0].gap)
		}
		if got, want := rowTexts(secs[0].rows), mainSeatsGolden; !slices.Equal(got, want) {
			t.Errorf("the seats box differs\n got:\n%s\nwant:\n%s",
				strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("neither", func(t *testing.T) {
		for _, width := range []int{60, 110} {
			if secs := sideSections(board.Snapshot{}, width, wideNow()); secs != nil {
				t.Errorf("at %d the frame has %d sections, want none", width, len(secs))
			}
		}
	})
}

// TestSideSectionsFitOrder: the pair is one section, so giving up the providers
// half keeps the seats box at its own width, and a frame too short for both
// boxes of equal height loses the seats box in the same pass.
func TestSideSectionsFitOrder(t *testing.T) {
	t.Run("the providers half alone", func(t *testing.T) {
		secs := sideSections(sidesMainSnap(), 110, wideNow())
		if len(secs) != 1 {
			t.Fatalf("the frame has %d sections, want one pair", len(secs))
		}
		if !dropProvidersHalf(secs) {
			t.Fatalf("the pair kept its providers half:\n%s", strings.Join(rowTexts(secs[0].rows), "\n"))
		}
		if secs[0].step != stepSeats {
			t.Errorf("the step is %d, want stepSeats", secs[0].step)
		}
		got := rowTexts(secs[0].rows)
		if !slices.Equal(got, mainSeatsGolden) {
			t.Errorf("the seats box differs\n got:\n%s\nwant:\n%s",
				strings.Join(got, "\n"), strings.Join(mainSeatsGolden, "\n"))
		}
		for i, line := range got {
			if cells := Cells(line); cells != 54 {
				t.Errorf("row %d is %d cells, want 54: %q", i, cells, line)
			}
		}
	})

	t.Run("the whole fit", func(t *testing.T) {
		// A keep box of five rows, two of them detail rows, above a pair whose
		// halves are both six rows tall (sidesEvenSnap): the frame needs K +
		// gap + 6 rows, so the seats box goes as soon as the providers
		// half frees nothing.
		const k = 5
		keep := func() section {
			return section{rows: []row{
				boxTop([]part{{"keep", ""}}, 110, ""),
				{parts: []part{{"T-1 detail", ""}}, drop: dropJoinRow, id: "T-1"},
				{parts: []part{{"T-2 detail", ""}}, drop: dropJoinRow, id: "T-2"},
				{parts: []part{{"filler", ""}}},
				boxBottom(110, ""),
			}}
		}
		sections := func() []section {
			pair := sideSections(sidesEvenSnap(), 110, wideNow())
			return []section{keep(), pair[0]}
		}
		height := k + 1 + 6

		if rows := fitSections(sections(), height); len(rows) != height ||
			rowIndex(rows, "T-1 detail") < 0 || rowIndex(rows, "manager") < 0 || rowIndex(rows, "providers") < 0 {
			t.Errorf("budget %d drew %d rows, want the whole frame", height, len(rows))
		}
		if rows := fitSections(sections(), height-1); len(rows) != height-1 ||
			rowIndex(rows, "T-1 detail") < 0 || rowIndex(rows, "manager") < 0 || rowIndex(rows, "providers") < 0 {
			t.Errorf("budget %d drew %d rows, want only the gap row gone", height-1, len(rows))
		}
		for budget := height - 2; budget >= k; budget-- {
			rows := fitSections(sections(), budget)
			if len(rows) != k {
				t.Errorf("budget %d drew %d rows, want the keep box's %d", budget, len(rows), k)
			}
			if rowIndex(rows, "manager") >= 0 || rowIndex(rows, "providers") >= 0 {
				t.Errorf("budget %d kept a side box, want the keep box alone", budget)
			}
			if rowIndex(rows, "T-1 detail") < 0 || rowIndex(rows, "T-2 detail") < 0 {
				t.Errorf("budget %d dropped a detail row of the keep box", budget)
			}
		}
		rows := fitSections(sections(), k-1)
		if len(rows) != k-1 || rowIndex(rows, "T-1 detail") >= 0 || rowIndex(rows, "T-2 detail") < 0 {
			t.Errorf("budget %d drew %d rows, want T-1 gone and T-2 kept", k-1, len(rows))
		}
		rows = fitSections(sections(), k-2)
		if len(rows) != k-2 || rowIndex(rows, "T-1 detail") >= 0 || rowIndex(rows, "T-2 detail") >= 0 {
			t.Errorf("budget %d drew %d rows, want both detail rows gone", k-2, len(rows))
		}
		short := rowTexts(fitSections(sections(), k-5))
		if len(short) != k-2 {
			t.Fatalf("budget %d drew %d rows, want %d", k-5, len(short), k-2)
		}
		if !strings.HasPrefix(short[0], "╭") || !strings.HasPrefix(short[len(short)-1], "╰") {
			t.Errorf("a short budget lost a border of the keep box: %q ... %q", short[0], short[len(short)-1])
		}
	})
}

// TestSideTitles: the titles are the half split's alone. A left half wider than
// half of the frame leaves them out, and the stacked boxes carry none.
func TestSideTitles(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		width  int
		titled bool
	}{
		{"Main at 110", sidesMainSnap(), 110, true},
		{"Main at 140", sidesMainSnap(), 140, true},
		{"Main at 97", sidesMainSnap(), 97, false},
		{"Main at 80", sidesMainSnap(), 80, false},
		{"Main at 61", sidesMainSnap(), 61, false},
		{"Main at 60", sidesMainSnap(), 60, false},
		{"Busy at 110", sidesBusySnap(), 110, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Join(rowTexts(joinSections(sideSections(tc.snap, tc.width, wideNow()))), "\n")
			if got := strings.Contains(text, " · who works"); got != tc.titled {
				t.Errorf("the seats title is titled=%v, want %v", got, tc.titled)
			}
			if got := strings.Contains(text, " · quota and errors"); got != tc.titled {
				t.Errorf("the providers title is titled=%v, want %v", got, tc.titled)
			}
		})
	}
}
