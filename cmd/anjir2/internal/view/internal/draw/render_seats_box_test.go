package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The seats box goldens come from the D-628 mockup's frames, through the
// extractor command of the BL5 brief (run 2026-11-26):
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I -c "
//	import subprocess
//	R=lambda f:[l[4:-1] for l in subprocess.run(['python3','-I','../rows.py',f+'.dc.html'],capture_output=True,text=True).stdout.splitlines()]
//	top=lambda t,w:'╭─ '+t+' '+'─'*(w-5-len(t))+'╮'
//	box=lambda c,w:'│ '+c.ljust(w-4)+' │'
//	bot=lambda w:'╰'+'─'*(w-2)+'╯'
//	inner=lambda r:r[2:-2]
//	M,B,N,BN,I=R('Main'),R('Busy'),R('Narrow'),R('BusyNarrow'),R('Idle')
//	L=lambda rows:[r[:54] for r in rows]
//	Rt=lambda rows,a:[r[a:] for r in rows]
//	sol='blocked since 11-21 21:22'
//	q=lambda s:s.replace('no quota · back 11-25 10:33*',sol).replace('out of quota · back 11-25 10:33*',sol)
//	mainSeats=L(M[22:28])
//	idleSeats=L(I[9:15])
//	bs=[r[:70] for r in B[42:48]]
//	busySeats=[top('seats',66)]+[box(inner(r).replace(' 5m*','    ')[:62],66) for r in bs[1:-1]]+[bot(66)]
//	narrowSeats=[N[28]]+[box(inner(r)[:16]+inner(r)[16:33].rstrip().ljust(20)+inner(r)[33:].rstrip(),60) for r in N[29:33]]+[N[33]]
//	busyNarrowSeats=[BN[55]]+[box(inner(r).replace('◎ frozen*','◎ frozen').rstrip(),60) for r in BN[56:60]]+[BN[60]]
//	for k,G in (('mainSeatsGolden',mainSeats),('idleSeatsGolden',idleSeats),('busySeatsGolden',busySeats),('narrowSeatsGolden',narrowSeats),('busyNarrowSeatsGolden',busyNarrowSeats)):
//	 print(k);[print('    '+repr(x)) for x in G]
//	"
//
// Output (every row exactly the box width: 54, 54, 66, 60, 60 cells):
var (
	mainSeatsGolden = []string{
		`╭─ seats · who works ────────────────────────────────╮`,
		`│ ● manager        claude opus-5-5     working       │`,
		`│ ○ architect      claude opus-5-5     idle          │`,
		`│ ● code-reviewer  pi kenari/glm-5-3   T-572 review  │`,
		`│ ○ code-writer    –                   idle          │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	idleSeatsGolden = []string{
		`╭─ seats · who works ────────────────────────────────╮`,
		`│ ● manager        claude opus-5-5     working       │`,
		`│ ○ architect      claude opus-5-5     idle          │`,
		`│ ○ code-reviewer  –                   idle          │`,
		`│ ○ code-writer    –                   idle          │`,
		`╰────────────────────────────────────────────────────╯`,
	}
	busySeatsGolden = []string{
		`╭─ seats ────────────────────────────────────────────────────────╮`,
		`│ ● manager       claude opus-5-5               working ◎ frozen │`,
		`│ ○ architect     claude opus-5-5               idle             │`,
		`│ ● code-reviewer pi zai/glm-5.3                T-569 review     │`,
		`│ ● code-writer   pi kenari/deepseek-v4-1-flash T-570 write      │`,
		`╰────────────────────────────────────────────────────────────────╯`,
	}
	narrowSeatsGolden = []string{
		`╭─ seats ──────────────────────────────────────────────────╮`,
		`│ ● manager       opus-5-5            working              │`,
		`│ ○ architect     opus-5-5            idle                 │`,
		`│ ● code-reviewer kenari/glm-5-3      T-572                │`,
		`│ ○ code-writer   –                   idle                 │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	busyNarrowSeatsGolden = []string{
		`╭─ seats ──────────────────────────────────────────────────╮`,
		`│ ● manager       opus-5-5            ◎ frozen             │`,
		`│ ○ architect     opus-5-5            idle                 │`,
		`│ ● code-reviewer zai/glm-5.3         T-569                │`,
		`│ ● code-writer   kenari/deepseek-v4… T-570                │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// seatsMainSnap is the Main frame's board with the team as the mockup shows it.
func seatsMainSnap() board.Snapshot {
	s := needsMainSnap()
	s.Team = []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "claude-opus-5-5", State: "working"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "claude-opus-5-5", State: "idle"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "pi", Model: "kenari/glm-5-3", Pane: "w8:p1AS", Task: "T-572", State: "working"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "", Model: "", State: "idle"},
	}
	return s
}

// seatsBusySnap is the Busy frame's board with the team as the mockup shows it.
func seatsBusySnap() board.Snapshot {
	s := headsUpBusySnap()
	s.Team = []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "claude-opus-5-5", State: "working"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "claude-opus-5-5", State: "idle"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "pi", Model: "zai/glm-5.3", Pane: "w8:p1AA", Task: "T-569", State: "working"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "pi", Model: "kenari/deepseek-v4-1-flash", Pane: "w8:p1AC", Task: "T-570", State: "working"},
	}
	return s
}

// seatsIdleSnap is the Idle frame's board with the team as the mockup shows it.
func seatsIdleSnap() board.Snapshot {
	s := idleStripSnap()
	s.Team = []board.Member{
		{Seat: "manager", Role: board.RoleManager, Agent: "claude", Model: "claude-opus-5-5", State: "working"},
		{Seat: "architect", Role: board.RoleArchitect, Agent: "claude", Model: "claude-opus-5-5", State: "idle"},
		{Seat: "code-reviewer", Role: board.RoleReviewer, Agent: "", Model: "", State: "idle"},
		{Seat: "code-writer", Role: board.RoleWriter, Agent: "", Model: "", State: "idle"},
	}
	return s
}

func TestSeatsBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		width  int
		titled bool
		wide   bool
		golden []string
	}{
		{"Main", seatsMainSnap(), 54, true, true, mainSeatsGolden},
		{"Idle", seatsIdleSnap(), 54, true, true, idleSeatsGolden},
		{"Busy", seatsBusySnap(), 66, false, true, busySeatsGolden},
		{"Narrow", seatsMainSnap(), 60, false, false, narrowSeatsGolden},
		{"BusyNarrow", seatsBusySnap(), 60, false, false, busyNarrowSeatsGolden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := plainBox(seatsBox(tc.snap, tc.width, tc.titled, tc.wide))
			if len(got) != len(tc.golden) {
				t.Fatalf("box has %d rows, want %d:\n%s", len(got), len(tc.golden), strings.Join(got, "\n"))
			}
			if !slices.Equal(got, tc.golden) {
				t.Errorf("box rows differ\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
			}
		})
	}
}

func TestSeatsWidth(t *testing.T) {
	cases := []struct {
		name string
		snap board.Snapshot
		want int
	}{
		{"Main", seatsMainSnap(), 53},
		{"Idle", seatsIdleSnap(), 48},
		{"Busy", seatsBusySnap(), 66},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := seatsWidth(tc.snap); got != tc.want {
				t.Errorf("seatsWidth = %d, want %d", got, tc.want)
			}
		})
	}

	// The wide form keeps S=15/M=20 while a 14-cell seat or 20-cell model cell
	// forces the tight columns (longest+1).
	longSeat := seatsMainSnap()
	longSeat.Team[0].Seat = "manager1234567" // 14 cells
	if got := seatsWidth(longSeat); got != 51 {
		t.Errorf("14-cell seat: seatsWidth = %d, want 51", got)
	}

	longModel := seatsMainSnap()
	longModel.Team[0].Agent = "p"
	longModel.Team[0].Model = "p-abcdefghijklmnopqr" // wide cell "p " + 18 = 20
	if got := seatsWidth(longModel); got != 53 {
		t.Errorf("20-cell model: seatsWidth = %d, want 53", got)
	}

	// Empty team gives 0
	if got := seatsWidth(board.Snapshot{}); got != 0 {
		t.Errorf("empty team: seatsWidth = %d, want 0", got)
	}
}

func TestSeatModelCell(t *testing.T) {
	cases := []struct {
		name    string
		agent   string
		model   string
		wide    bool
		want    string
		wantDim bool // true if the cell should be dim (i.e., "–")
	}{
		{"claude prefix stripped, narrow", "claude", "claude-opus-5-5", false, "opus-5-5", false},
		{"claude prefix stripped, wide", "claude", "claude-opus-5-5", true, "claude opus-5-5", false},
		{"claudex not stripped, narrow", "claude", "claudex-1", false, "claudex-1", false},
		{"claudex not stripped, wide", "claude", "claudex-1", true, "claude claudex-1", false},
		{"agent only, narrow", "pi", "", false, "pi", false},
		{"agent only, wide", "pi", "", true, "pi", false},
		{"nothing, narrow", "", "", false, "–", true},
		{"nothing, wide", "", "", true, "–", true},
		{"narrow cut at 19", "", "abcdefghijklmnopqrstuvwxyz", false, "abcdefghijklmnopqr…", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := board.Member{Agent: tc.agent, Model: tc.model}
			cell := narrowModelCell(m)
			if tc.wide {
				cell = wideModelCell(m)
			}
			if cell != tc.want {
				t.Errorf("model cell = %q, want %q", cell, tc.want)
			}
			isDim := cell == "–"
			if isDim != tc.wantDim {
				t.Errorf("dim flag: got %v, want %v", isDim, tc.wantDim)
			}
		})
	}
}

func TestSeatStateCell(t *testing.T) {
	// Main snap for T-572 with active review stage
	main := seatsMainSnap()
	// Busy snap for T-569/T-570
	busy := seatsBusySnap()
	// A snap with T-572's stages removed, so no active stage
	noStage := seatsMainSnap()
	for gi := range noStage.Groups {
		for i := range noStage.Groups[gi].Items {
			if noStage.Groups[gi].Items[i].ID == "T-572" {
				noStage.Groups[gi].Items[i].Stages = nil
			}
		}
	}
	// Create a snap with no stages and an active brief
	briefActive := seatsMainSnap()
	for gi := range briefActive.Groups {
		for i := range briefActive.Groups[gi].Items {
			if briefActive.Groups[gi].Items[i].ID == "T-572" {
				briefActive.Groups[gi].Items[i].Stages = nil
				briefActive.Groups[gi].Items[i].Brief = board.Stage{Name: "brief", State: board.StateActive, Start: time.Now().Add(-time.Hour)}
			}
		}
	}
	// Create a snap with task id not in any group
	noGroup := seatsMainSnap()
	noGroup.Team[2].Task = "T-9"
	// A busy board whose tasked member also has a seat odd row, so the narrow
	// form must prefer the task over the odd mark.
	taskOdd := seatsBusySnap()
	taskOdd.SeatOdd = append(taskOdd.SeatOdd, board.SeatOdd{Seat: "code-reviewer", Pane: "w8:p1AA", Kind: "O2", What: "cycling screen"})

	cases := []struct {
		name      string
		snap      board.Snapshot
		seat      string
		wide      bool
		wantParts []string // concatenated state parts
		wantGlyph string   // member glyph and its style; empty to skip
		wantSGR   string
	}{
		{"task with active stage, wide", main, "code-reviewer", true, []string{"T-572", " review"}, "", ""},
		{"task no active stage, no active brief, wide", noStage, "code-reviewer", true, []string{"T-572"}, "", ""},
		{"task with active brief, wide", briefActive, "code-reviewer", true, []string{"T-572", " brief"}, "", ""},
		{"task id not in any group, wide", noGroup, "code-reviewer", true, []string{"T-9"}, "", ""},
		{"seat odd wide: working + ◎ frozen", busy, "manager", true, []string{"working", " ◎ frozen"}, "", ""},
		{"seat odd narrow: ◎ frozen replaces state", busy, "manager", false, []string{"◎ frozen"}, "", ""},
		{"task narrow: task only even with seat odd", taskOdd, "code-reviewer", false, []string{"T-569"}, "", ""},
		{"gone state, wide", func() board.Snapshot {
			s := seatsMainSnap()
			s.Team[0].State = "gone"
			return s
		}(), "manager", true, []string{"gone"}, "✗ ", red},
		{"empty state -> unknown, wide", func() board.Snapshot {
			s := seatsMainSnap()
			s.Team[0].State = ""
			return s
		}(), "manager", true, []string{"unknown"}, "? ", yellow},
		{"api error and bg not drawn, wide", func() board.Snapshot {
			s := seatsMainSnap()
			s.Team[0].APIError = "1308"
			s.Team[1].State = "waiting (bg)"
			s.Team[1].Background = "some job"
			return s
		}(), "manager", true, []string{"working"}, "", ""}, // no " api error:"
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m board.Member
			for _, mm := range tc.snap.Team {
				if mm.Seat == tc.seat {
					m = mm
					break
				}
			}
			if m.Seat == "" {
				t.Fatalf("seat %q not found", tc.seat)
			}
			parts := seatsStateParts(tc.snap, m, tc.wide)
			var got string
			for _, p := range parts {
				got += p.text
			}
			want := strings.Join(tc.wantParts, "")
			if got != want {
				t.Errorf("state parts = %q, want %q", got, want)
			}
			if tc.wantGlyph != "" {
				S, M := seatsColumns(tc.snap, tc.wide)
				memberParts := seatsMemberParts(tc.snap, m, S, M, tc.wide)
				if memberParts[0].text != tc.wantGlyph || memberParts[0].sgr != tc.wantSGR {
					t.Errorf("glyph = %q %q, want %q %q", memberParts[0].text, memberParts[0].sgr, tc.wantGlyph, tc.wantSGR)
				}
			}
		})
	}
	// A member with an API error label and one waiting (bg) with a stored job
	// draw neither " api error:" nor " (bg:" in their rows (Q14 b).
	apiSnap := seatsMainSnap()
	apiSnap.Team[0].APIError = "1308"
	apiSnap.Team[1].State = "waiting (bg)"
	apiSnap.Team[1].Background = "some job"
	for _, wide := range []bool{true, false} {
		for _, line := range plainBox(seatsBox(apiSnap, 66, false, wide)) {
			if strings.Contains(line, "api error:") || strings.Contains(line, "(bg:") {
				t.Errorf("wide=%v: row carries an api error or bg part: %q", wide, line)
			}
		}
	}
}

func TestSeatsBoxNilWithoutTeam(t *testing.T) {
	// Empty team at both forms
	for _, wide := range []bool{true, false} {
		if box := seatsBox(board.Snapshot{}, 100, false, wide); box != nil {
			t.Errorf("wide=%v: empty team should give nil", wide)
		}
	}

	// Widths 0, 2, 3 at both forms
	for _, w := range []int{0, 2, 3} {
		for _, wide := range []bool{true, false} {
			if box := seatsBox(seatsMainSnap(), w, false, wide); box != nil {
				t.Errorf("width=%d wide=%v: should give nil", w, wide)
			}
		}
	}
}

func TestSeatsBoxWidths(t *testing.T) {
	widths := []int{4, 5, 6, 12, 40, 54, 60, 66, 110}
	snaps := []struct {
		name string
		snap board.Snapshot
	}{
		{"Main", seatsMainSnap()},
		{"Idle", seatsIdleSnap()},
		{"Busy", seatsBusySnap()},
		{"emoji and CJK", board.Snapshot{
			Team: []board.Member{
				{Seat: "manager", Role: board.RoleManager, Agent: "pi", Model: "📦model", State: "working"},
				{Seat: "架构师", Role: board.RoleArchitect, Agent: "pi", Model: "model", State: "idle"},
			},
		}},
	}
	for _, w := range widths {
		for _, tc := range snaps {
			for _, wide := range []bool{true, false} {
				box := seatsBox(tc.snap, w, false, wide)
				if box == nil {
					if w >= seatsMinWidth {
						t.Errorf("%s: width=%d wide=%v: box is nil, want rows", tc.name, w, wide)
					}
					continue
				}
				for i, r := range box {
					line := plainText(r.parts)
					if got := Cells(line); got != w {
						t.Errorf("%s: width=%d wide=%v: row %d is %d cells: %q", tc.name, w, wide, i, got, line)
					}
				}
			}
		}
	}
}

func TestSeatsBoxColor(t *testing.T) {
	// Main at 54 titled wide
	s := seatsMainSnap()
	box := seatsBox(s, 54, true, true)
	if box == nil {
		t.Fatal("box is nil")
	}

	for _, r := range box {
		if r.parts[0].sgr != dim || r.parts[len(r.parts)-1].sgr != dim {
			t.Errorf("border of %q is not dim: %q %q", plainText(r.parts), r.parts[0].sgr, r.parts[len(r.parts)-1].sgr)
		}
	}

	title := box[0]
	if !hasPart(title.parts, "seats", bold) {
		t.Errorf("title lacks bold 'seats': %q", plainText(title.parts))
	}
	if !hasPart(title.parts, " · who works", dim) {
		t.Errorf("title lacks dim ' · who works': %q", plainText(title.parts))
	}

	hasPartContains := func(parts []part, text, sgr string) bool {
		for _, p := range parts {
			if strings.Contains(p.text, text) && p.sgr == sgr {
				return true
			}
		}
		return false
	}

	// The manager has no task, so its state word keeps the stateMark colour.
	managerRow := needsRowWith(t, box, "manager")
	if !hasPartContains(managerRow.parts, "● ", green) {
		t.Errorf("manager glyph not green: %q", plainText(managerRow.parts))
	}
	if !hasPartContains(managerRow.parts, "manager", "") {
		t.Errorf("manager seat missing: %q", plainText(managerRow.parts))
	}
	if !hasPartContains(managerRow.parts, "claude opus-5-5", ticketSeat) {
		t.Errorf("manager model not ticketSeat: %q", plainText(managerRow.parts))
	}
	if !hasPartContains(managerRow.parts, "working", green) {
		t.Errorf("manager state not green: %q", plainText(managerRow.parts))
	}

	archRow := needsRowWith(t, box, "architect")
	if !hasPartContains(archRow.parts, "○ ", dim) {
		t.Errorf("architect glyph not dim: %q", plainText(archRow.parts))
	}
	if !hasPartContains(archRow.parts, "idle", dim) {
		t.Errorf("architect state not dim: %q", plainText(archRow.parts))
	}

	// A task and its stage are separate parts, both seatCyan.
	crRow := needsRowWith(t, box, "code-reviewer")
	if !hasPartContains(crRow.parts, "T-572", seatCyan) {
		t.Errorf("code-reviewer task not seatCyan: %q", plainText(crRow.parts))
	}
	if !hasPartContains(crRow.parts, " review", seatCyan) {
		t.Errorf("code-reviewer stage not seatCyan: %q", plainText(crRow.parts))
	}

	cwRow := needsRowWith(t, box, "code-writer")
	if !hasPartContains(cwRow.parts, "–", dim) {
		t.Errorf("code-writer model not dim: %q", plainText(cwRow.parts))
	}

	busy := seatsBusySnap()
	busyBox := seatsBox(busy, 66, false, true)
	if busyBox == nil {
		t.Fatal("busy box is nil")
	}
	managerRow = needsRowWith(t, busyBox, "manager")
	if !hasPartContains(managerRow.parts, " ◎ frozen", yellow) {
		t.Errorf("busy manager ◎ frozen not yellow: %q", plainText(managerRow.parts))
	}

	got := plainBox(box)
	if !slices.Equal(got, mainSeatsGolden) {
		t.Errorf("plain rows differ from golden:\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(mainSeatsGolden, "\n"))
	}
}
