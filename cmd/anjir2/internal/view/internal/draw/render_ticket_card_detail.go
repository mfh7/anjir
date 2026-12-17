package draw

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The detail rows of the narrow ticket card and the box around the cards: now,
// lane, land and ready in the card's own words, and the "tickets · <n> open"
// box that holds the cards. A task that waits for you has no detail row at all.
//
// The card's words are shorter than the wide box's: a lane is named by one
// segment, without the kind or "fell back", and its cap reads "over cap".

const (
	// cardLabelCells is the width of a detail row's label column: "land ".
	cardLabelCells = 5
	// cardCapMarker is the product line's cap text, read for its number.
	cardCapMarker = " changed lines over cap "
)

// cardDetailRows is the detail rows under a task's card, in the card's order:
// now, the mark under a drawn now row, lane, land, ready. Each row drops as a
// detail row and carries the task's id, so the fit gives up the lowest task's
// rows first.
func cardDetailRows(s board.Snapshot, it board.Item, inner int) []row {
	if routedStop(it) {
		// A routed stop shows its route under "next", as the wide row's "stopped, routed".
		content := []part{{"  ", ""}, {padCells("next", cardLabelCells), dim}, {sanitize(it.Route), ""}}
		return []row{{parts: boxRow(content, inner+4, dim).parts, drop: dropJoinRow, id: it.ID}}
	}
	if waitsForYou(it) {
		return nil
	}
	builders := []struct {
		label string
		row   func() ([]part, bool)
	}{
		{"now", func() ([]part, bool) { return cardNowRow(s, it) }},
		{"lane", func() ([]part, bool) { return cardLaneRow(it) }},
		{"land", func() ([]part, bool) { return cardLandRow(it) }},
		// The ready row has no label: its text starts under the label column.
		{"", func() ([]part, bool) { return cardReadyRow(it) }},
	}
	var rows []row
	for _, b := range builders {
		text, ok := b.row()
		if !ok {
			continue
		}
		content := []part{{"  ", ""}}
		if b.label != "" {
			content = append(content, part{padCells(b.label, cardLabelCells), dim})
		}
		content = append(content, text...)
		rows = append(rows, row{
			parts: boxRow(content, inner+4, dim).parts,
			drop:  dropJoinRow,
			id:    it.ID,
		})
		if b.label == "now" && it.Odd.Kind != "" {
			rows = append(rows, cardOddMarkRow(it, inner))
		}
	}
	return rows
}

// cardOddMarkRow is the card's mark row: the 2-blank indent and the 5-cell label
// column left empty, then the same mark the wide box draws (BusyNarrow L46).
func cardOddMarkRow(it board.Item, inner int) row {
	content := []part{
		{strings.Repeat(" ", 2+cardLabelCells), ""},
		{oddMarkText(it), yellow},
	}
	return row{
		parts: boxRow(content, inner+4, dim).parts,
		drop:  dropJoinRow,
		id:    it.ID,
	}
}

// cardNowRow is the "now" row of a working task that is not applying: the seat
// that works on it, from the first team member that carries the task, else from
// the task's own run. The card leaves the harness and the pane out.
func cardNowRow(s board.Snapshot, it board.Item) ([]part, bool) {
	if landActive(it) || !inGroup(s, board.GroupWorking, it.ID) {
		return nil, false
	}
	for _, m := range s.Team {
		if m.Task != it.ID {
			continue
		}
		// An actor alone names nobody who works: only a seat or a model makes
		// the member the task's, as the wide row reads it.
		if sanitize(m.Seat) == "" && sanitize(m.Model) == "" {
			continue
		}
		seat := strings.TrimSpace(sanitize(m.Seat) + " " + sanitize(m.Actor))
		model := sanitize(m.Model)
		var parts []part
		if seat != "" {
			parts = append(parts, part{seat, ticketSeat})
		}
		if model != "" {
			if len(parts) > 0 {
				model = " · " + model
			}
			parts = append(parts, part{model, dim})
		}
		return parts, true
	}
	seat, _, model, ok := runFields(sanitize(it.Run))
	if !ok {
		return nil, false
	}
	return []part{{seat, ticketSeat}, {" · " + model, dim}}, true
}

