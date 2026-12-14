package draw

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/board"
)

// seatsMinWidth is the narrowest box this file draws: boxRow's two border
// pieces take 4 cells, so a box narrower than that has no content row.
const seatsMinWidth = 4

// seatsModelMin is the narrowest model column a seats box narrower than its
// natural width cuts to: eleven cells of the model cell and one blank.
const seatsModelMin = 12

// seatCyan is the colour of a member's task in the seats box: #6ccaf0 as plain
// cyan, not bold; the box's ticketCyan is bold and is not used here.
const seatCyan = "\x1b[36m"

// seatsBox is the seats box of a frame: one row per team member, with the
// member's glyph, seat, model and state. It returns nil when the team is empty
// or the box is too narrow to draw a content row.
func seatsBox(s board.Snapshot, width int, titled, wide bool) []row {
	if len(s.Team) == 0 || width < seatsMinWidth {
		return nil
	}
	S, M := seatsColumns(s, wide)
	return seatsBoxRows(s, width, titled, wide, S, M)
}

// seatsBoxGiving is the wide seats box at a width under its natural one,
// reached only when sideSections gives the cells to the providers box: the
// model column alone shrinks, down to seatsModelMin, so seat names and states
// stay whole.
func seatsBoxGiving(s board.Snapshot, width int, titled bool) []row {
	if len(s.Team) == 0 || width < seatsMinWidth {
		return nil
	}
	S, M := seatsColumns(s, true)
	M = max(M-max(0, seatsWidth(s)-width), seatsModelMin)
	return seatsBoxRows(s, width, titled, true, S, M)
}

// seatsBoxRows draws the seats box with the given seat and model columns.
func seatsBoxRows(s board.Snapshot, width int, titled, wide bool, S, M int) []row {

	title := []part{{"seats", bold}}
	if titled {
		title = append(title, part{" · who works", dim})
	}

	rows := []row{boxTop(title, width, dim)}
	for _, m := range s.Team {
		content := seatsMemberParts(s, m, S, M, wide)
		rows = append(rows, boxRow(content, width, dim))
	}
	rows = append(rows, boxBottom(width, dim))

	for i := range rows {
		rows[i].drop = dropNone
		rows[i].id = ""
		rows[i].title = false
		rows[i].full = false
	}
	return rows
}

// seatsWidth is the natural width of the seats box in its wide form: 4 plus
// the widest wide-form content row in cells. It is 0 when the team is empty.
func seatsWidth(s board.Snapshot) int {
	if len(s.Team) == 0 {
		return 0
	}
	S, M := seatsColumns(s, true)
	maxW := 0
	for _, m := range s.Team {
		w := seatsContentWidth(s, m, S, M)
		if w > maxW {
			maxW = w
		}
	}
	return 4 + maxW
}

// seatsFloor is the narrowest width the wide seats box takes with every row
// whole but its model cell: its natural width less what the model column can
// give down to seatsModelMin. It is 0 when the team is empty.
func seatsFloor(s board.Snapshot) int {
	if len(s.Team) == 0 {
		return 0
	}
	_, M := seatsColumns(s, true)
	return seatsWidth(s) - max(0, M-seatsModelMin)
}

// seatsColumns measures the seat and model columns for the given form. The
// wide form keeps S=15 and M=20 when every seat fits in 13 cells and every wide
// model cell in 19 cells; otherwise it tightens each to its longest value plus
// one. The narrow form tightens the seat column to its longest value plus one
// and fixes the model column at 20.
func seatsColumns(s board.Snapshot, wide bool) (S, M int) {
	if wide {
		allSmall := true
		longestSeat := 0
		longestModel := 0
		for _, m := range s.Team {
			seat := sanitize(m.Seat)
			if w := Cells(seat); w > 13 {
				allSmall = false
			}
			if w := Cells(seat); w > longestSeat {
				longestSeat = w
			}
			cell := wideModelCell(m)
			if w := Cells(cell); w > 19 {
				allSmall = false
			}
			if w := Cells(cell); w > longestModel {
				longestModel = w
			}
		}
		if allSmall {
			S = 15
			M = 20
		} else {
			S = longestSeat + 1
			M = longestModel + 1
		}
	} else {
		longestSeat := 0
		for _, m := range s.Team {
			seat := sanitize(m.Seat)
			if w := Cells(seat); w > longestSeat {
				longestSeat = w
			}
		}
		S = longestSeat + 1
		M = 20
	}
	return S, M
}

