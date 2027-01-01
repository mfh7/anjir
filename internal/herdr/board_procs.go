package herdr

import (
	"context"
	"encoding/json"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// boardInfo is the part of a pane process-info reply the board readers use:
// the pid of the pane's shell and the pane's foreground processes.
type boardInfo struct {
	ShellPID   int
	Foreground []processRef
}

// parseBoardInfo reads a pane process-info reply. ok is false when the reply
// is not JSON or carries no process_info.
func parseBoardInfo(out string) (info boardInfo, ok bool) {
	var reply struct {
		Result struct {
			ProcessInfo *struct {
				ShellPID   int          `json:"shell_pid"`
				Foreground []processRef `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil || reply.Result.ProcessInfo == nil {
		return boardInfo{}, false
	}
	return boardInfo{
		ShellPID:   reply.Result.ProcessInfo.ShellPID,
		Foreground: reply.Result.ProcessInfo.Foreground,
	}, true
}

// foregroundIsShell reports whether the pane's foreground is its own shell:
// every foreground process has the shell's pid, or the list is empty.
func (b boardInfo) foregroundIsShell() bool {
	for _, p := range b.Foreground {
		if p.PID != b.ShellPID {
			return false
		}
	}
	return true
}

// listProcs asks the client's process lister. A client made without the lister
// falls back to the real list.
func (c *Client) listProcs(ctx context.Context) ([]proc.Proc, error) {
	if c.lister == nil {
		return proc.List(ctx, proc.ExecRunner)
	}
	return c.lister(ctx)
}

// boardBelowShell reports whether a process below shellPID is the board
// command by the strict board rule, with each command line split with the
// Windows reading. repoArg is the board's --repo value, or "".
func boardBelowShell(all []proc.Proc, shellPID int) (repoArg string, ok bool) {
	for _, p := range proc.Descendants(all, shellPID) {
		words, err := cmdline.Words(cmdline.Windows, p.Command)
		if err != nil {
			continue
		}
		if repo, isBoard := boardStrictArgv(words, cmdline.Windows); isBoard {
			return repo, true
		}
	}
	return "", false
}
