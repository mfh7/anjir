package draw

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// specSnapshot is a board whose only task is a spec parent at its children.
func specSnapshot() board.Snapshot {
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{{
		ID: "T-9", Title: "a spec task", Tier: "spec", Status: "working", Created: at(14, 0, 0),
		Stages: []board.Stage{
			{Name: "plan", State: board.StateDone},
			{Name: "children", State: board.StateActive, Note: "2/3"},
			{Name: "land", State: board.StateWaiting},
		},
	}}}}}
}

// blockingSnapshot is a board whose only task got a blocking review verdict.
func blockingSnapshot() board.Snapshot {
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{{
		ID: "T-9", Title: "a reviewed task", Tier: "reviewed", Status: "review", Created: at(14, 0, 0),
		Stages: []board.Stage{
			{Name: "write", State: board.StateDone}, {Name: "test", State: board.StateDone},
			{Name: "review", State: board.StateDone, Note: "blocking"}, {Name: "land", State: board.StateWaiting},
		},
	}}}}}
}

// oneShotSnapshot is a board whose only task is one-shot, so it has no review
// and, not having needed them, no fix and no verify either.
func oneShotSnapshot() board.Snapshot {
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{{
		ID: "T-9", Title: "a small task", Tier: "one-shot", Status: "working", Created: at(14, 0, 0),
		Stages: []board.Stage{
			{Name: "write", State: board.StateDone}, {Name: "test", State: board.StateActive},
			{Name: "land", State: board.StateWaiting},
		},
	}}}}}
}

// noStagesSnapshot is a board whose only task has no stage at all: an unknown
// state the stages do not cover.
func noStagesSnapshot(tier string) board.Snapshot {
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{{
		ID: "T-9", Title: "mystery task", Tier: tier, Status: "working", Created: at(14, 0, 0),
	}}}}}
}

// TestGridWidthBoundary: below the tickets box's boundary no wide frame draws the
// grid or the by-name rows: the card box replaces both, with and without a
// selection. The grid's own boundary, the first line wide enough for its columns
// and a minTitle title, is pinned on taskRows directly (Q13 a).
func TestGridWidthBoundary(t *testing.T) {
	s := frameSnapshot()
	tasks, _ := taskItems(s)
	w := gridWidth(tasks, frameNow()) + 1 // lines are one cell narrower than the pane
	for _, tc := range []struct {
		width    int
		sel      string
		wantGrid bool
	}{
		{w - 1, "", false},
		{w, "", true},
		{w, "T-4", false},
		{w + 2, "T-4", true},
	} {
		var texts []string
		for _, r := range taskRows(s, tasks, LineWidth(tc.width), frameNow(), false, false, tc.sel) {
			texts = append(texts, plainText(r.parts))
		}
		hasHeader := slices.ContainsFunc(texts, func(l string) bool {
			return strings.HasPrefix(l, "task  title") || strings.HasPrefix(l, "  task  title")
		})
		hasByName := slices.ContainsFunc(texts, func(l string) bool {
			return strings.HasPrefix(strings.TrimPrefix(l, "> "), "T-4 ✗ verify")
		})
		if hasHeader != tc.wantGrid || hasByName == tc.wantGrid {
			t.Errorf("width %d sel %q: header %t, by-name %t, want grid %t:\n%s",
				tc.width, tc.sel, hasHeader, hasByName, tc.wantGrid, strings.Join(texts, "\n"))
		}
	}
	// The frames themselves: the card box, and no grid header and no by-name row.
	for width := wideWidth; width <= 96; width++ {
		for _, sel := range []string{"", "T-4"} {
			frame := RenderView(s, View{Selected: sel}, width, 40, frameNow(), false)
			if tightHasGridOrByName(frame) {
				t.Errorf("%d columns sel %q: the frame keeps a grid or by-name row:\n%s", width, sel, frame)
			}
			if !tightHasCardBox(frame) {
				t.Errorf("%d columns sel %q: the frame draws no card box:\n%s", width, sel, frame)
			}
		}
	}
}

// TestOneShotRowDashes: a one-shot row shows "–" in the brief, review, fix and
// verify cells: the task has no such stage.
func TestOneShotRowDashes(t *testing.T) {
	lines := strings.Split(Render(oneShotSnapshot(), 100, 40, frameNow(), false), "\n")
	want := "│ ▸ T-9   a small task            –        ✓        ▸        –         –     –      ·         5m09 │"
	if !slices.Contains(lines, want) {
		t.Errorf("one-shot row missing:\n%s", strings.Join(lines, "\n"))
	}
}

