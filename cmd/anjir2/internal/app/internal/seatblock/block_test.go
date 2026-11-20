package seatblock

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// decisionCandidates returns the decision lines the block considers, oldest
// first, capped like the block: the newest MaxDecisions.
func decisionCandidates(decisions []ledger.Decision) []string {
	if len(decisions) > MaxDecisions {
		decisions = decisions[len(decisions)-MaxDecisions:]
	}
	lines := make([]string, 0, len(decisions))
	for _, d := range decisions {
		lines = append(lines, DecisionLine(d))
	}
	return lines
}

// decisionsCost is the byte size of a DECISIONS block that keeps the newest
// kept lines and the final line that counts the rest.
func decisionsCost(total int, lines []string, kept int) int {
	n := len("DECISIONS\n")
	for _, line := range lines[len(lines)-kept:] {
		n += len(line)
	}
	return n + len(DecisionsFinal(total-kept))
}

// wantDecisionsSection builds the expected DECISIONS block from the fit rule:
// the newest lines are kept while the block with the final line fits budget.
func wantDecisionsSection(decisions []ledger.Decision, budget int) string {
	if len(decisions) == 0 {
		return "DECISIONS: none recorded\n"
	}
	lines := decisionCandidates(decisions)
	kept := 0
	for k := 1; k <= len(lines); k++ {
		if decisionsCost(len(decisions), lines, k) > budget {
			break
		}
		kept = k
	}
	var b strings.Builder
	b.WriteString("DECISIONS\n")
	for _, line := range lines[len(lines)-kept:] {
		b.WriteString(line)
	}
	b.WriteString(DecisionsFinal(len(decisions) - kept))
	return b.String()
}

// TestDecisionsSectionBudgetEdge: the DECISIONS block keeps the newest lines
// that fit the budget together with the final line. The budget that exactly
// fits N lines keeps N, one byte less keeps N-1, and every budget up to the full
// block matches the fit rule.
func TestDecisionsSectionBudgetEdge(t *testing.T) {
	decisions := make([]ledger.Decision, 0, 45)
	at := time.Date(2026, 11, 12, 5, 0, 0, 0, time.UTC)
	for i := 1; i <= 45; i++ {
		decisions = append(decisions, ledger.Decision{
			ID:        int64(i),
			Time:      at,
			Question:  fmt.Sprintf("question %02d %s", i, strings.Repeat("q", 20+i%17)),
			DecidedBy: "user",
		})
	}
	lines := decisionCandidates(decisions)

	const kept = 30
	exact := decisionsCost(len(decisions), lines, kept)
	got := DecisionsSection(decisions, exact)
	if got != wantDecisionsSection(decisions, exact) {
		t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", exact, got, wantDecisionsSection(decisions, exact))
	}
	if n := strings.Count(got, "\n") - 2; n != kept {
		t.Errorf("exact budget printed %d decision lines, want %d", n, kept)
	}
	less := DecisionsSection(decisions, exact-1)
	if n := strings.Count(less, "\n") - 2; n != kept-1 {
		t.Errorf("budget %d printed %d decision lines, want %d", exact-1, n, kept-1)
	}

	full := decisionsCost(len(decisions), lines, len(lines))
	for budget := 0; budget <= full+2; budget++ {
		if g, w := DecisionsSection(decisions, budget), wantDecisionsSection(decisions, budget); g != w {
			t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", budget, g, w)
		}
	}
}

// openTickets is the order of the OPEN TICKETS block: stopped first, the rest in
// ledger order, done and closed left out.
func openTickets(tasks []ledger.Task) []ledger.Task {
	var stopped, others []ledger.Task
	for _, task := range tasks {
		switch task.Status {
		case "done", "closed":
		case "stopped":
			stopped = append(stopped, task)
		default:
			others = append(others, task)
		}
	}
	return append(stopped, others...)
}

// ticketCandidates returns how many tickets are open and the lines the block
// considers, capped like the block: the first MaxTickets.
func ticketCandidates(tasks []ledger.Task, causes map[string]string) (total int, lines []string) {
	open := openTickets(tasks)
	total = len(open)
	for _, task := range open[:min(total, MaxTickets)] {
		lines = append(lines, TicketLine(task, causes))
	}
	return total, lines
}

