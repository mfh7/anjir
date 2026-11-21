package draw

import (
	"slices"
	"strconv"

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

// roleWords are the short words of the roles on the seat strip.
var roleWords = map[string]string{
	board.RoleManager:   "mgr",
	board.RoleArchitect: "arch",
	board.RoleWriter:    "writer",
	board.RoleReviewer:  "reviewer",
}

// shortSeat is the short word of a member's role on the seat strip. A seat
// that fills no known role keeps its name, cut to six runes.
func shortSeat(m board.Member) string {
	if w, ok := roleWords[m.Role]; ok {
		return w
	}
	return cut(sanitize(m.Seat), 6)
}

// bgWhatMax is the most cells of the job a waiting (bg) seat names on the
// strip.
const bgWhatMax = 40

// stripEntry is one entry of the seat strip: the members that share a seat, a
// state word, an api-error label and a stored job, folded into one.
type stripEntry struct {
	mark, sgr string
	first     board.Member // the first member of the fold
	n         int
}

// foldKey is the key two members fold under: the same seat, state word,
// api-error label and stored job.
func foldKey(m board.Member) string {
	return sanitize(m.Seat) + "\x00" + memberState(m) + "\x00" + sanitize(m.APIError) + "\x00" + sanitize(m.Background)
}

// stripEntries folds team into the strip's entries, in first-seen order.
func stripEntries(team []board.Member) []stripEntry {
	var out []stripEntry
	for _, m := range team {
		mark, sgr := stateMark(memberState(m))
		if i := slices.IndexFunc(out, func(e stripEntry) bool {
			return e.mark == mark && foldKey(e.first) == foldKey(m)
		}); i >= 0 {
			out[i].n++
			continue
		}
		out = append(out, stripEntry{mark: mark, sgr: sgr, first: m, n: 1})
	}
	return out
}

// seatStrip is the one-line seat strip under the header: "seats", then one
// entry per seat, as "<marker> <seat>", with the marker and color of the
// member's state. It is nil when the board has no team.
func seatStrip(team []board.Member, width int) []part {
	if len(team) == 0 {
		return nil
	}
	entries := stripEntries(team)
	// The forms give up, in order: the jobs, the full seat words, the short
	// seat words.
	for form := 0; form < 4; form++ {
		if p := stripParts(entries, form, false); partsWidth(p) <= width {
			return p
		}
	}
	// Too wide even for the markers alone: whole entries go from the end,
	// and "…" follows the last one shown.
	for n := len(entries) - 1; n >= 1; n-- {
		if p := stripParts(entries[:n], 3, true); partsWidth(p) <= width {
			return p
		}
	}
	return []part{{"seats", ""}}
}

// stripParts is the strip at one form: 0 the full seat words and the
// "(bg: …)" jobs, 1 the full seat words without the jobs, 2 the short seat
// words, 3 the markers alone. A seat word is never cut. With ell, "…" follows
// the entries.
func stripParts(entries []stripEntry, form int, ell bool) []part {
	parts := []part{{"seats", ""}}
	for i, e := range entries {
		sep := "  "
		if i == 0 {
			sep = " "
		}
		parts = append(parts, part{sep + e.mark, e.sgr})
		if form < 3 {
			seat := sanitize(e.first.Seat)
			if form >= 2 {
				seat = shortSeat(e.first)
			}
			parts = append(parts, part{" " + seat, ""})
			if form == 0 && memberState(e.first) == "waiting (bg)" {
				if job := sanitize(e.first.Background); job != "" {
					parts = append(parts, part{" (bg: " + cutCellsEll(job, bgWhatMax) + ")", ""})
				}
			}
		}
		if e.n > 1 {
			parts = append(parts, part{" ×" + strconv.Itoa(e.n), ""})
		}
		if label := sanitize(e.first.APIError); label != "" && (e.first.Role == board.RoleManager || e.first.Role == board.RoleArchitect) {
			// An open API error episode of a seat (D-83): shown in red, right
			// after the seat.
			parts = append(parts, part{" api error: " + label, red})
		}
	}
	if ell {
		parts = append(parts, part{"  …", ""})
	}
	return parts
}

// partsWidth is the width of parts in cells, after sanitizing.
func partsWidth(parts []part) int {
	n := 0
	for _, p := range parts {
		n += Cells(sanitize(p.text))
	}
	return n
}
