package draw

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The two heads-up goldens come from the command above the needs-you goldens in
// render_needs_box_test.go:13-37: it printed them after the four needs groups (run
// 2026-11-23 on the D-628 files). Their derivations are the architect's Q10 and
// Q15: the mark's own words at both widths, " for 5 min" left out because no board
// source has it, and the interrupt note ending "a 2nd time stops it".
var (
	busyHeadsUpGolden = []string{
		`╭─ heads-up ─ nothing to do yet, watch ──────────────────────────────────────────────────────────────────────╮`,
		`│ ◎ T-570  writer pane w8:p1AC: O2 cycling screen · flow interrupted it once; a 2nd time stops it            │`,
		`│ ◎ manager  pane w8:p1 O3 frozen behind a timer · notice only                                               │`,
		`│ ◆ T-567  ready to apply, verified b93adaf · waits: an apply runs (T-562) · then anjir2 continue T-567      │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	busyNarrowHeadsUpGolden = []string{
		`╭─ heads-up ───────────────────────────────────────────────╮`,
		`│ ◎ T-570 writer pane O2 cycling screen                    │`,
		`│         flow interrupted it once; a 2nd time stops it    │`,
		`│ ◎ manager pane O3 frozen behind a timer · notice only    │`,
		`│ ◆ T-567 ready to apply · an apply runs (T-562)           │`,
		`│         then anjir2 continue T-567                       │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// headsUpBusySnap is the Busy frame's board with the three rows the heads-up box
// draws: T-570's odd mark, the manager's seat odd row and the apply lock T-562
// holds while T-567 waits to apply.
func headsUpBusySnap() board.Snapshot {
	s := needsBusySnap()
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			it := &s.Groups[gi].Items[i]
			if it.ID == "T-570" {
				it.Odd = board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: "cycling screen", Interrupted: true}
			}
		}
	}
	s.SeatOdd = []board.SeatOdd{
		{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"},
	}
	s.ApplyLock = "T-562"
	return s
}

// headsUpRowsText is a heads-up box's content rows at width, borders and padding
// left out. nil when the box draws nothing.
func headsUpRowsText(t *testing.T, s board.Snapshot, width int) []string {
	t.Helper()
	box := headsUpBox(s, width)
	if box == nil {
		return nil
	}
	out := make([]string, 0, len(box)-2)
	for _, r := range box[1 : len(box)-1] {
		out = append(out, needsBoxText(t, r))
	}
	return out
}

// TestHeadsUpBoxMatchesMockup: the whole heads-up box is the mockup's box at 110
// and at 60 columns, byte for byte, row count included.
func TestHeadsUpBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		width  int
		golden []string
	}{
		{"Busy", 110, busyHeadsUpGolden},
		{"BusyNarrow", 60, busyNarrowHeadsUpGolden},
	}
	for _, tc := range cases {
		got := plainBox(headsUpBox(headsUpBusySnap(), tc.width))
		if len(got) != len(tc.golden) {
			t.Fatalf("%s: the box has %d rows, want %d:\n%s",
				tc.name, len(got), len(tc.golden), strings.Join(got, "\n"))
		}
		if !slices.Equal(got, tc.golden) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				tc.name, strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
		}
	}
}

