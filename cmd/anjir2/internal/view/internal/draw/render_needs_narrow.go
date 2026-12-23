package draw

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The needs-you box's narrow forms: below wideWidth the head keeps the id and
// the right group only, and a task's title moves to a row of its own. These are
// the D-628 mockup's Narrow and BusyNarrow boxes; their goldens live in
// render_needs_narrow_test.go, and the wide forms stay in render_needs_box.go.

// narrowNeedsDecisionRows is one open decision at a narrow width: the head with
// its age at the inner end, the question under it, and the answer command.
func narrowNeedsDecisionRows(line string, asked time.Time, width int, now time.Time) []row {
	id := needsDecisionID(line)
	question := strings.TrimSpace(strings.TrimPrefix(sanitize(line), id))
	var age []part
	if a := needsAge(asked, now); a != "" {
		age = []part{{a, dim}}
	}
	rows := []row{narrowNeedsHead([]part{
		{"? " + id, ticketRed},
		{"  decision", bold},
	}, age, width)}
	for _, chunk := range wrapWhole(question, narrowNeedsQuestionRoom(width)) {
		rows = append(rows, boxRow([]part{{"  ", ""}, {chunk, ""}}, width, red))
	}
	return append(rows, boxRow([]part{
		{"  ", ""},
		{`anjir2 decision answer ` + id + ` "…" --by user`, ticketCyan},
	}, width, red))
}

// narrowNeedsTaskRows is one task that waits for the user at a narrow width: the
// head with the red phrase, the title row, why it waits, its cause when the form
// has a cause row, and the command that moves it on.
func narrowNeedsTaskRows(it board.Item, width int, now time.Time) []row {
	glyph, sgr := rowGlyph(it)
	stage := needsStage(it)
	right, form := needsTaskForm(it, stage, now)
	rows := []row{
		narrowNeedsHead([]part{{glyph + " " + sanitize(it.ID), sgr}}, right[:1], width),
		narrowNeedsTitleRow(it, form, width, now),
	}
	rows = append(rows, needsWhyRows(it.Stop.Why, width)...)
	rows = append(rows, needsBriefRows(it.BriefRounds, width)...)
	switch form {
	case needsFormUser:
		rows = append(rows, narrowNeedsCauseRow(it.Stop, width))
		rows = append(rows, narrowNeedsNextRows(it, stage, width)...)
	case needsFormFlow:
		rows = append(rows, narrowNeedsNextRows(it, stage, width)...)
	case needsFormApply:
		rows = append(rows, narrowNeedsApplyNextRow(it, width))
	}
	return rows
}

// narrowNeedsHead is an item's head row: the lead parts, blanks, and the right
// group at the inner end of the box.
func narrowNeedsHead(lead, right []part, width int) row {
	inner := max(width-4, 0)
	pad := max(inner-partsWidth(lead)-partsWidth(right), 0)
	parts := make([]part, 0, len(lead)+len(right)+1)
	parts = append(parts, lead...)
	parts = append(parts, part{strings.Repeat(" ", pad), ""})
	parts = append(parts, right...)
	return boxRow(parts, width, red)
}

// narrowNeedsTitleRow is a task's title row: the title and the form's one dim
// detail, the title cut so the row fits the box's inner width.
func narrowNeedsTitleRow(it board.Item, form needsForm, width int, now time.Time) row {
	detail := narrowNeedsTitleDetail(it, form, now)
	room := max(width-4-2-partsWidth(detail), 0)
	parts := []part{
		{"  ", ""},
		{cutCellsEll(sanitize(it.Title), room), bold},
	}
	parts = append(parts, detail...)
	return boxRow(parts, width, red)
}

// narrowNeedsTitleDetail is the dim part of a task's title row: the stop's
// total, and for a flow stop its cause first. A piece with no value is left out,
// and the apply form has no detail.
func narrowNeedsTitleDetail(it board.Item, form needsForm, now time.Time) []part {
	total := totalCell(it, now)
	cause := sanitize(it.Stop.Cause)
	var text string
	switch form {
	case needsFormUser, needsFormAPI:
		if total != "" {
			text = " · " + total
		}
	case needsFormFlow:
		if cause != "" {
			text = " · " + cause
		}
		if total != "" {
			text += " · " + total
		}
	}
	if text == "" {
		return nil
	}
	return []part{{text, dim}}
}

// narrowNeedsCauseRow is the cause row of the user form: the cause the flow
// recorded and the kept worktree. The wide form's gloss and tip have no narrow
// row.
func narrowNeedsCauseRow(st board.Stop, width int) row {
	cause := sanitize(st.Cause)
	if cause == "" || cause == "unset" {
		cause = "not set"
	}
	parts := []part{{"  cause ", dim}, {cause, yellow}}
	if st.WorktreeKept {
		parts = append(parts, part{" · worktree kept", dim})
	}
	return boxRow(parts, width, red)
}

// narrowNeedsNextRows is the next block of a stop: the continue command with the
// stage it picks up, and the close command under it. The close command is padded
// to the continue command's width, so the two phrases line up.
func narrowNeedsNextRows(it board.Item, stage string, width int) []row {
	id := sanitize(it.ID)
	cont := "anjir2 continue " + id
	closing := "anjir2 close " + id
	at := ""
	if stage != "" {
		at = "  at " + stage
	}
	pad := strings.Repeat(" ", max(Cells(cont)-Cells(closing), 0))
	return []row{
		boxRow([]part{
			{"  next  ", dim},
			{cont, ticketCyan},
			{at, dim},
		}, width, red),
		boxRow([]part{
			{needsGutter, ""},
			{closing, ticketCyan},
			{pad + "  ends it", dim},
		}, width, red),
	}
}

// narrowNeedsApplyNextRow is the next row of a refused or broken apply: the show
// command and what to do with it, in one row.
func narrowNeedsApplyNextRow(it board.Item, width int) row {
	return boxRow([]part{
		{"  next  ", dim},
		{"anjir2 show " + sanitize(it.ID), ticketCyan},
		{" then continue/close", dim},
	}, width, red)
}

// narrowNeedsQuestionRoom is the width a wrapped question has in a narrow box of
// width cells: the inner width less its two-blank indent.
func narrowNeedsQuestionRoom(width int) int {
	return max(width-4-2, 1)
}
