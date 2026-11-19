package deliver

import (
	"context"
	"fmt"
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

// deriveClaudeSocket returns the messaging socket of the Claude session in the
// pane, or the reason it cannot be proven to be the seat's own.
//
// The naming is Claude Code's internal convention, not a documented API: the
// socket of a session is <ClaudeSocketDir>/<claude pid>.sock, and herdr reports
// the pane's foreground processes. Observed on macOS; Linux is unverified.
func deriveClaudeSocket(ctx context.Context, p Panes, t Target) (string, string) {
	pl, ok := p.(processLister)
	if !ok {
		return "", "this client cannot report the pane's processes"
	}
	info, err := pl.ProcessInfo(ctx, t.Pane)
	if err != nil {
		return "", "herdr could not read the pane's processes: " + err.Error()
	}
	var claude []herdr.ForegroundProc
	for _, f := range info.Foreground {
		if f.Name == "claude" || f.Argv0 == "claude" {
			claude = append(claude, f)
		}
	}
	switch len(claude) {
	case 0:
		return "", "the pane has no claude process in the foreground"
	case 1:
	default:
		return "", fmt.Sprintf("the pane has %d claude processes in the foreground, want one", len(claude))
	}
	pid := claude[0].PID
	if pid <= 0 {
		return "", "herdr reports no valid pid for the claude process"
	}
	path := filepath.Join(ClaudeSocketDir, fmt.Sprintf("%d.sock", pid))
	if err := checkPrivateDir(ClaudeSocketDir, "the Claude socket directory"); err != nil {
		return "", err.Error()
	}
	if err := checkPrivateSocket(path, "the Claude socket"); err != nil {
		return "", err.Error()
	}
	return path, ""
}

// claudeCure is the remedy a fallback names when the seat's Claude socket is
// missing or stale: a session that has not written the binding yet gets one
// after a /compact or a restart.
func claudeCure(seat string) string {
	return fmt.Sprintf("(run /compact in the %s pane, or restart its claude session)", seat)
}
