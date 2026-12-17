package draw

import (
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The heads-up box is the approved frame's yellow box: what needs watching while
// nothing needs the user. It lists the odd marks the loop watchdog saw in run
// panes and in seat panes, and the ready tasks with what each waits for.
// RenderView draws it in every frame right under the needs-you box and above the
// tickets box or the ticket card box, so every row here is a pure function of the
// snapshot and the width.
//
// A row keeps the mark's own words from the ledger, never a summary. The forms
// are the mockup's (D-628 Busy and BusyNarrow, BL4 "Mockup rows"); BL4b2 and BL4e
// add nothing to them.

// headsUpGutter is the blank column the narrow interrupt and continue rows
// indent to: eight cells, past the id of the row above.
const headsUpGutter = "        "

// headsUpBox draws the heads-up box of a frame of width cells: a yellow box with
// one row per odd task, one per seat odd, one per unmeasured seat and one per
// ready task, and nil when there is nothing to watch. A width below wideWidth
// draws the narrow forms.
func headsUpBox(s board.Snapshot, width int) []row {
	var items [][]row
	if tasks, idle := taskItems(s); !idle {
		for _, it := range tasks {
			if it.Odd.Kind != "" {
				items = append(items, headsUpTaskRows(it, s, width))
			}
		}
	}
	for _, so := range s.SeatOdd {
		items = append(items, []row{headsUpSeatRow(so, width)})
	}
	for _, m := range s.Team {
		if m.Unmeasured != "" {
			items = append(items, []row{headsUpUnmeasuredRow(m, width)})
		}
	}
	for _, it := range headsUpReady(s) {
		items = append(items, headsUpReadyRows(it, s, width))
	}
	if len(items) == 0 {
		return nil
	}

	title := []part{{"heads-up", ticketYellow}}
	if width >= wideWidth {
		title = append(title, part{" ─ nothing to do yet, watch", yellow})
	}
	rows := []row{boxTop(title, width, yellow)}
	for _, item := range items {
		rows = append(rows, item...)
	}
	return append(rows, boxBottom(width, yellow))
}

// headsUpReady is the tasks of READY, by id: the group a frame draws last.
func headsUpReady(s board.Snapshot) []board.Item {
	var ready []board.Item
	for _, g := range s.Groups {
		if g.Name == board.GroupReady {
			ready = append(ready, g.Items...)
		}
	}
	slices.SortStableFunc(ready, func(a, b board.Item) int {
		return board.IDCmp(a.ID, b.ID)
	})
	return ready
}

// headsUpTaskRows is one task's odd mark: one row at wideWidth and above, two
// below it when the flow's guard interrupted the agent once. The role is the
// task's writer, else the seat the run names, else "run"; the pane id is left out
// of the narrow form.
func headsUpTaskRows(it board.Item, s board.Snapshot, width int) []row {
	id := sanitize(it.ID)
	role := headsUpRole(s, it)
	pane := sanitize(it.Odd.Pane)
	mark := sanitize(it.Odd.Kind) + " " + sanitize(it.Odd.What)
	const interrupt = "flow interrupted it once; a 2nd time stops it"

	if width < wideWidth {
		rows := []row{boxRow([]part{
			{"◎ " + id, ticketYellow},
			{" " + role + " pane ", ""},
			{mark, yellow},
		}, width, yellow)}
		if it.Odd.Interrupted {
			rows = append(rows, boxRow([]part{{headsUpGutter + interrupt, dim}}, width, yellow))
		}
		return rows
	}
	client := "  " + role + " pane: "
	if pane != "" {
		client = "  " + role + " pane " + pane + ": "
	}
	parts := []part{
		{"◎ " + id, ticketYellow},
		{client, ""},
		{mark, yellow},
	}
	if it.Odd.Interrupted {
		parts = append(parts, part{" · " + interrupt, dim})
	}
	return []row{boxRow(parts, width, yellow)}
}

// headsUpRole is the role of the task's mark: the team member's role when a
// member works the task, else the seat the run names, else "run".
func headsUpRole(s board.Snapshot, it board.Item) string {
	for _, m := range s.Team {
		if m.Task == it.ID && m.Role != "" {
			return sanitize(m.Role)
		}
	}
	if seat, _, _, ok := runFields(it.Run); ok {
		return sanitize(seat)
	}
	return "run"
}

// headsUpSeatRow is one seat odd row, one row at every width, with the pane id
// only at wideWidth and above.
func headsUpSeatRow(so board.SeatOdd, width int) row {
	mark := sanitize(so.Kind) + " " + sanitize(so.What)
	outcome := headsUpOutcome(so.Outcome)
	if width < wideWidth {
		parts := []part{
			{"◎ " + sanitize(so.Seat), ticketYellow},
			{" pane ", ""},
			{mark, yellow},
		}
		if outcome != "" {
			parts = append(parts, part{" · " + outcome, dim})
		}
		return boxRow(parts, width, yellow)
	}
	pane := "  "
	if p := sanitize(so.Pane); p != "" {
		pane = "  pane " + p + " "
	}
	parts := []part{
		{"◎ " + sanitize(so.Seat), ticketYellow},
		{pane, ""},
		{mark, yellow},
	}
	if outcome != "" {
		parts = append(parts, part{" · " + outcome, dim})
	}
	return boxRow(parts, width, yellow)
}

// headsUpUnmeasuredRow is one manager or architect whose session refresh cannot
// measure: the model and the setting that fixes it, in the words of anjir2
// status (refresher.WindowUnknownLine).
func headsUpUnmeasuredRow(m board.Member, width int) row {
	return boxRow([]part{
		{"◎ " + sanitize(m.Seat), ticketYellow},
		{"  refresh: unmeasured (model " + sanitize(m.Unmeasured) + ": window unknown; anjir2 set refresh." + sanitize(m.Role) + ".window <tokens>)", yellow},
	}, width, yellow)
}

// headsUpOutcome is what the watchdog did about a seat odd, in the row's own
// words: the kind prefix of a notice or a refusal is dropped, and a refusal that
// names the reason keeps it.
func headsUpOutcome(outcome string) string {
	outcome = sanitize(outcome)
	switch {
	case strings.HasSuffix(outcome, ": notice only"):
		return "notice only"
	case strings.HasSuffix(outcome, ": not interrupted"):
		return "not interrupted"
	}
	return outcome
}

// headsUpReadyRows is one ready task: one wide row, or two narrow ones with the
// continue command on the second. A held task shows held and goes straight to
// the continue command, with no wait for a clean checkout.
func headsUpReadyRows(it board.Item, s board.Snapshot, width int) []row {
	id := sanitize(it.ID)
	if sha, held := heldReadySHA(it); held {
		if width < wideWidth {
			return []row{
				boxRow([]part{
					{"◆ " + id, ticketYellow},
					{" held", ""},
				}, width, yellow),
				boxRow([]part{
					{headsUpGutter + "then ", dim},
					{"anjir2 continue " + id, ticketCyan},
				}, width, yellow),
			}
		}
		parts := []part{
			{"◆ " + id, ticketYellow},
			{"  held", ""},
		}
		if sha != "" {
			parts = append(parts, part{", verified " + sha, ""})
		}
		parts = append(parts,
			part{" · then ", dim},
			part{"anjir2 continue " + id, ticketCyan},
		)
		return []row{boxRow(parts, width, yellow)}
	}
	owner := headsUpLock(s, it.ID)
	if width < wideWidth {
		return []row{
			boxRow([]part{
				{"◆ " + id, ticketYellow},
				{" ready to apply", ""},
				{" · " + headsUpWaitNarrow(owner), dim},
			}, width, yellow),
			boxRow([]part{
				{headsUpGutter + "then ", dim},
				{"anjir2 continue " + id, ticketCyan},
			}, width, yellow),
		}
	}
	parts := []part{
		{"◆ " + id, ticketYellow},
		{"  ready to apply", ""},
	}
	if sha := headsUpSHA(it); sha != "" {
		parts = append(parts, part{", verified " + sha, ""})
	}
	parts = append(parts,
		part{" · waits: " + headsUpWait(owner) + " · then ", dim},
		part{"anjir2 continue " + id, ticketCyan},
	)
	return []row{boxRow(parts, width, yellow)}
}

// headsUpLock is the owner of the apply lock when another task holds it, "" when
// the lock is free or the ready task itself holds it.
func headsUpLock(s board.Snapshot, id string) string {
	if s.ApplyLock == "" || s.ApplyLock == id {
		return ""
	}
	return sanitize(s.ApplyLock)
}

// headsUpWait is what a ready task waits for, wide: the lock's holder, else a
// clean checkout in the ready line's own words.
func headsUpWait(owner string) string {
	if owner != "" {
		return "an apply runs (" + owner + ")"
	}
	return "a clean checkout"
}

// headsUpWaitNarrow is headsUpWait for the narrow row.
func headsUpWaitNarrow(owner string) string {
	if owner != "" {
		return "an apply runs (" + owner + ")"
	}
	return "waits for a clean checkout"
}

// headsUpSHA is the verified commit the ready line names, "" when it names none.
// The parse is ticketReadyRow's, copied because BL4e changes that row and this
// box keeps its own.
func headsUpSHA(it board.Item) string {
	rest, ok := strings.CutPrefix(it.Line.Text, "ready: verified ")
	if !ok {
		return ""
	}
	sha, _, _ := strings.Cut(rest, ",")
	return sanitize(sha)
}
