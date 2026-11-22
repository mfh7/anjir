package app

import (
	"context"
	"encoding/json"
	"io"
	"os"
)

// preToolUseDenyReason is the reason the model gets back when the manager seat
// tries to open a pick-list menu: the rule, and what to do instead.
const preToolUseDenyReason = "anjir2: the manager seat does not open a menu for the user. Ask in plain text instead: every option with its pro and con, then your recommendation."

// preToolUseInput is the part of the Claude Code PreToolUse hook JSON this
// command reads.
type preToolUseInput struct {
	SessionID string `json:"session_id"`
	ToolName  string `json:"tool_name"`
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

// PreToolUseDecision answers the Claude Code PreToolUse hook of the manager's
// menu (the command `anjir2 event pre-tool-use`, hook JSON on stdin). It denies
// the pick-list question tool for the manager seat only, in one write to
// stdout, and fails open: every other session, and every error, prints nothing.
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
	if in.ToolName != "AskUserQuestion" {
		return nil
	}
	if in.SessionID == "" && os.Getenv("HERDR_PANE_ID") == "" {
		return nil
	}
	seat, err := preToolUseSeat(repo, func() string { return a.sessionPane(ctx, repo, in.SessionID) })
	if err != nil || seat != "manager" {
		return err
	}
	decision, err := denyJSON()
	if err != nil {
		return err
	}
	_, err = io.WriteString(stdout, decision)
	return err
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

// denyJSON is the one-line hook output that denies the call, with a newline.
func denyJSON() (string, error) {
	var out preToolUseOutput
	out.HookSpecificOutput.HookEventName = "PreToolUse"
	out.HookSpecificOutput.PermissionDecision = "deny"
	out.HookSpecificOutput.PermissionDecisionReason = preToolUseDenyReason
	data, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}
