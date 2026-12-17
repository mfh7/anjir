package draw

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The detail rows under a task's row of the tickets box: now, last, lane, land
// and ready, in that order. ticketsBox calls them after each task row;
// RenderView reaches them once the box is wired in (BL2b4).
//
// A row with nothing to say is left out, and nothing is drawn without a board
// source (Q10).

// ticketSeat is the seat's colour: the frame's #c4a2f6 without bold, so plain
// magenta.
const ticketSeat = "\x1b[35m"

const (
	// ticketLabelCells is the width of a detail row's label column: "ready ".
	ticketLabelCells = 6
	// ticketLaneLabelCells is the most cells a provider label takes in a lane
	// row before the row says "blocked" instead (Q11).
	ticketLaneLabelCells = 8
)

// detailRows is the detail rows under a task's row: indent is the cells before
// the label (the glyph and the id columns) and inner the content width of the
// box. Each row drops as a detail row and carries the task's id, so the fit
// order gives up the lowest task's rows first.
func detailRows(s board.Snapshot, it board.Item, indent, inner int) []row {
	builders := []struct {
		label string
		row   func() ([]part, bool)
	}{
		{"next", func() ([]part, bool) { return ticketRouteRow(it) }},
		{"now", func() ([]part, bool) { return ticketNowRow(s, it) }},
		{"last", func() ([]part, bool) { return ticketLastRow(it) }},
		{"lane", func() ([]part, bool) { return ticketLaneRow(it) }},
		{"land", func() ([]part, bool) { return ticketLandRow(s, it) }},
		{"ready", func() ([]part, bool) { return ticketReadyRow(it) }},
	}
	var rows []row
	for _, b := range builders {
		text, ok := b.row()
		if !ok {
			continue
		}
		parts := []part{
			{strings.Repeat(" ", indent), ""},
			{padCells(b.label, ticketLabelCells), dim},
		}
		rows = append(rows, row{
			parts: boxRow(append(parts, text...), inner+4, dim).parts,
			drop:  dropJoinRow,
			id:    it.ID,
		})
	}
	return rows
}

// ticketRouteRow is the "next" row of a routed stop: its route, as the
// task rows' "stopped, routed" join row.
func ticketRouteRow(it board.Item) ([]part, bool) {
	if !routedStop(it) {
		return nil, false
	}
	return []part{{"stopped, routed " + sanitize(it.Route), ""}}, true
}

// ticketNowRow is the "now" row of a working task that is not applying: the
// seat that works on it, from the team member that carries the task, else from
// the task's own run. A task the watchdog marked ends the row with the mark.
func ticketNowRow(s board.Snapshot, it board.Item) ([]part, bool) {
	if landActive(it) || it.Status == "stopped" || !inGroup(s, board.GroupWorking, it.ID) {
		return nil, false
	}
	for _, m := range s.Team {
		if m.Task != it.ID {
			continue
		}
		if parts, ok := ticketMemberWho(m); ok {
			return withOddMark(parts, it), true
		}
	}
	seat, harness, model, ok := runFields(sanitize(it.Run))
	if !ok {
		return nil, false
	}
	return withOddMark([]part{{seat, ticketSeat}, {" · " + harness + " " + model, ""}}, it), true
}

// withOddMark ends a "now" row with the task's odd mark, when the watchdog saw
// one: the separator is dim and the mark yellow (Busy L34).
func withOddMark(parts []part, it board.Item) []part {
	if it.Odd.Kind == "" {
		return parts
	}
	return append(parts, part{" · ", dim}, part{oddMarkText(it), yellow})
}

// oddMarkText is the mark the wide "now" row and the card draw: "◎ <kind>",
// then the first word of the mark's text, then ", interrupted once" when the
// flow's guard wrote its note, so T-570 reads "◎ O2 cycling, interrupted once"
// (Busy L34).
func oddMarkText(it board.Item) string {
	mark := "◎ " + sanitize(it.Odd.Kind)
	if what := sanitize(it.Odd.What); what != "" {
		word, _, _ := strings.Cut(what, " ")
		mark += " " + word
	}
	if it.Odd.Interrupted {
		mark += ", interrupted once"
	}
	return mark
}

// ticketMemberWho is a team member in the "now" row's form:
// "<seat>[ <actor>] · <agent> <model>[ · <pane>]". The seat keeps the frame's
// magenta; the harness, model and pane have no colour of their own.
func ticketMemberWho(m board.Member) ([]part, bool) {
	seat := strings.TrimSpace(sanitize(m.Seat) + " " + sanitize(m.Actor))
	who := strings.TrimSpace(sanitize(m.Agent) + " " + sanitize(m.Model))
	pane := sanitize(m.Pane)
	var parts []part
	if seat != "" {
		parts = append(parts, part{seat, ticketSeat})
	}
	var rest []string
	if who != "" {
		rest = append(rest, who)
	}
	if pane != "" {
		rest = append(rest, pane)
	}
	if len(rest) > 0 {
		text := strings.Join(rest, " · ")
		if len(parts) > 0 {
			text = " · " + text
		}
		parts = append(parts, part{text, ""})
	}
	return parts, len(parts) > 0
}

