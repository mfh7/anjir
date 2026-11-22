package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/config"
)

// userPromptInput is the part of the Claude Code UserPromptSubmit hook JSON this
// command reads.
type userPromptInput struct {
	SessionID string `json:"session_id"`
}

// The three lines the hook prints, one per seat and case. The seat language is
// never empty after a successful load: config gives it the built-in default.
const (
	userPromptManagerLine   = "Answer the user in %s ([language] user); write to other seats and files in %s ([language] seats).\n"
	userPromptSeatsLine     = "Write to other seats and files in %s ([language] seats).\n"
	userPromptArchitectLine = "Write in %s ([language] seats); quote the user's words verbatim.\n"
)

// UserPromptContext is the Claude Code UserPromptSubmit hook (the command `anjir2
// event user-prompt`, hook JSON on stdin). At every message the user sends, the
// manager seat gets one line with the user language and the seat language, and
// the architect seat one line with the seat language; every other session gets
// nothing. The line goes to stdout, which Claude Code adds to the context of the turn,
// so a long session keeps the language in every line the user sees.
//
// It fails open: an empty repository, a session that is no seat, a missing
// project.toml, unreadable stdin and JSON that does not parse print nothing and
// return nil. Only a broken project.toml and a ledger the lookup cannot read are
// errors; the command line prints them and exits 0.
//
// It writes nothing else: no setting, no event and no file. The read-only ledger
// it opens is closed before the return.
func (a *App) UserPromptContext(ctx context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	if repo == "" {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(stdin, sessionStartStdinLimit))
	if err != nil {
		return nil
	}
	var in userPromptInput
	if json.Unmarshal(data, &in) != nil {
		return nil
	}
	// Every seat runs in a herdr pane: without one no session in this
	// repository is a seat, and a plain session pays no herdr call per prompt.
	if os.Getenv("HERDR_PANE_ID") == "" {
		return nil
	}
	seat, err := preToolUseSeat(repo, func() string { return a.sessionPane(ctx, repo, in.SessionID) })
	if err != nil || seat == "" {
		return err
	}
	// A repository with no project.toml has no language: nothing, no error.
	if _, err := os.Stat(filepath.Join(repo, config.StateDir, "project.toml")); os.IsNotExist(err) {
		return nil
	}
	p, _, err := config.LoadForRead(repo)
	if err != nil {
		return err
	}
	line := userPromptLine(seat, p.Language)
	if line == "" {
		return nil
	}
	_, err = io.WriteString(stdout, line)
	return err
}

// userPromptLine is the one line a seat gets back, and "" for any other seat.
func userPromptLine(seat string, lang config.Language) string {
	switch seat {
	case "manager":
		if lang.User != "" {
			return fmt.Sprintf(userPromptManagerLine, lang.User, lang.Seats)
		}
		return fmt.Sprintf(userPromptSeatsLine, lang.Seats)
	case "architect":
		return fmt.Sprintf(userPromptArchitectLine, lang.Seats)
	}
	return ""
}