// TestReviewBlockingCellShowsX: a review that ended blocking shows "✗" in the
// review cell of the box, in bold red with colors.
func TestReviewBlockingCellShowsX(t *testing.T) {
	s := blockingSnapshot()
	tasks := ticketsTasks(s)
	l, ok := ticketLayout(tasks, 96, frameNow())
	if !ok {
		t.Fatalf("ticketLayout says the box does not fit at 100 columns")
	}
	starts, _ := ticketColumnStarts(l)
	row := ""
	for _, line := range strings.Split(Render(s, 100, 40, frameNow(), false), "\n") {
		if strings.Contains(line, " T-9 ") {
			row = line
			break
		}
	}
	if row == "" {
		t.Fatalf("no box row for T-9")
	}
	content := string([]rune(row)[2 : len([]rune(row))-2])
	if got := boxCell(t, content, starts[3], l.stages[3]); got != "✗" {
		t.Errorf("review cell = %q, want %q", got, "✗")
	}
	colored := Render(s, 100, 40, frameNow(), true)
	if !strings.Contains(colored, ticketRed+"✗") {
		t.Errorf("blocking cell not bold red:\n%q", colored)
	}
}

// TestSpecRowShowsTheSpan: a spec task's stage columns are one text span of its
// stages, cut to the span's width.
func TestSpecRowShowsTheSpan(t *testing.T) {
	lines := strings.Split(Render(specSnapshot(), 100, 40, frameNow(), false), "\n")
	want := "│ ▸ T-9   a spec task             plan ✓ · children ▸ (2/3) · land ·                          5m09 │"
	if !slices.Contains(lines, want) {
		t.Errorf("spec row without its stage span:\n%s", strings.Join(lines, "\n"))
	}
}

// TestIdleGridIsDimAndSelectable: the idle board's grid is drawn dim, has no
// "└" rows, and its tasks are the selection.
func TestIdleGridIsDimAndSelectable(t *testing.T) {
	s := idleSnapshot()
	plain := Render(s, 80, 40, frameNow(), false)
	if !strings.Contains(plain, "T-4   fourth                one-shot") {
		t.Errorf("idle grid row missing:\n%s", plain)
	}
	if strings.Contains(plain, "└") {
		t.Errorf("idle grid has a \"└\" row:\n%s", plain)
	}
	colored := Render(s, 80, 40, frameNow(), true)
	if !strings.Contains(colored, dim+"T-4 ") {
		t.Errorf("idle grid row not dim:\n%q", colored)
	}
	found := false
	for _, line := range strings.Split(colored, "\n") {
		if !strings.HasPrefix(sgrRE.ReplaceAllString(line, ""), "task") {
			continue
		}
		if strings.Contains(line, bold) {
			t.Errorf("idle grid header not dim:\n%q", line)
		}
		found = true
	}
	if !found {
		t.Errorf("no grid header in the idle frame:\n%s", colored)
	}
	if want := []string{"T-4", "T-3", "T-2"}; !slices.Equal(selectable(s, false, 40), want) {
		t.Errorf("selectable %v, want %v", selectable(s, false, 40), want)
	}
}

