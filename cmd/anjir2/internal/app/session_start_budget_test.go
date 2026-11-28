package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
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
// first, capped like the block: the newest seatblock.MaxDecisions.
func decisionCandidates(decisions []ledger.Decision) []string {
	if len(decisions) > seatblock.MaxDecisions {
		decisions = decisions[len(decisions)-seatblock.MaxDecisions:]
	}
	lines := make([]string, 0, len(decisions))
	for _, d := range decisions {
		lines = append(lines, seatblock.DecisionLine(d))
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
	return n + len(seatblock.DecisionsFinal(total-kept))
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
	b.WriteString(seatblock.DecisionsFinal(len(decisions) - kept))
	return b.String()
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
// considers, capped like the block: the first seatblock.MaxTickets.
func ticketCandidates(tasks []ledger.Task, causes map[string]string) (total int, lines []string) {
	open := openTickets(tasks)
	total = len(open)
	for _, task := range open[:min(total, seatblock.MaxTickets)] {
		lines = append(lines, seatblock.TicketLine(task, causes))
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
	return n + len(seatblock.TicketsMore(total-printed))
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
		b.WriteString(seatblock.TicketsMore(total - printed))
	}
	return b.String()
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
	skill := "Your skill: anjir2-manager. Continue from the handoff above.\n" + "Your duties: coordination, state, routing, closing work; writes no work artifacts. Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself.\n"
	base := len(seatblock.HandoffSection("", at, true))
	fixed := len(header) + len(userLine) + len(seatblock.WinLine) + 1 + 1 + 1 + len(skill)
	textLen := seatblock.BlockLimit - fixed - 2*budget - base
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
	winStart := strings.Index(out[decisionsStart:], seatblock.WinLine)
	if winStart < 0 {
		t.Fatalf("win line is missing:\n%s", out)
	}
	winStart += decisionsStart
	decisionsText := out[decisionsStart:winStart]

	handoffText := seatblock.HandoffSection(handoff, at, true)
	handoffStart := winStart + len(seatblock.WinLine) + 1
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

	room := seatblock.BlockLimit - len(fixedPrefix) - len(seatblock.WinLine) - 1 - len(handoffText) - 1 - 1 - len(skill)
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