// ticketsCost is the byte size of an OPEN TICKETS block that prints the first
// printed lines plus the line that counts the rest.
func ticketsCost(total int, lines []string, printed int) int {
	n := len("OPEN TICKETS\n")
	for _, line := range lines[:printed] {
		n += len(line)
	}
	return n + len(TicketsMore(total-printed))
}

// wantTicketsSection builds the expected OPEN TICKETS block from the fit rule:
// lines are printed while the block with the counting line fits budget.
func wantTicketsSection(tasks []ledger.Task, causes map[string]string, budget int) string {
	total, lines := ticketCandidates(tasks, causes)
	if total == 0 {
		return "OPEN TICKETS: none\n"
	}
	printed := 0
	for k := 1; k <= len(lines); k++ {
		if ticketsCost(total, lines, k) > budget {
			break
		}
		printed = k
	}
	var b strings.Builder
	b.WriteString("OPEN TICKETS\n")
	for _, line := range lines[:printed] {
		b.WriteString(line)
	}
	if printed < total {
		b.WriteString(TicketsMore(total - printed))
	}
	return b.String()
}

// TestTicketsSectionBudgetEdge: the OPEN TICKETS block prints the lines that fit
// the budget together with the counting line. The budget that exactly fits N
// lines prints N, one byte less prints N-1, every open ticket fits without a
// counting line, and exactly one left out is counted.
func TestTicketsSectionBudgetEdge(t *testing.T) {
	tasks := make([]ledger.Task, 0, 60)
	for i := 1; i <= 60; i++ {
		tasks = append(tasks, ledger.Task{
			ID:     fmt.Sprintf("T-%d", i),
			Status: "open",
			Title:  fmt.Sprintf("ticket %02d %s", i, strings.Repeat("t", 10+i%37)),
		})
	}
	total, lines := ticketCandidates(tasks, nil)

	const printed = 40
	exact := ticketsCost(total, lines, printed)
	got := TicketsSection(tasks, nil, exact)
	if got != wantTicketsSection(tasks, nil, exact) {
		t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", exact, got, wantTicketsSection(tasks, nil, exact))
	}
	if n := strings.Count(got, "T-"); n != printed {
		t.Errorf("exact budget printed %d ticket lines, want %d", n, printed)
	}
	less := TicketsSection(tasks, nil, exact-1)
	if n := strings.Count(less, "T-"); n != printed-1 {
		t.Errorf("budget %d printed %d ticket lines, want %d", exact-1, n, printed-1)
	}

	full := ticketsCost(total, lines, len(lines))
	for budget := 0; budget <= full+2; budget++ {
		if g, w := TicketsSection(tasks, nil, budget), wantTicketsSection(tasks, nil, budget); g != w {
			t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", budget, g, w)
		}
	}

	// Every open ticket fits: no counting line, even at the budget that fits
	// the last line with no room to spare.
	few := tasks[:5]
	fewTotal, fewLines := ticketCandidates(few, nil)
	allFit := ticketsCost(fewTotal, fewLines, fewTotal)
	all := TicketsSection(few, nil, allFit)
	if want := wantTicketsSection(few, nil, allFit); all != want {
		t.Errorf("all tickets fit at budget %d:\ngot:\n%s\nwant:\n%s", allFit, all, want)
	}
	if strings.Contains(all, "more\n") {
		t.Errorf("all tickets fit but the block counts the rest:\n%s", all)
	}
	if n := strings.Count(all, "T-"); n != 5 {
		t.Errorf("all tickets fit but %d lines printed, want 5", n)
	}

	// Exactly one left out is counted.
	six := tasks[:6]
	sixTotal, sixLines := ticketCandidates(six, nil)
	oneLeft := TicketsSection(six, nil, ticketsCost(sixTotal, sixLines, 5))
	if !strings.Contains(oneLeft, "... and 1 more\n") {
		t.Errorf("one ticket left out but the counting line is missing:\n%s", oneLeft)
	}
	if n := strings.Count(oneLeft, "T-"); n != 5 {
		t.Errorf("one left out but %d lines printed, want 5", n)
	}
}

// TestTicketsMoreZero: a count of zero is no line at all, so the last printed
// ticket needs no room for a counting line.
func TestTicketsMoreZero(t *testing.T) {
	if got := TicketsMore(0); got != "" {
		t.Errorf("TicketsMore(0) = %q, want the empty string", got)
	}
	if got, want := TicketsMore(1), "... and 1 more\n"; got != want {
		t.Errorf("TicketsMore(1) = %q, want %q", got, want)
	}
}
