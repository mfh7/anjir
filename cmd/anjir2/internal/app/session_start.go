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
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// sessionStartStdinLimit bounds the SessionStart hook JSON read from stdin.
	sessionStartStdinLimit = 1 << 20
	// hookOutputCap is the most characters of hook plain output a session sees
	// directly; Claude Code saves a longer output to a file and shows only its
	// first 2,000 characters.
	hookOutputCap = 10000
	// longBlockLine stands before a block over hookOutputCap bytes, so a session
	// that sees only the start knows to read the saved file.
	longBlockLine = "anjir2: this text is longer than 10,000 characters, so Claude Code may show you only its start. If it ends early here, read the whole saved file before anything else: the handoff is in it.\n\n"
)

// withLongBlockLine returns block unchanged when it is at most hookOutputCap
// bytes, and puts longBlockLine before it otherwise. Bytes are never fewer than
// characters, so for a text with other letters the line can come early, never
// late.
func withLongBlockLine(block string) string {
	if len(block) <= hookOutputCap {
		return block
	}
	return longBlockLine + block
}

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
// never creates one. For the manager seat, a clear with stored unread reports
// and no shown mark prints them in a section before the rules and marks the
// section shown after the write; a clear whose mark is set, and a startup
// whose mark is set, print no section and delete the unread text, the carry
// memory and the shown mark. When herdr bound the pane to the hook's session
// id, the pane then gets its seat label (see labelSeatPane).
// Errors are returned: the command line prints them and exits 0.
func (a *App) SessionStartContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	if repo == "" {
		return nil
	}
	source, sessionID, stdinErr := sessionStartSource(stdin)
	if sessionID == "" && os.Getenv("HERDR_PANE_ID") == "" {
		return nil
	}
	var pane string
	var bound bool
	seat, tasks, err := sessionStartSeatAndTickets(repo, func() string {
		pane, bound = a.sessionPaneBound(ctx, repo, sessionID)
		return pane
	})
	if err != nil || seat == "" {
		return err
	}
	// The socket is recorded on every source: a restart makes a new socket.
	sockErr := recordSeatSocket(repo, seat, sessionID)
	if stdinErr != nil {
		return errors.Join(stdinErr, sockErr)
	}
	printErr := a.printSeatContext(repo, seat, source, tasks, stdout)
	if bound {
		a.labelSeatPane(ctx, repo, seat, pane)
	}
	return errors.Join(printErr, sockErr)
}

// labelSeatPane gives a seat pane its seat label, "manager" or "architect"
// (GitHub issue #5). It runs only for a pane herdr bound to this hook's
// session id, after the block and the /clear time are written, under
// hookPaneTimeout; a failure is silent and changes nothing the hook returns.
func (a *App) labelSeatPane(ctx context.Context, repo, seat, pane string) {
	ctx, cancel := context.WithTimeout(ctx, hookPaneTimeout)
	defer cancel()
	_ = a.herdrClient(repo).Rename(ctx, pane, seat)
}

// printSeatContext writes the seat block in one call and, for a /clear, records
// the refresh time. For the manager seat it reads the unread reports and their
// shown mark before the write, puts the unread section before the rules when a
// clear has stored reports and no mark, and after the write marks the section
// shown or deletes the unread text, the carry memory and the shown mark.
func (a *App) printSeatContext(repo, seat, source string, tasks []ledger.Task, stdout io.Writer) error {
	decisions, err := a.Decisions(repo)
	if err != nil {
		return err
	}
	block := seatblock.RulesSection(settingsProject(repo), seat)
	block += seatblock.RulesOutOfDateNotice(seat)
	block += seatblock.RulesNotice()
	causes, err := stoppedCausesFor(repo, tasks)
	if err != nil {
		return err
	}
	ctxBlock, err := a.seatContextBlock(repo, seat, source, tasks, decisions, causes)
	if err != nil {
		return err
	}
	block += ctxBlock
	wrote := false
	writeBlock := func(section string) error {
		_, err := io.WriteString(stdout, withLongBlockLine(section+block))
		if err == nil {
			wrote = true
		}
		return err
	}
	var unreadErr error
	if seat == "manager" {
		store, closeStore, err := unreadStore(repo)
		if err != nil {
			unreadErr = errors.Join(err, writeBlock(""))
		} else {
			unreadErr = applyUnread(store, seat, source, writeBlock)
			closeStore()
		}
	} else {
		unreadErr = writeBlock("")
	}
	if !wrote {
		return unreadErr
	}
	if source == "clear" {
		return errors.Join(unreadErr, recordRefreshConfirmed(repo, seat))
	}
	return unreadErr
}

// unreadStore opens the repository's ledger for the manager hook's unread
// settings and returns the store with its close function. A package variable so
// a test can pass a failing store.
var unreadStore = func(repo string) (refresher.Ledger, func(), error) {
	l, err := ledgerFor(repo)
	if err != nil {
		return nil, nil, err
	}
	return l, func() { l.Close() }, nil
}

