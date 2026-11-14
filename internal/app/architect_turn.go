package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/architect"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// managerTurnStdinLimit bounds the Stop hook JSON read from stdin. Claude
	// Code writes one JSON object on stdin; anything larger is not a turn.
	managerTurnStdinLimit = 1 << 20
	// managerTurnRunes is the most runes of the message forwarded.
	managerTurnRunes = 500
	// managerTurnTimeout bounds the send to the architect pane, so a hung
	// herdr cannot hold the hook (and with it the manager's turn) open.
	managerTurnTimeout = 5 * time.Second
)

// architectPaneKey is the ledger setting that names the architect pane. The
// architect package owns the name; app reads the same setting.
const architectPaneKey = architect.PaneKey

// managerPaneKey is the ledger setting that remembers the manager pane id,
// stored by Run from HERDR_PANE_ID. The watchdog loop reads the same setting;
// app passes the name in, so there is one definition.
const managerPaneKey = "manager.pane"

// managerTurnInput is the part of the Claude Code Stop hook JSON this command
// reads. The hook also sends transcript_path and more; they are ignored. The
// session_id finds the session's pane (sessionPane); that pane decides whether
// the turn belongs to the manager.
type managerTurnInput struct {
	SessionID            string `json:"session_id"`
	StopHookActive       bool   `json:"stop_hook_active"`
	LastAssistantMessage string `json:"last_assistant_message"`
}

// managerTurnSender returns the pane sender ForwardManagerTurn sends through:
// the same herdr client, and so the same Notify, the event feed uses. It is a
// variable so a test can record the sends without a herdr.
var managerTurnSender = func(a *App, repo string) architect.Notifier { return a.herdrClient(repo) }

// ForwardManagerTurn forwards one finished manager turn to the architect pane.
// The manager's Claude profile runs it from a Stop hook: `anjir2 event
// manager-turn` with the hook JSON on stdin.
//
// It does nothing, and returns nil, when the JSON does not parse,
// stop_hook_active is true (Claude is already continuing because of a stop
// hook), last_assistant_message is missing or blank, the setting architect.pane
// is not set, the session's pane (sessionPane: the pane herdr says carries the
// hook's session_id, else HERDR_PANE_ID) is empty or is not the ledger setting
// manager.pane (so only the manager session forwards: the architect's own turns and every
// other Claude session in the same profile are ignored), the repository is
// empty, or the repository has no ledger.
//
// When every rule passes it sends "manager turn: " plus the message with its
// line breaks flattened and cut to 500 runes (with an ellipsis when cut) to
// the architect pane, split with the event feed's architect.SplitMessage, under a 5
// second timeout. It writes no ledger row: events.task is a required foreign
// key, so a turn has no row to belong to. A send error is returned.
func (a *App) ForwardManagerTurn(ctx context.Context, repo string, stdin io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(stdin, managerTurnStdinLimit))
	if err != nil {
		return err
	}
	var in managerTurnInput
	if err := json.Unmarshal(data, &in); err != nil {
		return nil
	}
	if in.StopHookActive || strings.TrimSpace(in.LastAssistantMessage) == "" {
		return nil
	}
	if repo == "" {
		return nil
	}
	l, err := openTurnLedger(repo)
	if err != nil {
		return err
	}
	if l == nil {
		return nil
	}
	defer l.Close()

	pane, ok, err := l.Setting(architectPaneKey)
	if err != nil {
		return err
	}
	if !ok || pane == "" {
		return nil
	}
	manager, ok, err := l.Setting(managerPaneKey)
	if err != nil {
		return err
	}
	if !ok || manager == "" || a.sessionPane(ctx, repo, in.SessionID) != manager {
		return nil
	}

	text := managerTurnText(in.LastAssistantMessage)
	sendCtx, cancel := context.WithTimeout(ctx, managerTurnTimeout)
	defer cancel()
	for _, part := range architect.SplitMessage(text, architect.MaxMessageRunes) {
		if err := managerTurnSender(a, repo).Notify(sendCtx, pane, part); err != nil {
			return err
		}
	}
	return nil
}

// openTurnLedger opens the repository's ledger read-only. It returns a nil
// ledger and a nil error when there is no ledger (or no .anjir2 folder) to
// read: the hook does nothing then, and it must never create one.
func openTurnLedger(repo string) (*ledger.Ledger, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return ledger.OpenReadOnly(path)
}

// managerTurnText is the line the architect pane gets: the prefix, then the
// message with its line breaks flattened to spaces and cut to managerTurnRunes
// with an ellipsis when it was cut.
func managerTurnText(message string) string {
	line := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(message)
	if runes := []rune(line); len(runes) > managerTurnRunes {
		line = string(runes[:managerTurnRunes]) + "…"
	}
	return "manager turn: " + line
}
