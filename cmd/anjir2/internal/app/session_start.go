package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// sessionStartStdinLimit bounds the SessionStart hook JSON read from stdin.
	sessionStartStdinLimit = 1 << 20
	// sessionStartBlockLimit is the size bound of the whole seat block. Claude
	// Code saves a longer hook output to a file and shows only a preview, so the
	// handoff would never be seen. Decisions and tickets shrink to fit; the
	// handoff is printed in full.
	sessionStartBlockLimit = 16 << 10
	// sessionStartDecisions is the most decisions printed; the older ones are
	// counted in a final line.
	sessionStartDecisions = 40
	// sessionStartDecisionRunes is the most runes of a decision question printed.
	sessionStartDecisionRunes = 100
	// sessionStartTickets is the most ticket lines printed; the rest are
	// counted in a final line.
	sessionStartTickets = 50
	// sessionStartTitleRunes is the most runes of a ticket title printed.
	sessionStartTitleRunes = 80
	// decisionsWinLine follows the DECISIONS section, before the handoff.
	decisionsWinLine = "Decisions win over the handoff.\n"
)

// sessionStartSources are the values of the hook's source field that the
// refresh knows. Any other value (or none, or unparsable JSON) is startup.
var sessionStartSources = map[string]bool{
	"startup": true, "resume": true, "clear": true, "compact": true,
}

// sessionStartInput is the part of the Claude Code SessionStart hook JSON this
// command reads.
type sessionStartInput struct {
	Source    string `json:"source"`
	SessionID string `json:"session_id"`
}

// sessionStartSource reads the hook JSON from stdin and returns the source and
// the session id. A JSON that does not parse, has no source, or has a source the
// refresh does not know is treated as "startup", so the context is printed and
// nothing is recorded; a JSON that does not parse has no session id.
func sessionStartSource(stdin io.Reader) (source, sessionID string, err error) {
	data, err := io.ReadAll(io.LimitReader(stdin, sessionStartStdinLimit))
	if err != nil {
		return "", "", err
	}
	var in sessionStartInput
	if json.Unmarshal(data, &in) != nil {
		return "startup", "", nil
	}
	if !sessionStartSources[in.Source] {
		return "startup", in.SessionID, nil
	}
	return in.Source, in.SessionID, nil
}

// SessionStartContext prints the context a Claude Code session of the manager or
// architect seat gets back after a start, a resume, a /clear or a compact: the
// stored handoff, the project decisions, the open tickets and the skill to
// continue with. The Claude Code SessionStart hook runs it as `anjir2 event
// session-start`, with the hook JSON on stdin.
//
// The session is a seat only when its pane equals the ledger setting
// manager.pane (seat manager) or architect.pane (seat architect). The pane is
// the one herdr says carries the hook's session_id (see sessionPane); only when
// herdr cannot say, it is HERDR_PANE_ID. For any other pane, an empty pane id, a repository that is empty, or a repository with no
// ledger file, it prints nothing and returns nil. It never creates a ledger or a
// folder.
//
// The output is written in one call. For a seat session, on every source, the
// socket of the session is recorded or cleared (see recordSeatSocket); when the
// source is clear, the time is also recorded in the setting
// refresh.<seat>.confirmed. Both open the existing ledger for writing; the hook
// never creates one.
// Errors are returned: the command line prints them and exits 0.
func (a *App) SessionStartContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	if repo == "" {
		return nil
	}
	source, sessionID, stdinErr := sessionStartSource(stdin)
	if sessionID == "" && os.Getenv("HERDR_PANE_ID") == "" {
		return nil
	}
	seat, tasks, err := sessionStartSeatAndTickets(repo, func() string { return a.sessionPane(ctx, repo, sessionID) })
	if err != nil || seat == "" {
		return err
	}
	// The socket is recorded on every source: a restart makes a new socket.
	sockErr := recordSeatSocket(repo, seat, sessionID)
	if stdinErr != nil {
		return errors.Join(stdinErr, sockErr)
	}
	return errors.Join(a.printSeatContext(repo, seat, source, tasks, stdout), sockErr)
}

// printSeatContext writes the seat block in one call and, for a /clear, records
// the refresh time.
func (a *App) printSeatContext(repo, seat, source string, tasks []ledger.Task, stdout io.Writer) error {
	decisions, err := a.Decisions(repo)
	if err != nil {
		return err
	}
	block := rulesSection(settingsProject(repo), seat)
	block += rulesOutOfDateNotice(seat)
	block += rulesNotice()
	causes, err := stoppedCausesFor(repo, tasks)
	if err != nil {
		return err
	}
	ctxBlock, err := a.seatContextBlock(repo, seat, source, tasks, decisions, causes)
	if err != nil {
		return err
	}
	block += ctxBlock
	if _, err := io.WriteString(stdout, block); err != nil {
		return err
	}
	if source == "clear" {
		return recordRefreshConfirmed(repo, seat)
	}
	return nil
}

