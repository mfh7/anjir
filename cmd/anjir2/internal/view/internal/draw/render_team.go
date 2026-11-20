package draw

import (
	"strings"

	"github.com/mfh7/anjir/v2/internal/board"
)

// memberState is the member's state word, sanitized; "unknown" when empty.
func memberState(m board.Member) string {
	st := sanitize(m.State)
	if st == "" {
		return "unknown"
	}
	return st
}

// stateMark is the marker and the color of a team state. A state the board
// does not know, such as an unknown herdr status, is "?". The waiting (bg)
// state keeps the idle marker and color, so it does not look finished.
func stateMark(state string) (mark, sgr string) {
	switch state {
	case "working":
		return "●", green
	case "idle", "waiting (bg)":
		return "○", dim
	case "done":
		return "✓", green
	case "gone", "no agent":
		return "✗", red
	case "blocked":
		return "!", yellow
	}
	return "?", yellow
}

// modelNotObserved is the text of a manager or architect row with no model.
const modelNotObserved = "model not observed"

// whoParts is "<agent> / <model>" as parts. A manager or architect without a
// model shows modelNotObserved, dim, in place of the model; any other member
// without a model shows just "<agent>".
func whoParts(m board.Member) []part {
	who := sanitize(m.Agent)
	model, sgr := sanitize(m.Model), ""
	if model == "" && (m.Role == board.RoleManager || m.Role == board.RoleArchitect) {
		model, sgr = modelNotObserved, dim
	}
	switch {
	case model == "":
		return []part{{who, ""}}
	case who == "":
		return []part{{model, sgr}}
	}
	return []part{{who + " / ", ""}, {model, sgr}}
}

// whoText is the text of whoParts.
func whoText(m board.Member) string {
	var b strings.Builder
	for _, p := range whoParts(m) {
		b.WriteString(p.text)
	}
	return b.String()
}

// teamRows are the TEAM rows of the full layout, one per member. The seat is
// padded to the longest seat. The actor column is there only when some member
// has an actor name. Narrow frames leave out the actor, agent and model.
func teamRows(team []board.Member, narrow bool) []row {
	seatWidth, actorWidth, whoWidth := 0, 0, 0
	for _, m := range team {
		seatWidth = max(seatWidth, runeLen(sanitize(m.Seat)))
		actorWidth = max(actorWidth, runeLen(sanitize(m.Actor)))
		whoWidth = max(whoWidth, runeLen(whoText(m)))
	}
	rows := make([]row, 0, len(team))
	for _, m := range team {
		state := memberState(m)
		mark, sgr := stateMark(state)
		seat, actor, who := sanitize(m.Seat), sanitize(m.Actor), whoText(m)
		parts := []part{
			{mark + " ", sgr},
			{seat + strings.Repeat(" ", seatWidth-runeLen(seat)), ""},
		}
		// The actor and agent columns are padded too, so the state words line up.
		if !narrow && actorWidth > 0 {
			parts = append(parts, part{"  " + actor + strings.Repeat(" ", actorWidth-runeLen(actor)), ""})
		}
		if !narrow && whoWidth > 0 {
			parts = append(parts, part{"  ", ""})
			parts = append(parts, whoParts(m)...)
			parts = append(parts, part{strings.Repeat(" ", whoWidth-runeLen(who)), ""})
		}
		parts = append(parts, part{"  " + stateWithBackground(state, m.Background), sgr})
		if label := sanitize(m.APIError); label != "" && (m.Role == board.RoleManager || m.Role == board.RoleArchitect) {
			// An open API error episode of a seat (D-83): shown in red, like a stopped state.
			parts = append(parts, part{"  api error: " + label, red})
		}
		if task := sanitize(m.Task); task != "" {
			parts = append(parts, part{"  " + task, ""})
		}
		rows = append(rows, row{parts: parts})
	}
	return rows
}

// bgWhatMax is the most runes of the job a waiting (bg) seat names in its row.
const bgWhatMax = 40

