package deliver

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// ClaudeSocketDir is the directory Claude Code keeps its session messaging
// sockets in, one <pid>.sock per session process. Only tests change it.
var ClaudeSocketDir = "/tmp/cc-socks"

// processLister is the optional part of Panes the derive needs; a client
// without it never derives.
type processLister interface {
	ProcessInfo(ctx context.Context, pane string) (herdr.ProcessInfo, error)
}

// socketCause is why the derive could not prove the pane's socket. The cure a
// refusal names follows from it; no cure is ever read back out of the Why text.
type socketCause int

const (
	// causeNone is the derived socket.
	causeNone socketCause = iota
	// causeNoProcess and causeManyProcess: the pane holds zero or more than one
	// claude process, so one session is what the user has to start.
	causeNoProcess
	causeManyProcess
	// causeNoSocket: the session has not written its socket under
	// ClaudeSocketDir, so a restart writes it.
	causeNoSocket
	// causeOther names no cure of its own; the Why alone carries the cause.
	causeOther
)

// deriveClaudeSocket returns the messaging socket of the Claude session in the
// pane, the cause when it cannot be proven to be the seat's own, and the reason.
//
// The naming is Claude Code's internal convention, not a documented API: the
// socket of a session is <ClaudeSocketDir>/<claude pid>.sock, and herdr reports
// the pane's foreground processes. Observed on macOS; Linux is unverified.
func deriveClaudeSocket(ctx context.Context, p Panes, t Target) (string, socketCause, string) {
	pl, ok := p.(processLister)
	if !ok {
		return "", causeOther, "this client cannot report the pane's processes"
	}
	info, err := pl.ProcessInfo(ctx, t.Pane)
	if err != nil {
		return "", causeOther, "herdr could not read the pane's processes: " + err.Error()
	}
	var claude []herdr.ForegroundProc
	for _, f := range info.Foreground {
		if f.Name == "claude" || f.Argv0 == "claude" {
			claude = append(claude, f)
		}
	}
	switch len(claude) {
	case 0:
		return "", causeNoProcess, "the pane has no claude process in the foreground"
	case 1:
	default:
		return "", causeManyProcess, fmt.Sprintf("the pane has %d claude processes in the foreground, want one", len(claude))
	}
	pid := claude[0].PID
	if pid <= 0 {
		return "", causeOther, "herdr reports no valid pid for the claude process"
	}
	path := filepath.Join(ClaudeSocketDir, fmt.Sprintf("%d.sock", pid))
	if err := checkPrivateDir(ClaudeSocketDir, "the Claude socket directory"); err != nil {
		return "", causeOther, err.Error()
	}
	if err := checkPrivateSocket(path, "the Claude socket"); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", causeNoSocket, err.Error()
		}
		return "", causeOther, err.Error()
	}
	return path, causeNone, ""
}

// claudeCure is the remedy a refusal names for its cause, or "" when only the
// Why helps.
func claudeCure(cause socketCause, seat string) string {
	switch cause {
	case causeNoProcess, causeManyProcess:
		return fmt.Sprintf("(start one claude session in the %s pane)", seat)
	case causeNoSocket:
		return fmt.Sprintf("(restart the claude session in the %s pane)", seat)
	}
	return ""
}

// paneSessionCause is why the pane session is not a provable Claude session.
// Only a pane with no session id takes a cure: herdr's agent integration records
// that id. The reason text is never matched.
type paneSessionCause int

const (
	// paneSessionNone is the provable Claude session.
	paneSessionNone paneSessionCause = iota
	// paneSessionNoID: the pane is a Claude session herdr does not bind.
	paneSessionNoID
	// paneSessionReadError, paneSessionUnknown and paneSessionOtherAgent name
	// no cure of their own; the Why alone carries the cause.
	paneSessionReadError
	paneSessionUnknown
	paneSessionOtherAgent
)

// claudeSessionCure is the remedy the pane session blocker names for its cause,
// or "" when only the Why helps.
func claudeSessionCure(cause paneSessionCause, seat string) string {
	if cause != paneSessionNoID {
		return ""
	}
	return fmt.Sprintf("(run `herdr integration install claude`, then restart the claude session in the %s pane)", seat)
}