// ticketLastRow is the "last" row of a stopped task: the seat whose stage the
// stop ended, and the stage it ended at. Only a stop at a stage that has a
// start says it: a stop on no lane left the review without a start, and its
// lane row says what happened instead.
func ticketLastRow(it board.Item) ([]part, bool) {
	if it.Status != "stopped" || landFailed(it) {
		return nil, false
	}
	st, ok := failedStage(it)
	if !ok || st.Start.IsZero() {
		return nil, false
	}
	seat, harness, model, ok := runFields(sanitize(it.Run))
	if !ok {
		return nil, false
	}
	return []part{
		{seat, ticketSeat},
		{" · " + harness + " " + model + " · ended by the stop", dim},
	}, true
}

// ticketLaneRow is the "lane" row: the hops of the task's newest round, oldest
// first, each lane with the reason the round left it. A hop that only records a
// stored provider block says nothing about a move, so the row leaves it out
// (Q1 (a), R1). A task that stopped on no lane ends the row with "no lane left".
func ticketLaneRow(it board.Item) ([]part, bool) {
	if len(it.Lanes) == 0 {
		return nil, false
	}
	kind := it.Lanes[len(it.Lanes)-1].Kind
	var chain []board.LaneHop
	for _, h := range ticketLaneHops(it.Lanes) {
		if h.Kind == kind {
			chain = append(chain, h)
		}
	}
	if len(chain) == 0 {
		return nil, false
	}
	noLane := stoppedOnNoLane(it)
	head := kind + " fell back: "
	if noLane {
		head = kind + ": "
	}
	parts := []part{{head, dim}}
	for i, h := range chain {
		if i > 0 {
			parts = append(parts, part{" → ", dim})
		}
		parts = append(parts,
			part{ticketLaneName(h.From), yellow},
			part{" " + ticketLaneWhy(h), dim},
		)
	}
	last := chain[len(chain)-1]
	switch {
	case noLane && last.To != "":
		// The round moved to this lane and then had nowhere to go: the lane
		// it moved to is the one that ended blocked, and the stop names no
		// other lane.
		parts = append(parts,
			part{" → ", dim},
			part{ticketLaneName(last.To), yellow},
			part{" blocked → no lane left", dim},
		)
	case last.To != "":
		parts = append(parts, part{" → ", dim}, part{ticketLaneName(last.To), green})
	case noLane:
		parts = append(parts, part{" → no lane left", dim})
	}
	return parts, true
}

// ticketLaneHops drops the hops that only record a provider block: the cleared
// line and the line of a lane that started inside its own block. Neither is a
// move to another lane, so "fell back" would be wrong for them.
func ticketLaneHops(hops []board.LaneHop) []board.LaneHop {
	var out []board.LaneHop
	for _, h := range hops {
		if strings.HasPrefix(h.Why, "block of ") ||
			strings.HasPrefix(h.Why, "started inside the provider block of ") {
			continue
		}
		out = append(out, h)
	}
	return out
}

// ticketLaneName is a lane name without its harness segment, as the frame
// writes it: "pi/zai/glm-5.3" -> "zai/glm-5.3". A hop that did not move
// writes its lane as "<lane>: <why>", so the name's trailing colon goes too.
func ticketLaneName(lane string) string {
	lane = strings.TrimSuffix(lane, ":")
	if _, rest, ok := strings.Cut(lane, "/"); ok {
		return rest
	}
	return lane
}

// ticketLaneWhy is the reason a round left a lane, in the frame's words: the
// two numbers of a cap, the provider's short label, or the hop's own text when
// the board names no cause (Q11).
func ticketLaneWhy(h board.LaneHop) string {
	switch h.Cause {
	case "cap":
		if why, ok := ticketCapWhy(h.Why); ok {
			return why
		}
	case "blocked":
		label := sanitize(h.Label)
		if label != "" && !strings.ContainsRune(label, ' ') && Cells(label) <= ticketLaneLabelCells {
			return "error " + label
		}
		return "blocked"
	case "off":
		return "off"
	case "kept":
		return "kept over cap"
	case "skipped":
		return "skipped"
	}
	return h.Why
}

// ticketCapWhy turns the product line's "816 changed lines over cap 600" into
// the frame's "816 lines over its cap 600". ok is false for a text that does
// not carry both numbers, so the row keeps the line as written.
func ticketCapWhy(why string) (string, bool) {
	const marker = " changed lines over cap "
	i := strings.LastIndex(why, marker)
	if i < 0 {
		return "", false
	}
	n, m := why[:i], why[i+len(marker):]
	if j := strings.LastIndex(n, " "); j >= 0 {
		n = n[j+1:]
	}
	if n == "" || m == "" || strings.ContainsRune(m, ' ') {
		return "", false
	}
	return n + " lines over its cap " + m, true
}