// stateWithBackground is the state word of a full team row. A waiting (bg)
// seat that has a stored job reads "waiting (bg: <job>)", the job sanitized and
// cut to bgWhatMax runes. Every other state is left as it is.
func stateWithBackground(state, what string) string {
	what = sanitize(what)
	if state != "waiting (bg)" || what == "" {
		return state
	}
	return "waiting (bg: " + cutEll(what, bgWhatMax) + ")"
}

// roleWords are the short words of the roles on the compact team line.
var roleWords = map[string]string{
	board.RoleManager:   "mgr",
	board.RoleArchitect: "arch",
	board.RoleWriter:    "writer",
	board.RoleReviewer:  "reviewer",
}

// shortSeat is the short word of a member's role on the compact team line. A
// seat that fills no known role keeps its name, cut to six runes.
func shortSeat(m board.Member) string {
	if w, ok := roleWords[m.Role]; ok {
		return w
	}
	return cut(sanitize(m.Seat), 6)
}

// nameMax and nameShort are the most runes of a member's name on the compact
// team line, and the most when the line is short of room.
const (
	nameMax   = 10
	nameShort = 6
)

// memberName is the name of a member on the compact team line: the actor name,
// else the model, sanitized; empty when the member has neither.
func memberName(m board.Member) string {
	if actor := sanitize(m.Actor); actor != "" {
		return actor
	}
	return sanitize(m.Model)
}

// shortWaitBG is the compact form of the waiting (bg) state.
const shortWaitBG = "wait(bg)"

// teamLine is the one team row of the compact layout: "team", then each member
// as "<marker> <seat> <name> <state>" separated by two spaces. The line gives
// up, in order: the full names, the short seat words, the seat word, the name
// cut to six runes, the name, and last the state words, a waiting (bg) state
// shown as shortWaitBG. When it is still wider than width, whole members are
// left out from the end, each as "<marker> <state>", with "…" after the last
// one shown. A seat word or a name is never cut past those steps.
func teamLine(team []board.Member, width int) []part {
	full := func(m board.Member) string { return sanitize(m.Seat) }
	none := func(board.Member) string { return "" }
	name := func(m board.Member) string { return cutEll(memberName(m), nameMax) }
	nameCut := func(m board.Member) string { return cutEll(memberName(m), nameShort) }
	noName := func(board.Member) string { return "" }
	steps := []struct {
		seat  func(board.Member) string
		name  func(board.Member) string
		short bool
	}{
		{full, name, false},
		{shortSeat, name, false},
		{none, name, false},
		{none, nameCut, false},
		{none, noName, false},
		{none, noName, true},
	}
	for _, st := range steps {
		if line := teamParts(team, st.seat, st.name, st.short); partsLen(line) <= width {
			return line
		}
	}
	for n := len(team) - 1; n >= 0; n-- {
		line := append(teamParts(team[:n], none, noName, true), part{"  …", ""})
		if partsLen(line) <= width {
			return line
		}
	}
	return cutParts([]part{{"team", bold}}, width)
}

// teamParts is "team" and each member of team: "  <marker>", the seat name as
// seatName gives it and the name as name gives it, each when not empty, then
// " <state>". With short, a waiting (bg) state is written as shortWaitBG.
func teamParts(team []board.Member, seatName func(board.Member) string, name func(board.Member) string, short bool) []part {
	parts := []part{{"team", bold}}
	for _, m := range team {
		state := memberState(m)
		mark, sgr := stateMark(state)
		parts = append(parts, part{"  ", ""}, part{mark, sgr})
		if seat := seatName(m); seat != "" {
			parts = append(parts, part{" " + seat, ""})
		}
		if n := name(m); n != "" {
			parts = append(parts, part{" " + n, ""})
		}
		text := state
		if short && state == "waiting (bg)" {
			text = shortWaitBG
		}
		parts = append(parts, part{" " + text, sgr})
	}
	return parts
}

// partsLen is the width of parts in runes, after sanitizing.
func partsLen(parts []part) int {
	n := 0
	for _, p := range parts {
		n += runeLen(sanitize(p.text))
	}
	return n
}
