package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestSessionStartRunsWithOnlySessionIDOrOnlyPane: the early return needs both
// an empty session id and an empty pane. A session id with no pane still prints
// the block once herdr names the pane, and a pane with no session id still prints
// it through the environment.
func TestSessionStartRunsWithOnlySessionIDOrOnlyPane(t *testing.T) {
	repo := sessionLedger(t, hookSettings())

	r := &paneListRunner{out: paneListWith("w8:pMGR", "sess-1")}
	out, err := startWith(t, repo, "", r, `{"source":"startup","session_id":"sess-1"}`)
	if err != nil {
		t.Fatalf("session id only: %v", err)
	}
	if !strings.Contains(out, "for the manager seat") {
		t.Errorf("session id only printed %q, want the manager block", out)
	}

	out, err = startWith(t, repo, "w8:pMGR", &paneListRunner{}, `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("pane only: %v", err)
	}
	if !strings.Contains(out, "for the manager seat") {
		t.Errorf("pane only printed %q, want the manager block", out)
	}

	out, err = startWith(t, repo, "", &paneListRunner{}, `{"source":"startup"}`)
	if err != nil || out != "" {
		t.Errorf("no session and no pane: out = %q, err = %v, want nothing", out, err)
	}
}

// decisionCandidates returns the decision lines the block considers, oldest
// first, capped like the block: the newest sessionStartDecisions.
func decisionCandidates(decisions []ledger.Decision) []string {
	if len(decisions) > sessionStartDecisions {
		decisions = decisions[len(decisions)-sessionStartDecisions:]
	}
	lines := make([]string, 0, len(decisions))
	for _, d := range decisions {
		lines = append(lines, decisionLine(d))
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
	return n + len(decisionsFinal(total-kept))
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
	b.WriteString(decisionsFinal(len(decisions) - kept))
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
	got := decisionsSection(decisions, exact)
	if got != wantDecisionsSection(decisions, exact) {
		t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", exact, got, wantDecisionsSection(decisions, exact))
	}
	if n := strings.Count(got, "\n") - 2; n != kept {
		t.Errorf("exact budget printed %d decision lines, want %d", n, kept)
	}
	less := decisionsSection(decisions, exact-1)
	if n := strings.Count(less, "\n") - 2; n != kept-1 {
		t.Errorf("budget %d printed %d decision lines, want %d", exact-1, n, kept-1)
	}

	full := decisionsCost(len(decisions), lines, len(lines))
	for budget := 0; budget <= full+2; budget++ {
		if g, w := decisionsSection(decisions, budget), wantDecisionsSection(decisions, budget); g != w {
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
// considers, capped like the block: the first sessionStartTickets.
func ticketCandidates(tasks []ledger.Task, causes map[string]string) (total int, lines []string) {
	open := openTickets(tasks)
	total = len(open)
	for _, task := range open[:min(total, sessionStartTickets)] {
		lines = append(lines, ticketLine(task, causes))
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
	return n + len(ticketsMore(total-printed))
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
		b.WriteString(ticketsMore(total - printed))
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
	got := ticketsSection(tasks, nil, exact)
	if got != wantTicketsSection(tasks, nil, exact) {
		t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", exact, got, wantTicketsSection(tasks, nil, exact))
	}
	if n := strings.Count(got, "T-"); n != printed {
		t.Errorf("exact budget printed %d ticket lines, want %d", n, printed)
	}
	less := ticketsSection(tasks, nil, exact-1)
	if n := strings.Count(less, "T-"); n != printed-1 {
		t.Errorf("budget %d printed %d ticket lines, want %d", exact-1, n, printed-1)
	}

	full := ticketsCost(total, lines, len(lines))
	for budget := 0; budget <= full+2; budget++ {
		if g, w := ticketsSection(tasks, nil, budget), wantTicketsSection(tasks, nil, budget); g != w {
			t.Fatalf("budget %d:\ngot:\n%s\nwant:\n%s", budget, g, w)
		}
	}

	// Every open ticket fits: no counting line, even at the budget that fits
	// the last line with no room to spare.
	few := tasks[:5]
	fewTotal, fewLines := ticketCandidates(few, nil)
	allFit := ticketsCost(fewTotal, fewLines, fewTotal)
	all := ticketsSection(few, nil, allFit)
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
	oneLeft := ticketsSection(six, nil, ticketsCost(sixTotal, sixLines, 5))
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
	if got := ticketsMore(0); got != "" {
		t.Errorf("ticketsMore(0) = %q, want the empty string", got)
	}
	if got, want := ticketsMore(1), "... and 1 more\n"; got != want {
		t.Errorf("ticketsMore(1) = %q, want %q", got, want)
	}
}

// TestSessionStartRoomIsTheLimitMinusTheFixedParts: the block is the limit minus
// the fixed parts, the decisions get half of the room and the tickets the rest.
// The handoff length sets the room to the byte, so a room that differs by two
// bytes prints one decision more than the block here.
func TestSessionStartRoomIsTheLimitMinusTheFixedParts(t *testing.T) {
	const lang = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	repo := sessionLedger(t, sessionSettings())
	toml := "test_cmd = \"true\"\n\n[language]\nuser = \"" + lang + "\"\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatalf("write project.toml: %v", err)
	}
	// Multi-byte questions and titles make the byte budget bind before the
	// decision and ticket caps.
	for i := 0; i < 100; i++ {
		insertDecisionAt(t, repo, "2026-11-12T05:00:00Z", strings.Repeat("é", 100), "answer", "user", "")
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		for i := 0; i < 100; i++ {
			if _, err := l.NewTask(strings.Repeat("é", 100), "one-shot", "t/x"); err != nil {
				t.Fatalf("NewTask: %v", err)
			}
		}
	})

	a := New(Opts{})
	decisions, err := a.Decisions(repo)
	if err != nil {
		t.Fatalf("Decisions: %v", err)
	}
	if len(decisions) != 100 {
		t.Fatalf("decisions = %d, want 100", len(decisions))
	}
	var tasks []ledger.Task
	withLedger(t, repo, func(l *ledger.Ledger) {
		got, err := l.Tasks()
		if err != nil {
			t.Fatalf("Tasks: %v", err)
		}
		tasks = got
	})

	// A budget one byte under the cost of keeping kept+1 lines keeps exactly
	// kept lines.
	const kept = 25
	lines := decisionCandidates(decisions)
	budget := decisionsCost(len(decisions), lines, kept+1) - 1

	at := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	header := "anjir2 context refresh for the manager seat (startup)\n\n"
	userLine := fmt.Sprintf("Answer the user in %s ([language] user in .anjir2/project.toml).\n\n", lang)
	skill := "Your skill: anjir2-manager. Continue from the handoff above.\n"
	base := len(handoffSection("", at, true))
	fixed := len(header) + len(userLine) + len(decisionsWinLine) + 1 + 1 + 1 + len(skill)
	textLen := sessionStartBlockLimit - fixed - 2*budget - base
	if textLen < 1 || textLen > handoffMaxBytes {
		t.Fatalf("handoff length %d for budget %d is out of range; test arithmetic is off", textLen, budget)
	}
	handoff := strings.Repeat("h", textLen)
	if _, err := a.HandoffWrite(repo, "manager", handoff); err != nil {
		t.Fatalf("HandoffWrite: %v", err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		if err := l.SetSetting(refresher.HandoffAtKey("manager"), "2026-11-12T00:00:00Z"); err != nil {
			t.Fatalf("set handoff time: %v", err)
		}
	})

	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("SessionStartContext: %v", err)
	}

	headerStart := strings.Index(out, header)
	if headerStart < 0 {
		t.Fatalf("header is missing:\n%s", out)
	}
	decisionsStart := strings.Index(out[headerStart:], "DECISIONS\n")
	if decisionsStart < 0 {
		t.Fatalf("DECISIONS is missing:\n%s", out)
	}
	decisionsStart += headerStart
	fixedPrefix := out[headerStart:decisionsStart]
	winStart := strings.Index(out[decisionsStart:], decisionsWinLine)
	if winStart < 0 {
		t.Fatalf("win line is missing:\n%s", out)
	}
	winStart += decisionsStart
	decisionsText := out[decisionsStart:winStart]

	handoffText := handoffSection(handoff, at, true)
	handoffStart := winStart + len(decisionsWinLine) + 1
	if got := out[handoffStart : handoffStart+len(handoffText)]; got != handoffText {
		t.Fatalf("handoff block = %q, want %q", got, handoffText)
	}
	ticketsStart := handoffStart + len(handoffText) + 1
	if !strings.HasSuffix(out, skill) {
		t.Fatalf("skill line is not last:\n%.200s", out)
	}
	skillStart := len(out) - len(skill)
	if ticketsStart > skillStart-1 || out[skillStart-1] != '\n' {
		t.Fatalf("tickets block is not before the skill line:\n%s", out)
	}
	ticketsText := out[ticketsStart : skillStart-1]

	room := sessionStartBlockLimit - len(fixedPrefix) - len(decisionsWinLine) - 1 - len(handoffText) - 1 - 1 - len(skill)
	if room/2 != budget {
		t.Fatalf("room = %d, decisions budget = %d, want %d", room, room/2, budget)
	}
	if got, want := decisionsText, wantDecisionsSection(decisions, room/2); got != want {
		t.Errorf("decisions block:\ngot:\n%s\nwant:\n%s", got, want)
	}
	if n := strings.Count(decisionsText, "\n") - 2; n != kept {
		t.Errorf("decisions block has %d lines, want %d", n, kept)
	}
	if got, want := ticketsText, wantTicketsSection(tasks, nil, room-len(decisionsText)); got != want {
		t.Errorf("tickets block:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