// TestNoStagesRow: a task whose stages are unknown (Change 13) draws "–" in
// every stage cell of the tickets box and no detail row without a run or a team
// member; below the box boundary the card box draws its head row, its title row
// and the run's now row, and the grid keeps its cells with the tier text cut to
// eight cells or "-" when empty, pinned on taskRows directly (Q13 a).
func TestNoStagesRow(t *testing.T) {
	const boxRow = "│ ▸ T-9   mystery task            –        –        –        –         –     –      –         5m09 │"
	for _, tc := range []struct {
		tier, run string
		grid      []string
	}{
		{"exotic", "", []string{
			"task  title                    tier    write test review fix verify land   time",
			"T-9   mystery task             exotic    -    -     -     -    -     -    5m09s",
		}},
		{"exotic", "code-writer pi / qwen", []string{
			"T-9   mystery task             exotic    -    -     -     -    -     -    5m09s",
			"      └ code-writer pi/qwen",
		}},
		{"", "", []string{
			"T-9   mystery task               -       -    -     -     -    -     -    5m09s",
		}},
		{"", "code-writer pi / qwen", []string{
			"T-9   mystery task               -       -    -     -     -    -     -    5m09s",
			"      └ code-writer pi/qwen",
		}},
	} {
		s := noStagesSnapshot(tc.tier)
		s.Groups[0].Items[0].Run = tc.run
		lines := strings.Split(Render(s, 100, 40, frameNow(), false), "\n")
		if !slices.Contains(lines, boxRow) {
			t.Errorf("tier %q run %q: the box lacks its row %q:\n%s", tc.tier, tc.run, boxRow, strings.Join(lines, "\n"))
		}
		details := 0
		for _, l := range lines {
			if strings.Contains(l, "now   ") {
				details++
			}
		}
		want := 0
		if tc.run != "" {
			want = 1
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "now   code-writer · pi qwen") }) {
				t.Errorf("tier %q run %q: the box lacks the run's now row:\n%s", tc.tier, tc.run, strings.Join(lines, "\n"))
			}
		}
		if details != want {
			t.Errorf("tier %q run %q: %d now rows, want %d:\n%s", tc.tier, tc.run, details, want, strings.Join(lines, "\n"))
		}
		// Below the box boundary the frame draws the card box; the grid's own rows
		// are pinned on taskRows at 80 directly (Q13 a).
		lines = strings.Split(Render(s, 80, 40, frameNow(), false), "\n")
		if !slices.ContainsFunc(lines, func(l string) bool {
			return strings.HasPrefix(l, "│ ▸ T-9") && strings.HasSuffix(l, "5m09 │")
		}) {
			t.Errorf("tier %q run %q: no card head row with an empty phrase:\n%s", tc.tier, tc.run, strings.Join(lines, "\n"))
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "│   mystery task") }) {
			t.Errorf("tier %q run %q: no card title row:\n%s", tc.tier, tc.run, strings.Join(lines, "\n"))
		}
		// The card is its head row and its title row only: no track row, and the
		// now row when the run or a team member names one.
		first, last := boxRange(t, strings.Join(lines, "\n"))
		wantRows := 4
		if tc.run != "" {
			wantRows = 5
		}
		if got := last - first + 1; got != wantRows {
			t.Errorf("tier %q run %q: the card box has %d rows, want %d:\n%s", tc.tier, tc.run, got, wantRows, strings.Join(lines, "\n"))
		}
		tasks, _ := taskItems(s)
		var texts []string
		for _, r := range taskRows(s, tasks, LineWidth(80), frameNow(), false, false, "") {
			texts = append(texts, plainText(r.parts))
		}
		for _, want := range tc.grid {
			if !slices.Contains(texts, want) {
				t.Errorf("tier %q run %q: the grid lacks %q:\n%s", tc.tier, tc.run, want, strings.Join(texts, "\n"))
			}
		}
		if tc.run == "" && slices.ContainsFunc(texts, func(l string) bool { return strings.Contains(l, "└") }) {
			t.Errorf("tier %q run %q: the grid draws a \"└\" row without a run or team member:\n%s", tc.tier, tc.run, strings.Join(texts, "\n"))
		}
		// Below the box boundary the frame draws the card box: its head row with
		// the empty phrase and its total, its title row, and the now row only when
		// the run names one.
		lines = strings.Split(Render(s, 60, 20, frameNow(), false), "\n")
		if !slices.ContainsFunc(lines, func(l string) bool {
			return strings.HasPrefix(l, "│ ▸ T-9") && strings.HasSuffix(l, "5m09 │")
		}) {
			t.Errorf("tier %q run %q: no card head row with an empty phrase:\n%s", tc.tier, tc.run, strings.Join(lines, "\n"))
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "│   mystery task") }) {
			t.Errorf("tier %q run %q: no card title row:\n%s", tc.tier, tc.run, strings.Join(lines, "\n"))
		}
		if got, want := slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "now  code-writer · qwen") }), tc.run != ""; got != want {
			t.Errorf("tier %q run %q: now row present %t, want %t:\n%s", tc.tier, tc.run, got, want, strings.Join(lines, "\n"))
		}
	}
	if st, ok := board.CurrentStage(nil); ok || st.Name != "" {
		t.Errorf("CurrentStage(nil) = %q, %t", st.Name, ok)
	}
	if st, ok := board.CurrentStage([]board.Stage{}); ok {
		t.Errorf("CurrentStage(empty) = %q, %t", st.Name, ok)
	}
}