// recordSeatSocket stores where deliver.Deliver may send the seat's messages:
// the session's CLAUDE_CODE_MESSAGING_SOCKET, the seat's pane id and the
// session id of the hook, the three settings together. With no socket in the
// environment or no session id, all three are cleared, so an old socket never
// stays recorded. It opens the existing ledger for writing; the caller has seen
// that the file exists.
func recordSeatSocket(repo, seat, sessionID string) error {
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	socketKey, paneKey, sessionKey := deliver.Keys(seat)
	clearAll := []string{socketKey, paneKey, sessionKey}
	socket := os.Getenv("CLAUDE_CODE_MESSAGING_SOCKET")
	if socket == "" || sessionID == "" {
		return l.ReplaceSettings(nil, clearAll)
	}
	pane, _, err := l.Setting(seatPaneKey(seat))
	if err != nil {
		return err
	}
	if pane == "" {
		return l.ReplaceSettings(nil, clearAll)
	}
	// One transaction: a failure leaves the old binding whole, never a new
	// session id beside an old socket.
	err = l.ReplaceSettings(map[string]string{socketKey: socket, paneKey: pane, sessionKey: sessionID}, nil)
	if err != nil {
		// Do not leave a half-trusted old binding either: drop it, best effort.
		return errors.Join(err, l.ReplaceSettings(nil, clearAll))
	}
	return nil
}

// seatPaneKey is the ledger setting that holds the pane of a seat.
func seatPaneKey(seat string) string {
	if seat == "manager" {
		return managerPaneKey
	}
	return architectPaneKey
}

// seatContextBlock is the text the SessionStart hook prints for a seat: the
// decisions (one line each, open ones marked OPEN), a line that says they win,
// the handoff, the open tickets and the skill line. The block is at most
// sessionStartBlockLimit bytes unless the handoff alone is larger; the handoff
// is never cut. Decisions get half of the room left after the fixed parts, the
// tickets the rest. `anjir2 status` prints the same block and then its own
// sections, so the two share this one builder; each reads the decisions once and
// passes them in.
func (a *App) seatContextBlock(repo, seat, source string, tasks []ledger.Task, decisions []ledger.Decision, causes map[string]string) (string, error) {
	handoff, at, hasHandoff, err := a.HandoffShow(repo, seat)
	if err != nil {
		return "", err
	}

	header := fmt.Sprintf("anjir2 context refresh for the %s seat (%s)\n\n", seat, source)
	handoffText := handoffSection(handoff, at, hasHandoff)
	proj := settingsProject(repo)
	skill := fmt.Sprintf("Your skill: anjir2-%s. Continue from the handoff above.\n", proj.Role(seat))
	userLine := ""
	if seat == "manager" && proj.Language.User != "" {
		userLine = fmt.Sprintf("Answer the user in %s ([language] user in .anjir2/project.toml).\n\n", proj.Language.User)
	}
	// The fixed parts: header, the user language line, the win line with its
	// blank line, the handoff with its blank line, the blank line after the
	// tickets, and the skill line.
	room := sessionStartBlockLimit - len(header) - len(userLine) - len(decisionsWinLine) - 1 -
		len(handoffText) - 1 - 1 - len(skill)

	decisionsText := decisionsSection(decisions, room/2)
	ticketsText := ticketsSection(tasks, causes, room-len(decisionsText))
	var b strings.Builder
	b.WriteString(header)
	b.WriteString(userLine)
	b.WriteString(decisionsText)
	b.WriteString(decisionsWinLine)
	b.WriteString("\n")
	b.WriteString(handoffText)
	b.WriteString("\n")
	b.WriteString(ticketsText)
	b.WriteString("\n")
	b.WriteString(skill)
	return b.String(), nil
}

// sessionStartSeatAndTickets opens the existing ledger read-only and returns the
// seat of the pane resolve names (empty when the pane is neither the manager nor
// the architect pane) and the repository's tasks. A missing ledger file is no
// seat and no error, so nothing is created, and resolve is not called.
func sessionStartSeatAndTickets(repo string, resolve func() string) (string, []ledger.Task, error) {
	l, err := openTurnLedger(repo)
	if err != nil {
		return "", nil, err
	}
	if l == nil {
		return "", nil, nil
	}
	defer l.Close()

	seat, err := seatOfPane(l, resolve())
	if err != nil || seat == "" {
		return "", nil, err
	}
	tasks, err := l.Tasks()
	if err != nil {
		return "", nil, err
	}
	return seat, tasks, nil
}