// TestHeadsUpRows: the three row kinds at 110 and at 60 columns, over small
// boards. The role comes from the team member, then the run's seat, then "run";
// a seat outcome shows its kind or its reason; a ready task names its verified
// commit and what it waits for; and the rows come in the order task odd, seat
// odd, ready. An idle board draws no row for a finished task, odd mark or not.
func TestHeadsUpRows(t *testing.T) {
	group := func(name string, items ...board.Item) board.Group {
		return board.Group{Name: name, Items: items}
	}
	odd := func(id string, o board.OddMark) board.Item {
		return board.Item{ID: id, Title: "a task", Status: "working", Odd: o}
	}
	ready := func(id, line string) board.Item {
		return board.Item{ID: id, Title: "a ready task", Status: "ready", Line: board.Line{Kind: "merge", Text: line}}
	}
	const (
		interrupt = "flow interrupted it once; a 2nd time stops it"
		cycling   = "cycling screen"
		frozen    = "frozen behind a timer"
	)
	manager := board.SeatOdd{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: frozen}

	cases := []struct {
		name    string
		groups  []board.Group
		team    []board.Member
		seatOdd []board.SeatOdd
		lock    string
		flow    []board.Item
		want110 []string
		want60  []string
	}{
		{
			name:   "task odd, member role",
			groups: []board.Group{group(board.GroupWorking, odd("T-570", board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: cycling}))},
			team:   []board.Member{{Seat: "code-writer", Role: board.RoleWriter, Task: "T-570"}},
			want110: []string{
				"◎ T-570  writer pane w8:p1AC: O2 cycling screen",
			},
			want60: []string{
				"◎ T-570 writer pane O2 cycling screen",
			},
		},
		{
			name: "task odd, seat role, interrupted",
			groups: []board.Group{group(board.GroupWorking,
				board.Item{ID: "T-1", Status: "working", Run: "code-reviewer pi / kenari/glm-5-3",
					Odd: board.OddMark{Pane: "w8:p1", Kind: "O3", What: frozen, Interrupted: true}})},
			want110: []string{
				"◎ T-1  code-reviewer pane w8:p1: O3 frozen behind a timer · " + interrupt,
			},
			want60: []string{
				"◎ T-1 code-reviewer pane O3 frozen behind a timer",
				headsUpGutter + interrupt,
			},
		},
		{
			name:   "task odd, no role, no pane",
			groups: []board.Group{group(board.GroupWorking, odd("T-2", board.OddMark{Kind: "O1", What: "garbage"}))},
			want110: []string{
				"◎ T-2  run pane: O1 garbage",
			},
			want60: []string{
				"◎ T-2 run pane O1 garbage",
			},
		},
		{
			name:    "seat odd, notice only",
			seatOdd: []board.SeatOdd{{Seat: manager.Seat, Pane: manager.Pane, Kind: manager.Kind, What: manager.What, Outcome: "frozen screen: notice only"}},
			want110: []string{
				"◎ manager  pane w8:p1 O3 frozen behind a timer · notice only",
			},
			want60: []string{
				"◎ manager pane O3 frozen behind a timer · notice only",
			},
		},
		{
			name: "seat odd, not interrupted",
			// A short mark so the outcome keeps its words at 60 columns.
			seatOdd: []board.SeatOdd{{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen", Outcome: "input line not empty: not interrupted"}},
			want110: []string{
				"◎ manager  pane w8:p1 O3 frozen · not interrupted",
			},
			want60: []string{
				"◎ manager pane O3 frozen · not interrupted",
			},
		},
		{
			name:    "seat odd, interrupted",
			seatOdd: []board.SeatOdd{{Seat: manager.Seat, Pane: manager.Pane, Kind: manager.Kind, What: manager.What, Outcome: "interrupted"}},
			want110: []string{
				"◎ manager  pane w8:p1 O3 frozen behind a timer · interrupted",
			},
			want60: []string{
				"◎ manager pane O3 frozen behind a timer · interrupted",
			},
		},
		{
			name: "seat odd, refusal keeps its reason",
			// A short mark so the reason keeps its words at 60 columns.
			seatOdd: []board.SeatOdd{{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: "frozen", Outcome: "interrupt failed: x; y"}},
			want110: []string{
				"◎ manager  pane w8:p1 O3 frozen · interrupt failed: x; y",
			},
			want60: []string{
				"◎ manager pane O3 frozen · interrupt failed: x; y",
			},
		},
		{
			name:    "seat odd, no outcome",
			seatOdd: []board.SeatOdd{{Seat: manager.Seat, Pane: manager.Pane, Kind: manager.Kind, What: manager.What}},
			want110: []string{
				"◎ manager  pane w8:p1 O3 frozen behind a timer",
			},
			want60: []string{
				"◎ manager pane O3 frozen behind a timer",
			},
		},
		{
			name:   "ready with a sha, lock held by another task",
			groups: []board.Group{group(board.GroupReady, ready("T-567", "ready: verified b93adaf, waits for a clean checkout"))},
			lock:   "T-562",
			want110: []string{
				"◆ T-567  ready to apply, verified b93adaf · waits: an apply runs (T-562) · then anjir2 continue T-567",
			},
			want60: []string{
				"◆ T-567 ready to apply · an apply runs (T-562)",
				headsUpGutter + "then anjir2 continue T-567",
			},
		},
		{
			name:   "ready without a sha, lock held by itself",
			groups: []board.Group{group(board.GroupReady, ready("T-567", ""))},
			lock:   "T-567",
			want110: []string{
				"◆ T-567  ready to apply · waits: a clean checkout · then anjir2 continue T-567",
			},
			want60: []string{
				"◆ T-567 ready to apply · waits for a clean checkout",
				headsUpGutter + "then anjir2 continue T-567",
			},
		},
		{
			name:   "ready without a sha, no lock",
			groups: []board.Group{group(board.GroupReady, ready("T-567", ""))},
			want110: []string{
				"◆ T-567  ready to apply · waits: a clean checkout · then anjir2 continue T-567",
			},
			want60: []string{
				"◆ T-567 ready to apply · waits for a clean checkout",
				headsUpGutter + "then anjir2 continue T-567",
			},
		},
		{
			name: "order: task odd, seat odd, ready",
			groups: []board.Group{
				group(board.GroupWorking,
					odd("T-570", board.OddMark{Pane: "w8:p1AC", Kind: "O2", What: cycling}),
					odd("T-572", board.OddMark{Pane: "w8:p1AA", Kind: "O1", What: "cycling too"})),
				group(board.GroupReady,
					ready("T-568", ""),
					ready("T-567", "ready: verified b93adaf, waits for a clean checkout")),
			},
			team: []board.Member{{Seat: "code-writer", Role: board.RoleWriter, Task: "T-570"}},
			seatOdd: []board.SeatOdd{
				{Seat: "manager", Pane: "w8:p1", Kind: "O3", What: frozen, Outcome: "frozen screen: notice only"},
				{Seat: "architect", Pane: "w8:p2", Kind: "O2", What: cycling, Outcome: "interrupted"},
			},
			lock: "T-562",
			want110: []string{
				"◎ T-570  writer pane w8:p1AC: O2 cycling screen",
				"◎ T-572  run pane w8:p1AA: O1 cycling too",
				"◎ manager  pane w8:p1 O3 frozen behind a timer · notice only",
				"◎ architect  pane w8:p2 O2 cycling screen · interrupted",
				"◆ T-567  ready to apply, verified b93adaf · waits: an apply runs (T-562) · then anjir2 continue T-567",
				"◆ T-568  ready to apply · waits: an apply runs (T-562) · then anjir2 continue T-568",
			},
			want60: []string{
				"◎ T-570 writer pane O2 cycling screen",
				"◎ T-572 run pane O1 cycling too",
				"◎ manager pane O3 frozen behind a timer · notice only",
				"◎ architect pane O2 cycling screen · interrupted",
				"◆ T-567 ready to apply · an apply runs (T-562)",
				headsUpGutter + "then anjir2 continue T-567",
				"◆ T-568 ready to apply · an apply runs (T-562)",
				headsUpGutter + "then anjir2 continue T-568",
			},
		},
		{
			name: "idle board, odd finished task",
			flow: []board.Item{{
				ID: "T-4", Status: "done",
				Odd: board.OddMark{Pane: "w8:p1", Kind: "O2", What: cycling},
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := board.Snapshot{Groups: tc.groups, Team: tc.team, SeatOdd: tc.seatOdd, ApplyLock: tc.lock, FlowLast: tc.flow}
			for _, c := range []struct {
				width int
				want  []string
			}{{110, tc.want110}, {60, tc.want60}} {
				got := headsUpRowsText(t, s, c.width)
				if !slices.Equal(got, c.want) {
					t.Errorf("width %d: rows differ\n got:\n%s\nwant:\n%s",
						c.width, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
				}
				if (headsUpBox(s, c.width) == nil) != (len(c.want) == 0) {
					t.Errorf("width %d: nil = %t, want %t",
						c.width, headsUpBox(s, c.width) == nil, len(c.want) == 0)
				}
			}
		})
	}
}

// TestHeadsUpBoxNilWhenNothing: a board with nothing to watch draws no box. A
// ready task alone draws the top, its row and the bottom.
func TestHeadsUpBoxNilWhenNothing(t *testing.T) {
	cases := []struct {
		name string
		s    board.Snapshot
	}{
		{"zero snapshot", board.Snapshot{}},
		{"only NEEDS YOU and WORKING tasks", mainTicketsSnap()},
		{"idle board", board.Snapshot{FlowLast: []board.Item{{ID: "T-4", Status: "done"}}}},
	}
	for _, tc := range cases {
		if box := headsUpBox(tc.s, 110); box != nil {
			t.Errorf("%s: the box has %d rows, want nil:\n%s", tc.name, len(box), strings.Join(plainBox(box), "\n"))
		}
	}

	box := headsUpBox(needsBusySnap(), 110)
	if len(box) != 3 {
		t.Fatalf("a ready board draws %d rows, want the top, one ready row and the bottom:\n%s",
			len(box), strings.Join(plainBox(box), "\n"))
	}
	want := "◆ T-567  ready to apply, verified b93adaf · waits: a clean checkout · then anjir2 continue T-567"
	if got := needsBoxText(t, box[1]); got != want {
		t.Errorf("ready row = %q\nwant %q", got, want)
	}
}

// TestHeadsUpBoxWidths: every row of the box is exactly w cells wide, whatever
// the width and the script of its text, and the title's suffix appears only from
// wideWidth up. At 60 the narrow forms take two rows for an interrupted task and
// a ready one; at 61 the wide forms take one each.
func TestHeadsUpBoxWidths(t *testing.T) {
	busy := headsUpBusySnap()
	script := board.Snapshot{
		Groups: []board.Group{
			{Name: board.GroupWorking, Items: []board.Item{{
				ID: "T-9📦", Title: "emoji", Status: "working",
				Odd: board.OddMark{Pane: "国", Kind: "O2", What: "标签 cycling 画面", Interrupted: true},
			}}},
			{Name: board.GroupReady, Items: []board.Item{{
				ID: "T-7📦", Status: "ready",
				Line: board.Line{Kind: "merge", Text: "ready: verified 9e9c7cb, waits for a clean checkout"},
			}}},
		},
		Team:      []board.Member{{Seat: "code-writer", Role: board.RoleWriter, Task: "T-9📦"}},
		SeatOdd:   []board.SeatOdd{{Seat: "man📦ger", Pane: "国", Kind: "O3", What: "标签", Outcome: "frozen screen: notice only"}},
		ApplyLock: "T-1📦",
	}
	for w := 12; w <= 140; w++ {
		for _, c := range []struct {
			name string
			s    board.Snapshot
		}{{"busy", busy}, {"emoji and CJK", script}} {
			box := headsUpBox(c.s, w)
			if box == nil {
				t.Fatalf("%s: no box at width %d", c.name, w)
			}
			for i, r := range box {
				line := plainText(r.parts)
				if got := Cells(line); got != w {
					t.Errorf("%s at width %d: row %d is %d cells: %q", c.name, w, i, got, line)
				}
				if strings.ContainsRune(line, '\uFFFD') {
					t.Errorf("%s at width %d: row %d holds a broken rune: %q", c.name, w, i, line)
				}
			}
			want := w >= wideWidth
			if got := strings.Contains(plainText(box[0].parts), " ─ nothing to do yet, watch"); got != want {
				t.Errorf("%s at width %d: title suffix = %t, want %t: %q",
					c.name, w, got, want, plainText(box[0].parts))
			}
		}
	}

	if got := len(headsUpBox(busy, 60)); got != 7 {
		t.Errorf("at 60 the box has %d rows, want 7 (two for T-570 and T-567)", got)
	}
	if got := len(headsUpBox(busy, 61)); got != 5 {
		t.Errorf("at 61 the box has %d rows, want 5 (one for each item)", got)
	}
}

// TestHeadsUpBoxColor: the box's colours are the mockup's, and a coloured row
// holds the plain text of its parts once the styles are removed (G10).
func TestHeadsUpBoxColor(t *testing.T) {
	s := headsUpBusySnap()
	wide := headsUpBox(s, 110)
	narrow := headsUpBox(s, 60)
	for _, c := range []struct {
		width int
		box   []row
	}{{110, wide}, {60, narrow}} {
		for i, r := range c.box {
			got := sgrRE.ReplaceAllString(fit(r.parts, c.width, true), "")
			if want := plainText(r.parts); got != want {
				t.Errorf("width %d: row %d without its styles = %q, want %q", c.width, i, got, want)
			}
		}
	}

	for _, r := range append(append([]row{}, wide...), narrow...) {
		if r.parts[0].sgr != yellow || r.parts[len(r.parts)-1].sgr != yellow {
			t.Errorf("border of %q is not yellow: %q", plainText(r.parts), r.parts[0].sgr)
		}
	}
	if !hasPart(wide[0].parts, "heads-up", ticketYellow) {
		t.Errorf("wide title name is not ticketYellow: %q", plainText(wide[0].parts))
	}
	if !hasPart(wide[0].parts, " ─ nothing to do yet, watch", yellow) {
		t.Errorf("wide title suffix is not yellow: %q", plainText(wide[0].parts))
	}

	task := needsRowWith(t, wide, "◎ T-570")
	for _, p := range []struct{ text, sgr string }{
		{"◎ T-570", ticketYellow},
		{"  writer pane w8:p1AC: ", ""},
		{"O2 cycling screen", yellow},
		{" · flow interrupted it once; a 2nd time stops it", dim},
	} {
		if !hasPart(task.parts, p.text, p.sgr) {
			t.Errorf("wide task row has no %q (%q): %q", p.text, p.sgr, plainText(task.parts))
		}
	}

	seat := needsRowWith(t, wide, "◎ manager")
	for _, p := range []struct{ text, sgr string }{
		{"◎ manager", ticketYellow},
		{"  pane w8:p1 ", ""},
		{"O3 frozen behind a timer", yellow},
		{" · notice only", dim},
	} {
		if !hasPart(seat.parts, p.text, p.sgr) {
			t.Errorf("wide seat row has no %q (%q): %q", p.text, p.sgr, plainText(seat.parts))
		}
	}

	ready := needsRowWith(t, wide, "◆ T-567")
	for _, p := range []struct{ text, sgr string }{
		{"◆ T-567", ticketYellow},
		{"  ready to apply", ""},
		{", verified b93adaf", ""},
		{" · waits: an apply runs (T-562) · then ", dim},
		{"anjir2 continue T-567", ticketCyan},
	} {
		if !hasPart(ready.parts, p.text, p.sgr) {
			t.Errorf("wide ready row has no %q (%q): %q", p.text, p.sgr, plainText(ready.parts))
		}
	}

	task60 := needsRowWith(t, narrow, "◎ T-570")
	for _, p := range []struct{ text, sgr string }{
		{"◎ T-570", ticketYellow},
		{" writer pane ", ""},
		{"O2 cycling screen", yellow},
	} {
		if !hasPart(task60.parts, p.text, p.sgr) {
			t.Errorf("narrow task row has no %q (%q): %q", p.text, p.sgr, plainText(task60.parts))
		}
	}
	interrupt60 := needsRowWith(t, narrow, "flow interrupted it once")
	if !hasPart(interrupt60.parts, headsUpGutter+"flow interrupted it once; a 2nd time stops it", dim) {
		t.Errorf("narrow interrupt row is not a dim gutter row: %q", plainText(interrupt60.parts))
	}

	seat60 := needsRowWith(t, narrow, "◎ manager")
	for _, p := range []struct{ text, sgr string }{
		{"◎ manager", ticketYellow},
		{" pane ", ""},
		{"O3 frozen behind a timer", yellow},
		{" · notice only", dim},
	} {
		if !hasPart(seat60.parts, p.text, p.sgr) {
			t.Errorf("narrow seat row has no %q (%q): %q", p.text, p.sgr, plainText(seat60.parts))
		}
	}

	ready60 := needsRowWith(t, narrow, "◆ T-567")
	for _, p := range []struct{ text, sgr string }{
		{"◆ T-567", ticketYellow},
		{" ready to apply", ""},
		{" · an apply runs (T-562)", dim},
	} {
		if !hasPart(ready60.parts, p.text, p.sgr) {
			t.Errorf("narrow ready row has no %q (%q): %q", p.text, p.sgr, plainText(ready60.parts))
		}
	}
	then60 := needsRowWith(t, narrow, "anjir2 continue T-567")
	if !hasPart(then60.parts, headsUpGutter+"then ", dim) {
		t.Errorf("narrow continue row has no dim gutter: %q", plainText(then60.parts))
	}
	if !hasPart(then60.parts, "anjir2 continue T-567", ticketCyan) {
		t.Errorf("narrow continue row command is not ticketCyan: %q", plainText(then60.parts))
	}
}

// TestHeadsUpHeldRows: a held task shows held in place of ready to apply, no
// waits for a clean checkout, and the continue command at both widths; the
// apply-ready row keeps its wording.
func TestHeadsUpHeldRows(t *testing.T) {
	held := board.Item{
		ID: "T-567", Title: "a held task", Status: "ready",
		ReadyLine: "ready: held b93adaf, continue lands it as a squash commit",
		Line:      board.Line{Kind: "report", Text: "later note"},
	}
	s := board.Snapshot{Groups: []board.Group{{Name: board.GroupReady, Items: []board.Item{held}}}}
	want110 := []string{"◆ T-567  held, verified b93adaf · then anjir2 continue T-567"}
	want60 := []string{"◆ T-567 held", headsUpGutter + "then anjir2 continue T-567"}

	check := func(name string, snap board.Snapshot) {
		t.Helper()
		if got := headsUpRowsText(t, snap, 110); !slices.Equal(got, want110) {
			t.Errorf("%s wide held row = %q, want %q", name, got, want110)
		}
		if got := headsUpRowsText(t, snap, 60); !slices.Equal(got, want60) {
			t.Errorf("%s narrow held rows = %q, want %q", name, got, want60)
		}
		for _, rows := range [][]string{headsUpRowsText(t, snap, 110), headsUpRowsText(t, snap, 60)} {
			for _, r := range rows {
				for _, bad := range []string{"ready to apply", "waits", "clean checkout"} {
					if strings.Contains(r, bad) {
						t.Errorf("%s held heads-up row %q must not contain %q", name, r, bad)
					}
				}
			}
		}
	}
	check("free lock", s)
	locked := s
	locked.ApplyLock = "T-562"
	check("apply lock held", locked)

	apply := board.Item{
		ID: "T-567", Status: "ready",
		ReadyLine: "ready: verified b93adaf, waits for a clean checkout",
		Line:      board.Line{Kind: "merge", Text: "ready: verified b93adaf, waits for a clean checkout"},
	}
	sa := board.Snapshot{Groups: []board.Group{{Name: board.GroupReady, Items: []board.Item{apply}}}}
	wantApply110 := []string{"◆ T-567  ready to apply, verified b93adaf · waits: a clean checkout · then anjir2 continue T-567"}
	if got := headsUpRowsText(t, sa, 110); !slices.Equal(got, wantApply110) {
		t.Errorf("apply wide row = %q, want %q", got, wantApply110)
	}
}