// TestNoFrameHasTheOldBoard: over the whole size grid no frame draws a NEEDS
// YOU, a FLOW or a single-letter stage column, or a group heading with a count.
func TestNoFrameHasTheOldBoard(t *testing.T) {
	singles := []string{" w ", " t ", " f ", " r ", " l "}
	for w := 1; w <= 120; w += 7 {
		for h := 1; h <= 50; h += 5 {
			frame := Render(frameSnapshot(), w, h, frameNow(), false)
			for _, banned := range []string{"NEEDS YOU (", "FLOW (", "FLOW (last", "TEAM", "ACTIVITY", "DONE (", "CLOSED ("} {
				if strings.Contains(frame, banned) {
					t.Fatalf("%dx%d: frame has %q:\n%s", w, h, banned, frame)
				}
			}
			for _, line := range strings.Split(frame, "\n") {
				// The count strip is the one line that may name NEEDS YOU, in a
				// narrow frame as in a wide one; it is not the old group heading.
				if strings.HasPrefix(line, " NEEDS YOU ") || strings.HasPrefix(line, " NOTHING OPEN ") {
					continue
				}
				if strings.Contains(line, "NEEDS YOU") || strings.Contains(line, "DONE (") || strings.Contains(line, "CLOSED (") {
					t.Fatalf("%dx%d: frame has a group heading: %q", w, h, line)
				}
				for _, s := range singles {
					if strings.HasPrefix(strings.TrimLeft(line, "> "), s) && len(strings.TrimSpace(strings.TrimLeft(line, "> "))) <= 20 {
						t.Fatalf("%dx%d: frame may have a single-letter stage column: %q", w, h, line)
					}
				}
			}
		}
	}
}

// wideTitleSnapshot is a board whose two tasks have titles wider than the
// title column: one of sixty emoji and one of CJK text, two cells per rune
// each.
func wideTitleSnapshot() board.Snapshot {
	stages := []board.Stage{
		{Name: "write", State: board.StateDone},
		{Name: "test", State: board.StateActive},
		{Name: "land", State: board.StateWaiting},
	}
	return board.Snapshot{Repo: "/r/shop", Groups: []board.Group{{Name: board.GroupWorking, Items: []board.Item{
		{
			ID: "T-1", Title: strings.Repeat("\U0001F42B", 60), Tier: "one-shot", Status: "working",
			Created: at(14, 0, 0), Stages: stages,
		},
		{
			ID: "T-2", Title: strings.Repeat("整備", 40), Tier: "one-shot", Status: "working",
			Created: at(14, 0, 0), Stages: stages,
		},
	}}}}
}

// TestWideTitleKeepsTheColumns: titles of emoji and CJK text are cut by
// cells, not runes, so the stage cells and the time stay in their columns: in
// the tickets box at 100 columns, and in the narrow ticket card box at 60, whose
// head rows keep the total and whose rows are the pane's 60 cells.
func TestWideTitleKeepsTheColumns(t *testing.T) {
	lines := strings.Split(Render(wideTitleSnapshot(), 100, 40, frameNow(), false), "\n")
	for _, id := range []string{"T-1", "T-2"} {
		line := ""
		for _, l := range lines {
			if strings.Contains(l, " "+id+" ") {
				line = l
				break
			}
		}
		if line == "" {
			t.Fatalf("%s: no box row:\n%s", id, strings.Join(lines, "\n"))
		}
		if !strings.HasSuffix(line, "5m09 │") {
			t.Errorf("%s: box row lost the total column: %q", id, line)
		}
		for _, mark := range []string{"✓", "▸", "·", "–"} {
			if !strings.Contains(line, mark) {
				t.Errorf("%s: box row lost a stage cell %q: %q", id, mark, line)
			}
		}
		if w := Cells(line); w != 100 {
			t.Errorf("%s: box row is %d cells, want the pane's 100: %q", id, w, line)
		}
	}
	lines = strings.Split(Render(wideTitleSnapshot(), 60, 20, frameNow(), false), "\n")
	for _, id := range []string{"T-1", "T-2"} {
		head := "│ ▸ " + id + "   test"
		if !slices.ContainsFunc(lines, func(l string) bool {
			return strings.HasPrefix(l, head) && strings.HasSuffix(l, "5m09 │")
		}) {
			t.Errorf("%s: no card head row %q with its total:\n%s", id, head, strings.Join(lines, "\n"))
		}
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, "│") && !strings.HasPrefix(line, "╭") && !strings.HasPrefix(line, "╰") {
			continue
		}
		if w := Cells(line); w != 60 {
			t.Errorf("box row %d is %d cells, want the pane's 60: %q", i, w, line)
		}
	}
}