// seatOfPane returns "manager" or "architect" when pane is the ledger setting of
// that seat, and "" otherwise.
func seatOfPane(l *ledger.Ledger, pane string) (string, error) {
	manager, _, err := l.Setting(managerPaneKey)
	if err != nil {
		return "", err
	}
	if manager != "" && pane == manager {
		return "manager", nil
	}
	architect, _, err := l.Setting(architectPaneKey)
	if err != nil {
		return "", err
	}
	if architect != "" && pane == architect {
		return "architect", nil
	}
	return "", nil
}

// handoffSection is the HANDOFF block: the stored text and the time it was
// written, or the single line that says there is none.
func handoffSection(text string, at time.Time, ok bool) string {
	if !ok {
		return "HANDOFF: none stored\n"
	}
	return fmt.Sprintf("HANDOFF (written %s)\n%s\n", at.UTC().Format(time.RFC3339), text)
}

// decisionsSection is the DECISIONS block: one line per decision, the newest
// sessionStartDecisions at most. While the block would exceed budget bytes the
// oldest printed decision is dropped too. A final line counts the older ones and
// names the full text. With no decisions it is the one-line "none" form.
func decisionsSection(decisions []ledger.Decision, budget int) string {
	if len(decisions) == 0 {
		return "DECISIONS: none recorded\n"
	}
	const head = "DECISIONS\n"
	lines := make([]string, 0, sessionStartDecisions)
	for _, x := range decisions[max(0, len(decisions)-sessionStartDecisions):] {
		lines = append(lines, decisionLine(x))
	}
	// kept counts the newest lines that fit with the final line they need.
	used, kept := len(head), 0
	for kept < len(lines) {
		line := lines[len(lines)-1-kept]
		if used+len(line)+len(decisionsFinal(len(decisions)-kept-1)) > budget {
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
	b.WriteString(decisionsFinal(len(decisions) - kept))
	return b.String()
}

// decisionLine is one decision: its id, time, who decided, OPEN for an open one
// (which has no decider, so "-") and the question on one line, cut to
// sessionStartDecisionRunes. The answer and the reason stay in `anjir2 decision ls`.
func decisionLine(x ledger.Decision) string {
	who, marker := x.DecidedBy, ""
	if x.Open {
		who, marker = "-", "OPEN "
	}
	return fmt.Sprintf("D-%d  %s  by %s  %s%s\n", x.ID, x.Time.Format("2006-01-02 15:04"), who,
		marker, cutRunes(flatLine(x.Question), sessionStartDecisionRunes))
}

// decisionsFinal is the last line of the DECISIONS block: how many older
// decisions are not printed, or only the pointer when none are left out.
func decisionsFinal(dropped int) string {
	if dropped == 0 {
		return "Full text: anjir2 decision ls\n"
	}
	return fmt.Sprintf("... %d older decisions; full text: anjir2 decision ls\n", dropped)
}

// ticketsSection is the OPEN TICKETS block: every task that is not done or
// closed. A stopped ticket needs a decision of the manager, so stopped tickets
// come first; the others keep the order of the ledger. At most
// sessionStartTickets lines are printed, and only while they fit budget bytes;
// a line counts the rest.
func ticketsSection(tasks []ledger.Task, causes map[string]string, budget int) string {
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
	for printed < min(len(open), sessionStartTickets) {
		line := ticketLine(open[printed], causes)
		if used+len(line)+len(ticketsMore(len(open)-printed-1)) > budget {
			break
		}
		used += len(line)
		printed++
	}
	var b strings.Builder
	b.WriteString(head)
	for _, t := range open[:printed] {
		b.WriteString(ticketLine(t, causes))
	}
	if printed < len(open) {
		b.WriteString(ticketsMore(len(open) - printed))
	}
	return b.String()
}

// ticketLine is one open ticket: id, status, title and a stopped ticket's cause.
func ticketLine(t ledger.Task, causes map[string]string) string {
	return fmt.Sprintf("%s  %s  %s%s\n", t.ID, t.Status, ticketTitle(t.Title), causeSuffix(t, causes))
}

// ticketsMore is the line that counts the open tickets not printed. With none
// left out it is empty, so its length is zero.
func ticketsMore(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("... and %d more\n", n)
}

// ticketTitle is a title on one line, cut to sessionStartTitleRunes.
func ticketTitle(title string) string {
	return cutRunes(flatLine(title), sessionStartTitleRunes)
}

// recordRefreshConfirmed stores the time of a /clear refresh of a seat. It
// opens the ledger for writing, after the caller has seen that the file exists.
func recordRefreshConfirmed(repo, seat string) error {
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	return l.SetSetting(refresher.ConfirmedKey(seat), time.Now().UTC().Format(time.RFC3339Nano))
}