// ticketLandRow is the "land" row: the apply's own dispatch line, and for a
// refused apply the reason the flow wrote. Without an apply line there is no
// row: the board does not guess the head an apply would write onto. An apply
// that holds the repo's lock says so; a refusal holds no lock (Busy L36).
func ticketLandRow(s board.Snapshot, it board.Item) ([]part, bool) {
	apply := sanitize(it.Apply)
	if apply == "" {
		return nil, false
	}
	if landActive(it) {
		parts := []part{{apply, dim}}
		if s.ApplyLock != "" && s.ApplyLock == it.ID {
			parts = append(parts, part{" · apply lock held", dim})
		}
		return parts, true
	}
	if !landFailed(it) {
		return nil, false
	}
	why, ok := ticketRefusal(it.Line.Text)
	if !ok {
		return []part{{apply, dim}}, true
	}
	return []part{{apply + " → ", dim}, {"refused: " + why, red}}, true
}

// ticketRefusal is the reason of an "apply refused: " stop line: the conflicted
// paths, or the flow's own words after the prefix. ok is false for a stop that
// is not an apply refusal.
func ticketRefusal(line string) (string, bool) {
	text, ok := strings.CutPrefix(detailStopLine(line), "apply refused: ")
	if !ok {
		return "", false
	}
	const conflicts = "git apply found conflicts in "
	if paths, ok := strings.CutPrefix(text, conflicts); ok {
		paths, _, _ = strings.Cut(paths, "; nothing was written")
		return "conflicts in " + paths, true
	}
	return text, true
}

// ticketReadyRow is the "ready" row: the verified commit when the merge event
// names it, and the command that applies or lands it. A held task reads its
// durable ready line and says what continue lands.
func ticketReadyRow(it board.Item) ([]part, bool) {
	if it.Status != "ready" {
		return nil, false
	}
	if sha, ok := heldReadySHA(it); ok {
		return []part{
			{"verified " + sha + " · held; ", dim},
			{"anjir2 continue " + sanitize(it.ID), ticketCyan},
			{" lands it", dim},
		}, true
	}
	head := "waits for a clean checkout; "
	if rest, ok := strings.CutPrefix(it.Line.Text, "ready: verified "); ok {
		sha, _, _ := strings.Cut(rest, ",")
		head = "verified " + sanitize(sha) + " · waits for a clean checkout; "
	}
	return []part{
		{head, dim},
		{"anjir2 continue " + sanitize(it.ID), ticketCyan},
		{" applies it", dim},
	}, true
}

// heldReadySHA returns the verified commit of a held ready line and whether
// the item is held: its durable ReadyLine starts "ready: held ".
func heldReadySHA(it board.Item) (string, bool) {
	rest, ok := strings.CutPrefix(it.ReadyLine, "ready: held ")
	if !ok {
		return "", false
	}
	sha, _, _ := strings.Cut(rest, ",")
	return sanitize(sha), true
}

// detailStopLine is a stop line without the cause prefix the board puts in
// front of it.
func detailStopLine(text string) string {
	if rest, ok := strings.CutPrefix(text, "[cause not set] "); ok {
		return rest
	}
	if strings.HasPrefix(text, "[cause: ") {
		if _, rest, ok := strings.Cut(text, "] "); ok {
			return rest
		}
	}
	return text
}

// landFailed reports whether the task's land stage failed: the apply was
// refused or broke.
func landFailed(it board.Item) bool {
	for _, st := range it.Stages {
		if st.Name == "land" {
			return st.State == board.StateFailed
		}
	}
	return false
}

// failedStage is the stage a stop ended, the brief round included: the flow
// turns the stage a task stops at failed.
func failedStage(it board.Item) (board.Stage, bool) {
	for _, st := range it.Stages {
		if st.State == board.StateFailed {
			return st, true
		}
	}
	if it.Brief.State == board.StateFailed {
		return it.Brief, true
	}
	return board.Stage{}, false
}

// inGroup reports whether the board puts the task in the named group.
func inGroup(s board.Snapshot, name, id string) bool {
	for _, it := range groupItems(s, name) {
		if it.ID == id {
			return true
		}
	}
	return false
}

// runFields reads board.Item.Run, "<seat> <harness> / <model>", into its three
// fields. ok is false when the text is not in that form, so a row never draws
// half of a run.
func runFields(run string) (seat, harness, model string, ok bool) {
	left, model, ok := strings.Cut(run, " / ")
	if !ok || model == "" {
		return "", "", "", false
	}
	seat, harness, ok = strings.Cut(left, " ")
	if !ok || seat == "" || harness == "" {
		return "", "", "", false
	}
	return seat, harness, model, true
}