// applyUnread runs the manager seat's unread report step of the SessionStart
// hook through the store l. It reads refresh.<seat>.unread and
// refresh.<seat>.unread-shown, calls write with the section to print before the
// rules (empty when none is shown), and after write returned nil it marks the
// section shown on the clear that printed it or deletes the unread text, the
// carry memory and the shown mark on a clear whose mark is set and on a startup
// whose mark is set. Other sources show nothing and change nothing. A read
// error prints the block as before and returns the error; a failed output write
// returns before any mark or delete.
func applyUnread(l refresher.Ledger, seat, source string, write func(section string) error) error {
	text, _, err := l.Setting(refresher.UnreadKey(seat))
	if err != nil {
		return errors.Join(write(""), fmt.Errorf("unread reports: %w", err))
	}
	_, marked, err := l.Setting(refresher.UnreadShownKey(seat))
	if err != nil {
		return errors.Join(write(""), fmt.Errorf("unread reports: %w", err))
	}
	show := source == "clear" && text != "" && !marked
	section := ""
	if show {
		section = seatblock.UnreadSection(text)
	}
	if err := write(section); err != nil {
		return err
	}
	switch {
	case show:
		at := time.Now().UTC().Format(time.RFC3339Nano)
		if err := l.ReplaceSettings(map[string]string{refresher.UnreadShownKey(seat): at}, nil); err != nil {
			return fmt.Errorf("unread reports: mark shown: %w", err)
		}
	case marked && (source == "clear" || source == "startup"):
		del := []string{refresher.UnreadKey(seat), refresher.UnreadCarryKey(seat), refresher.UnreadShownKey(seat)}
		if err := l.ReplaceSettings(nil, del); err != nil {
			return fmt.Errorf("unread reports: delete: %w", err)
		}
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
// the handoff, the open tickets and the skill line, with the goal line after the
// user language line. The block is at most
// seatblock.BlockLimit bytes unless the handoff alone is larger; the handoff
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
	handoffText := seatblock.HandoffSection(handoff, at, hasHandoff)
	proj := settingsProject(repo)
	skill := fmt.Sprintf("Your skill: anjir2-%s. Continue from the handoff above.\n", proj.Role(seat)) + seatDutyLine(proj, seat)
	userLine := ""
	if seat == "manager" && proj.Language.User != "" {
		userLine = fmt.Sprintf("Answer the user in %s ([language] user in .anjir2/project.toml).\n\n", proj.Language.User)
	}
	goalLine := seatGoalLine(repo)
	// The fixed parts: header, the user language line, the goal line with its
	// blank line, the win line with its blank line, the handoff with its blank
	// line, the blank line after the tickets, and the skill line with the duty
	// line.
	room := seatblock.BlockLimit - len(header) - len(userLine) - len(goalLine) - len(seatblock.WinLine) - 1 -
		len(handoffText) - 1 - 1 - len(skill)

	decisionsText := seatblock.DecisionsSection(decisions, room/2)
	ticketsText := seatblock.TicketsSection(tasks, causes, room-len(decisionsText))
	var b strings.Builder
	b.WriteString(header)
	b.WriteString(userLine)
	b.WriteString(goalLine)
	b.WriteString(decisionsText)
	b.WriteString(seatblock.WinLine)
	b.WriteString("\n")
	b.WriteString(handoffText)
	b.WriteString("\n")
	b.WriteString(ticketsText)
	b.WriteString("\n")
	b.WriteString(skill)
	return b.String(), nil
}

// seatGoalLine returns the GOAL line and its blank line for the seat block,
// with the active goal's computed state, target, set decision and check text.
// With no ledger file or no active goal it returns "". A goal that cannot be
// read gives the one not-readable line instead of hiding the block.
func seatGoalLine(repo string) string {
	l, err := openTurnLedger(repo)
	if err != nil {
		return goalNotReadable(err)
	}
	if l == nil {
		return ""
	}
	defer l.Close()
	g, ok, err := l.ActiveGoal()
	if err != nil {
		return goalNotReadable(err)
	}
	if !ok {
		return ""
	}
	state, err := l.GoalState(g)
	if err != nil {
		return goalNotReadable(err)
	}
	check, err := goalCheckText(l, g)
	if err != nil {
		return goalNotReadable(err)
	}
	return fmt.Sprintf("GOAL %s (%s): %s (D-%d, only the user changes it; check: %s)\n\n",
		ledger.GoalName(g.ID), state, g.Target, g.SetDecision, check)
}

// goalNotReadable is the one-line replacement of the GOAL line when the ledger
// or the goal cannot be read, with its blank line.
func goalNotReadable(err error) string {
	return "GOAL: not readable: " + strings.Join(strings.Fields(err.Error()), " ") + "\n\n"
}

// managerDutyRule is what the manager's duty line adds to the seat's duties: a
// refresh after a compaction or a /clear carries no skill body, so the rule
// that keeps code changes in tickets must be in the block itself (GitHub issue
// #2).
const managerDutyRule = "Every code change goes through anjir2 run; never edit code in this repository or its worktrees yourself."

// seatDutyLine is the duty line under the skill line: "Your duties: " and the
// duties of the seat that fills the role (the project's seat table or the
// built-in seat), and for the manager managerDutyRule. It is empty for a seat
// with no duties other than the manager.
func seatDutyLine(proj config.Project, seat string) string {
	var parts []string
	if s, ok := proj.RoleSeat(seat); ok && strings.TrimSpace(s.Duties) != "" {
		parts = append(parts, "Your duties: "+strings.TrimSpace(s.Duties)+".")
	}
	if seat == "manager" {
		parts = append(parts, managerDutyRule)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " ") + "\n"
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
