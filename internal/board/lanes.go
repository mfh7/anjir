package board

import (
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// LaneHop is one step of a task's lane chain: a round that left its lane, kept
// it, or moved to the next one.
type LaneHop struct {
	// Kind is the round the hop belongs to: "review", "brief", "verification" or "writer".
	Kind string
	// From is the lane the round left or kept.
	From string
	// To is the lane the round moved to; empty when it did not move.
	To string
	// Why is the reason text as the ledger wrote it.
	Why string
	// Cause names the reason in one word, so the drawer never parses Why:
	// "blocked" when Why starts "provider blocked (", "cap" when Why ends
	// "changed lines over cap <n>", "off" when Why starts "not during ",
	// "kept" when the line starts "kept over cap ", "skipped" when it starts
	// "skipped: provider blocked at ", and "" for anything else.
	Cause string
	// Label is the provider label of a blocked or skipped lane, and "" for
	// every other cause.
	Label string
	// Time is the event time; zero when the ledger gives none.
	Time time.Time
	// Line is the whole event line.
	Line string
}

// Lane chain causes, as LaneHop.Cause writes them.
const (
	causeBlocked = "blocked"
	causeCap     = "cap"
	causeOff     = "off"
	causeKept    = "kept"
	causeSkipped = "skipped"
)

// LaneChain reads a task's lane chain from its events: one hop per "lane"
// event, oldest first, and nil when there is none. Every other kind is ignored,
// the "lane: reviewer <a> -> <b> by D-n" dispatch among them.
func LaneChain(events []ledger.Event) []LaneHop {
	var hops []LaneHop
	for _, ev := range events {
		if ev.Kind != "lane" {
			continue
		}
		hops = append(hops, laneHop(ev))
	}
	return hops
}

// laneHop parses one "lane" event line, "lane <kind> <from> <rest>". A line
// that does not fit keeps only its time and text.
func laneHop(ev ledger.Event) LaneHop {
	bare := LaneHop{Time: parseTime(ev.Time), Line: ev.Line}
	rest, ok := strings.CutPrefix(ev.Line, "lane ")
	if !ok {
		return bare
	}
	kind, rest, ok := strings.Cut(rest, " ")
	if !ok || kind == "" {
		return bare
	}
	from, rest, ok := strings.Cut(rest, " ")
	if !ok || from == "" {
		return bare
	}
	hop := LaneHop{Kind: kind, From: from, Time: bare.Time, Line: bare.Line}
	if moved, isMove := strings.CutPrefix(rest, "-> "); isMove {
		// The lane name runs up to the first ": ", so a model with a colon of
		// its own keeps it.
		to, why, ok := strings.Cut(moved, ": ")
		if !ok || to == "" {
			return bare
		}
		hop.To, hop.Why = to, why
	} else {
		hop.Why = rest
	}
	hop.Cause, hop.Label = laneCause(hop)
	return hop
}

// laneCause names a hop's reason and, for a blocked or skipped lane, reads its
// provider label. The label is cut by its prefix and the line's final ")", so a
// label with quotes, parentheses or dots stays whole.
func laneCause(h LaneHop) (cause, label string) {
	switch {
	case strings.HasPrefix(h.Why, "provider blocked ("):
		return causeBlocked, strings.TrimSuffix(strings.TrimPrefix(h.Why, "provider blocked ("), ")")
	case strings.HasPrefix(h.Why, "not during "):
		return causeOff, ""
	case strings.HasPrefix(h.Why, "kept over cap "):
		return causeKept, ""
	case strings.HasPrefix(h.Why, "skipped: provider blocked at "):
		// The block time has no space of its own, so the label starts at the
		// next " (".
		_, label, ok := strings.Cut(strings.TrimPrefix(h.Why, "skipped: provider blocked at "), " (")
		if !ok {
			return causeSkipped, ""
		}
		return causeSkipped, strings.TrimSuffix(label, ")")
	case changedOverCap(h.Why):
		return causeCap, ""
	}
	return "", ""
}

// changedOverCap reports whether why ends "changed lines over cap <n>".
func changedOverCap(why string) bool {
	const marker = "changed lines over cap "
	i := strings.LastIndex(why, marker)
	if i < 0 {
		return false
	}
	tail := why[i+len(marker):]
	if tail == "" {
		return false
	}
	for _, r := range tail {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