// wideModelCell is the model cell of a member in the wide form: the agent
// prefix is stripped from the model, then agent and model are joined by one
// blank, each left out when empty; "–" when the cell would be empty.
func wideModelCell(m board.Member) string {
	model := sanitize(m.Model)
	agent := sanitize(m.Agent)
	if agent != "" && strings.HasPrefix(model, agent+"-") {
		model = model[len(agent)+1:]
	}
	var parts []string
	if agent != "" {
		parts = append(parts, agent)
	}
	if model != "" {
		parts = append(parts, model)
	}
	cell := strings.Join(parts, " ")
	if cell == "" {
		cell = "–"
	}
	return cell
}

// narrowModelCell is the model cell of a member in the narrow form: the model
// without the agent prefix, else the agent, "–" when empty, cut to 19 cells.
func narrowModelCell(m board.Member) string {
	model := sanitize(m.Model)
	agent := sanitize(m.Agent)
	if agent != "" && strings.HasPrefix(model, agent+"-") {
		model = model[len(agent)+1:]
	}
	cell := model
	if cell == "" {
		cell = agent
	}
	if cell == "" {
		cell = "–"
	}
	return cutCellsEll(cell, 19)
}

// seatsMemberParts builds the content parts of one member's row.
func seatsMemberParts(s board.Snapshot, m board.Member, S, M int, wide bool) []part {
	mark, sgr := stateMark(memberState(m))

	seat := sanitize(m.Seat)
	seatPadded := padCells(seat, S)

	var modelCell string
	if wide {
		modelCell = wideModelCell(m)
		if Cells(modelCell) > M-1 {
			modelCell = cutCellsEll(modelCell, M-1)
		}
	} else {
		modelCell = narrowModelCell(m)
	}
	modelSgr := ticketSeat
	if modelCell == "–" {
		modelSgr = dim
	}
	modelPadded := padCells(modelCell, M)

	parts := []part{
		{mark + " ", sgr},
		{seatPadded, ""},
		{modelPadded, modelSgr},
	}
	parts = append(parts, seatsStateParts(s, m, wide)...)
	return parts
}

func seatsStateParts(s board.Snapshot, m board.Member, wide bool) []part {
	var parts []part

	if wide {
		if m.Task != "" {
			parts = append(parts, part{m.Task, seatCyan})
			if stage := seatStage(s, m.Task); stage != "" {
				parts = append(parts, part{" " + stage, seatCyan})
			}
		} else {
			ms := memberState(m)
			_, markSgr := stateMark(ms)
			parts = append(parts, part{ms, markSgr})
		}

		if so, ok := seatOddFor(s, m.Seat); ok {
			what := sanitize(so.What)
			words := strings.Fields(what)
			if len(words) > 0 {
				parts = append(parts, part{" ◎ " + words[0], yellow})
			} else {
				parts = append(parts, part{" ◎", yellow})
			}
		}
	} else {
		if m.Task != "" {
			parts = append(parts, part{m.Task, seatCyan})
		} else if so, ok := seatOddFor(s, m.Seat); ok {
			what := sanitize(so.What)
			words := strings.Fields(what)
			if len(words) > 0 {
				parts = append(parts, part{"◎ " + words[0], yellow})
			} else {
				parts = append(parts, part{"◎", yellow})
			}
		} else {
			ms := memberState(m)
			_, markSgr := stateMark(ms)
			parts = append(parts, part{ms, markSgr})
		}
	}
	if m.Unmeasured != "" {
		parts = append(parts, part{" refresh: unmeasured", yellow})
	}

	return parts
}

// seatsContentWidth measures the cell width of one member's content row in the
// wide form (with the given column widths).
func seatsContentWidth(s board.Snapshot, m board.Member, S, M int) int {
	parts := seatsMemberParts(s, m, S, M, true)
	n := 0
	for _, p := range parts {
		n += Cells(sanitize(p.text))
	}
	return n
}

// seatStage finds the stage name for a task: the first active stage of the
// first item whose id equals the task id, or "brief" when the brief round is
// active, else empty.
func seatStage(s board.Snapshot, taskID string) string {
	for _, g := range s.Groups {
		for _, it := range g.Items {
			if it.ID != taskID {
				continue
			}
			for _, st := range it.Stages {
				if st.State == board.StateActive {
					return st.Name
				}
			}
			if it.Brief.State == board.StateActive {
				return "brief"
			}
			return ""
		}
	}
	return ""
}

// seatOddFor returns the first seat-odd row whose seat matches.
func seatOddFor(s board.Snapshot, seat string) (board.SeatOdd, bool) {
	for _, so := range s.SeatOdd {
		if so.Seat == seat {
			return so, true
		}
	}
	return board.SeatOdd{}, false
}