// cardLaneRow is the card's "lane" row: the hops of the task's newest round,
// oldest first, each lane with the reason the round left it, and the lane the
// round reached last in green. No kind word and no "fell back": the card is too
// narrow for them.
func cardLaneRow(it board.Item) ([]part, bool) {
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
	var parts []part
	for i, h := range chain {
		if i > 0 {
			parts = append(parts, part{" → ", dim})
		}
		parts = append(parts, part{cardLaneName(h.From) + " " + cardLaneWhy(h), dim})
	}
	if to := chain[len(chain)-1].To; to != "" {
		parts = append(parts, part{" → ", dim}, part{cardLaneName(to), green})
	}
	return parts, true
}

// cardLaneName is a lane as the card writes it: the harness segment and the
// trailing colon go, then everything after the first "/" of what is left, so a
// model name stays whole and a lane of two segments reads as its provider.
func cardLaneName(lane string) string {
	name := ticketLaneName(lane)
	if i := strings.Index(name, "/"); i >= 0 {
		return name[:i]
	}
	return name
}

// cardLaneWhy is the reason a round left a lane, in the card's words: the
// provider's short label alone, the cap's number, or the hop's own text when
// the board names no cause.
func cardLaneWhy(h board.LaneHop) string {
	switch h.Cause {
	case "cap":
		if i := strings.LastIndex(h.Why, cardCapMarker); i >= 0 {
			if m := h.Why[i+len(cardCapMarker):]; m != "" {
				return "over cap " + m
			}
		}
	case "blocked":
		label := sanitize(h.Label)
		if label != "" && !strings.ContainsRune(label, ' ') && Cells(label) <= ticketLaneLabelCells {
			return label
		}
		return "blocked"
	case "off":
		return "off"
	case "kept":
		return "kept"
	case "skipped":
		return "skipped"
	}
	return h.Why
}

// cardLandRow is the card's "land" row: the apply's own line without its
// "apply: " prefix. An apply that failed has no row, and it waits for you
// anyway.
func cardLandRow(it board.Item) ([]part, bool) {
	if !landActive(it) {
		return nil, false
	}
	apply := sanitize(it.Apply)
	if apply == "" {
		return nil, false
	}
	if rest, ok := strings.CutPrefix(apply, "apply: "); ok {
		apply = rest
	}
	return []part{{apply, dim}}, true
}

// cardReadyRow is the card's "ready" row: the verified commit when the merge
// event names it, and no command, because the card has no room for one. A held
// task reads its durable ready line and says what continue does instead.
func cardReadyRow(it board.Item) ([]part, bool) {
	if it.Status != "ready" {
		return nil, false
	}
	if sha, ok := heldReadySHA(it); ok {
		return []part{{"verified " + sha + " · held; continue lands it", dim}}, true
	}
	text := "waits for a clean checkout"
	if rest, ok := strings.CutPrefix(it.Line.Text, "ready: verified "); ok {
		sha, _, _ := strings.Cut(rest, ",")
		text = "verified " + sanitize(sha) + " · waits for a clean checkout"
	}
	return []part{{text, dim}}, true
}

// cardsBox is the narrow ticket card box width cells wide: the title with the
// number of open tasks, then each task's card with its detail rows, and the
// bottom border. There is no blank row between cards, no header and no legend,
// in a compact and a full frame alike (Q3 a). The box sets no selection: the
// caller that wires it in does that, as frameBody did for ticketsBox.
func cardsBox(s board.Snapshot, tasks []board.Item, width int, now time.Time) []row {
	inner := max(width-4, 0)
	idCells := cardIDCells(tasks)
	title := []part{{"tickets", bold}, {fmt.Sprintf(" · %d open", len(tasks)), dim}}
	rows := []row{boxTop(title, width, dim)}
	for _, it := range tasks {
		rows = append(rows, ticketCard(it, idCells, inner, now)...)
		rows = append(rows, cardDetailRows(s, it, inner)...)
	}
	return append(rows, boxBottom(width, dim))
}
