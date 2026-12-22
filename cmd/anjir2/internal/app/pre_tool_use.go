package app

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// preToolUseDenyReason is the reason the model gets back when the manager seat
// tries to open a pick-list menu while work runs: the rule, and the open
// decision, whose desktop notification reaches the user outside the chat.
const preToolUseDenyReason = `anjir2: the manager seat does not open a menu for the user while a task runs or a wait mark holds. Record the question with anjir2 decision add "<question>" --open instead, so the user gets a desktop notification: every option with its pro and con, then your recommendation.`

// preToolUseArchitectReason is the reason for the architect seat: its question
// may be answered in the ledger already, and the user reads it through the
// manager.
const preToolUseArchitectReason = `anjir2: the architect seat does not open a menu for the user while a task runs or a wait mark holds. Look first whether the ledger already holds the answer: anjir2 decision ls. If it does not, record the question with anjir2 decision add "<question>" --open and tell the manager with anjir2 say --to manager --from architect "<text>".`

// preToolUseInput is the part of the Claude Code PreToolUse hook JSON this
// command reads.
type preToolUseInput struct {
	SessionID string          `json:"session_id"`
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

// preToolUseOutput is the hook output that denies one tool call. Claude Code
// reads the decision, blocks the call and shows the reason to the model.
type preToolUseOutput struct {
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

// PreToolUseDecision answers the Claude Code PreToolUse hook of the manager and
// architect seats (the command `anjir2 event pre-tool-use`, hook JSON on stdin).
// It denies the pick-list question tool for these two seats, and only while
// something runs (managerBusy), and it denies the manager's file edits into the
// repository or its worktrees at any time (managerEditDecision), in one write
// to stdout. It fails open: every other session, an idle repository, and every
// error print nothing.
//
// It writes nothing, and it never creates a ledger: the read-only ledger it
// opens is closed before the return. Errors are returned for the command line,
// which prints them and exits 0.
func (a *App) PreToolUseDecision(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	if repo == "" {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(stdin, sessionStartStdinLimit))
	if err != nil {
		return nil
	}
	var in preToolUseInput
	if json.Unmarshal(data, &in) != nil {
		return nil
	}
	target, edit := editTarget(in)
	if in.ToolName != "AskUserQuestion" && !edit {
		return nil
	}
	// Every seat runs in a herdr pane: without one no session is a seat, and a
	// plain session pays no herdr call per tool call.
	if os.Getenv("HERDR_PANE_ID") == "" {
		return nil
	}
	resolve := func() string { return a.hookPane(ctx, repo, in.SessionID) }
	if edit {
		return managerEditDecision(ctx, repo, target, resolve, stdout)
	}
	reason, err := preToolUseMenuReason(repo, time.Now(), resolve)
	if err != nil || reason == "" {
		return err
	}
	decision, err := denyJSON(reason)
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, decision)
	return err
}

// preToolUseMenuReason opens the existing ledger read-only and returns why the
// seat of the pane resolve names opens no menu now: the manager's or the
// architect's reason while something runs (managerBusy), else "". A missing
// ledger is no seat and no error, so nothing is created and resolve is not
// called.
func preToolUseMenuReason(repo string, now time.Time, resolve func() string) (string, error) {
	l, err := openTurnLedger(repo)
	if err != nil || l == nil {
		return "", err
	}
	defer l.Close()
	seat, err := seatOfPane(l, resolve())
	if err != nil || seat == "" {
		return "", err
	}
	busy, err := managerBusy(l, settingsProject(repo).Role(config.RoleManager), now)
	if err != nil || !busy {
		return "", err
	}
	if seat == "architect" {
		return preToolUseArchitectReason, nil
	}
	return preToolUseDenyReason, nil
}

// managerBusy reports whether something runs: a task that is open, working or
// in review (the watchdog's OpenTasks), or a manager wait-until mark whose time
// is still ahead (the watchdog's observeWaitUntil). The all-idle row's other
// holds, an open decision and a focused manager pane, are not work that runs. seat is the manager seat's name; an empty one has no
// mark. A stopped, ready, done or closed task is not running.
func managerBusy(l *ledger.Ledger, seat string, now time.Time) (bool, error) {
	tasks, err := l.Tasks()
	if err != nil {
		return false, err
	}
	for _, t := range tasks {
		switch t.Status {
		case "open", "working", "review":
			return true, nil
		}
	}
	if seat == "" {
		return false, nil
	}
	value, _, err := l.Setting(board.WaitUntilKey(seat))
	if err != nil {
		return false, err
	}
	until, _, ok := board.ParseWaitUntil(value)
	return ok && now.Before(until), nil
}

// preToolUseSeat opens the existing ledger read-only and returns the seat of
// the pane resolve names. A missing ledger is no seat and no error, so nothing
// is created and resolve is not called.
func preToolUseSeat(repo string, resolve func() string) (string, error) {
	l, err := openTurnLedger(repo)
	if err != nil {
		return "", err
	}
	if l == nil {
		return "", nil
	}
	defer l.Close()
	return seatOfPane(l, resolve())
}

// denyJSON is the one-line hook output that denies the call with reason, with a
// newline.
func denyJSON(reason string) (string, error) {
	var out preToolUseOutput
	out.HookSpecificOutput.HookEventName = "PreToolUse"
	out.HookSpecificOutput.PermissionDecision = "deny"
	out.HookSpecificOutput.PermissionDecisionReason = reason
	data, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}
