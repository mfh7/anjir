package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// checkOverrideSeat refuses lane flags for a seat outside role unless the
// decision's answer names that seat (D-1675): a decision about one seat's lane
// must not launch another seat. Role seats keep today's check.
func checkOverrideSeat(l *ledger.Ledger, p config.Project, id int64, seat, role string) error {
	if id <= 0 || seat == "" || seat == p.Role(role) {
		return nil
	}
	decisions, err := l.Decisions()
	if err != nil {
		return err
	}
	for _, d := range decisions {
		if d.ID != id {
			continue
		}
		if containsSeat(d.Answer, seat) {
			return nil
		}
		return fmt.Errorf("run: decision D-%d does not name seat %s; a lane for %s needs a decision about that seat, not about %s", id, seat, seat, p.Role(role))
	}
	return fmt.Errorf("run: decision D-%d does not exist", id)
}

// containsSeat reports whether text names seat, ignoring case. Unlike
// containsToken, a '-' or '_' next to the match is part of a longer seat name,
// so "legacy-doc-writer" and "doc-writer-2" do not name doc-writer.
func containsSeat(text, seat string) bool {
	text, seat = strings.ToLower(text), strings.ToLower(seat)
	if seat == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], seat)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(seat)
		if seatEdge(text[:start], true) && seatEdge(text[end:], false) {
			return true
		}
		from = start + 1
	}
}

// seatEdge reports whether the rune next to a match ends a seat name: the
// edge of the text, or a rune that is not a letter, digit, '-' or '_'.
func seatEdge(s string, before bool) bool {
	if s == "" {
		return true
	}
	runes := []rune(s)
	r := runes[0]
	if before {
		r = runes[len(runes)-1]
	}
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
}

// checkRunSeats applies checkOverrideSeat to a run's command line: the writer
// flags to the writer seat the run picks, the reviewer flags to that seat's
// reviewer (on a one-shot run they name the brief round's lane, and are still
// checked against that reviewer seat, not the brief-reviewer seat). req is the request as the command line built it. A seat
// pick that fails is left to resolveRequest, which refuses it with its own
// error.
func checkRunSeats(l *ledger.Ledger, p config.Project, req flow.Request, id int64) error {
	writer, _, err := pickWriterSeat(p, req)
	if err != nil {
		return nil
	}
	if req.Harness != "" || req.Model != "" || req.Effort != "" {
		if err := checkOverrideSeat(l, p, id, writer.Name, config.RoleWriter); err != nil {
			return err
		}
	}
	if req.Reviewer != (flow.Lane{}) {
		return checkOverrideSeat(l, p, id, p.ReviewerName(writer), config.RoleReviewer)
	}
	return nil
}
