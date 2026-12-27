package seatblock

import (
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// BlockLimit is the size bound of the seat block without the user rules and
	// the reports. Decisions and tickets shrink to fit it; the handoff is printed
	// in full, so a long handoff can pass it. A hook output over Claude Code's
	// own limit is handled by the hook's first line.
	BlockLimit = 16 << 10
	// MaxDecisions is the most decisions printed; the older ones are counted in a
	// final line.
	MaxDecisions = 40
	// maxDecisionRunes is the most runes of a decision question printed.
	maxDecisionRunes = 100
	// MaxTickets is the most ticket lines printed; the rest are counted in a
	// final line.
	MaxTickets = 50
	// maxTitleRunes is the most runes of a ticket title printed.
	maxTitleRunes = 80
	// WinLine follows the DECISIONS section, before the handoff.
	WinLine = "Decisions win over the handoff.\n"
)

// HandoffSection is the HANDOFF block: the stored text and the time it was
// written, or the single line that says there is none.
func HandoffSection(text string, at time.Time, ok bool) string {
	if !ok {
		return "HANDOFF: none stored\n"
	}
	return fmt.Sprintf("HANDOFF (written %s)\n%s\n", at.UTC().Format(time.RFC3339), text)
}

// DecisionsSection is the DECISIONS block: one line per decision, the newest
// MaxDecisions at most. While the block would exceed budget bytes the oldest
// printed decision is dropped too. A final line counts the older ones and names
// the full text. With no decisions it is the one-line "none" form.
func DecisionsSection(decisions []ledger.Decision, budget int) string {
	if len(decisions) == 0 {
		return "DECISIONS: none recorded\n"
	}
	const head = "DECISIONS\n"
	lines := make([]string, 0, MaxDecisions)
	for _, x := range decisions[max(0, len(decisions)-MaxDecisions):] {
		lines = append(lines, DecisionLine(x))
	}
	// kept counts the newest lines that fit with the final line they need.
	used, kept := len(head), 0
	for kept < len(lines) {
		line := lines[len(lines)-1-kept]
		if used+len(line)+len(DecisionsFinal(len(decisions)-kept-1)) > budget {
			break
		}
		used += len(line)
		kept++
	}
	var b strings.Builder
	b.WriteString(head)
	for _, line := range lines[len(lines)-kept:] {
		b.WriteString(line)
	}
	b.WriteString(DecisionsFinal(len(decisions) - kept))
	return b.String()
}

// DecisionLine is one decision: its id, time, who decided, OPEN for an open one
// (which has no decider, so "-") and the question on one line, cut to
// maxDecisionRunes. The answer and the reason stay in `anjir2 decision ls`.
func DecisionLine(x ledger.Decision) string {
	who, marker := x.DecidedBy, ""
	if x.Open {
		who, marker = "-", "OPEN "
	}
	return fmt.Sprintf("D-%d  %s  by %s  %s%s\n", x.ID, x.Time.Format("2006-01-02 15:04"), who,
		marker, cutRunes(flatLine(x.Question), maxDecisionRunes))
}

// DecisionsFinal is the last line of the DECISIONS block: how many older
// decisions are not printed, or only the pointer when none are left out.
func DecisionsFinal(dropped int) string {
	if dropped == 0 {
		return "Full text: anjir2 decision ls\n"
	}
	return fmt.Sprintf("... %d older decisions; full text: anjir2 decision ls\n", dropped)
}

// TicketsSection is the OPEN TICKETS block: every task that is not done or
// closed. A stopped ticket needs a decision of the manager, so stopped tickets
// come first; the others keep the order of the ledger. At most MaxTickets lines
// are printed, and only while they fit budget bytes; a line counts the rest.
func TicketsSection(tasks []ledger.Task, causes map[string]string, budget int) string {
	var stopped, others []ledger.Task
	for _, t := range tasks {
		switch t.Status {
		case "done", "closed":
		case "stopped":
			stopped = append(stopped, t)
		default:
			others = append(others, t)
		}
	}
	open := append(stopped, others...)
	if len(open) == 0 {
		return "OPEN TICKETS: none\n"
	}
	const head = "OPEN TICKETS\n"
	used, printed := len(head), 0
	for printed < min(len(open), MaxTickets) {
		line := TicketLine(open[printed], causes)
		if used+len(line)+len(TicketsMore(len(open)-printed-1)) > budget {
			break
		}
		used += len(line)
		printed++
	}
	var b strings.Builder
	b.WriteString(head)
	for _, t := range open[:printed] {
		b.WriteString(TicketLine(t, causes))
	}
	if printed < len(open) {
		b.WriteString(TicketsMore(len(open) - printed))
	}
	return b.String()
}

// TicketLine is one open ticket: id, status, title and a stopped ticket's cause.
func TicketLine(t ledger.Task, causes map[string]string) string {
	return fmt.Sprintf("%s  %s  %s%s\n", t.ID, t.Status, ticketTitle(t.Title), causeSuffix(t, causes))
}

// TicketsMore is the line that counts the open tickets not printed. With none
// left out it is empty, so its length is zero.
func TicketsMore(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("... and %d more\n", n)
}

// ticketTitle is a title on one line, cut to maxTitleRunes.
func ticketTitle(title string) string {
	return cutRunes(flatLine(title), maxTitleRunes)
}

// causeSuffix is the cause note a stopped ticket's line ends with.
func causeSuffix(t ledger.Task, causes map[string]string) string {
	if t.Status != "stopped" {
		return ""
	}
	if c := causes[t.ID]; c != "" && c != "unset" {
		return " (cause: " + c + ")"
	}
	return " (cause not set)"
}

// cutRunes truncates s to at most n runes.
func cutRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) > n {
		return string(runes[:n])
	}
	return s
}

// flatLine is a text on one line, not cut.
func flatLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}
