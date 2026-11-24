package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ProcessInfo is what herdr reports about the processes of one pane: the
// shell's pid and the processes in the pane's foreground process group. A pane
// herdr does not know has the zero value.
type ProcessInfo struct {
	ShellPID   int
	Foreground []ForegroundProc
	// PaneID is the canonical pane id herdr reports with the process list. It
	// resolves an alias or a moved public id to the pane the processes belong
	// to, and is empty when herdr does not report it.
	PaneID string
}

// ForegroundProc is one process of the pane's foreground process group.
type ForegroundProc struct {
	PID          int
	Name, Argv0  string
	Cmdline, Cwd string
}

// processInfoReply is the JSON herdr returns for `pane process-info`.
type processInfoReply struct {
	Result struct {
		ProcessInfo struct {
			ShellPID   int    `json:"shell_pid"`
			PaneID     string `json:"pane_id"`
			Foreground []struct {
				PID     int    `json:"pid"`
				Name    string `json:"name"`
				Argv0   string `json:"argv0"`
				Cmdline string `json:"cmdline"`
				Cwd     string `json:"cwd"`
			} `json:"foreground_processes"`
		} `json:"process_info"`
	} `json:"result"`
}

// ProcessInfo reads the pane's processes with `pane process-info --pane`, a
// read-only call. A pane herdr does not know is reported as the zero
// ProcessInfo, not as an error. Any other herdr failure, or a reply that is
// not JSON, is an error.
func (c *Client) ProcessInfo(ctx context.Context, pane string) (ProcessInfo, error) {
	if pane == "" {
		return ProcessInfo{}, fmt.Errorf("process info: empty pane")
	}
	out, err := c.r.Run(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		if strings.Contains(err.Error(), "pane_not_found") {
			return ProcessInfo{}, nil
		}
		return ProcessInfo{}, fmt.Errorf("pane process-info %s: %w", pane, err)
	}
	var got processInfoReply
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return ProcessInfo{}, fmt.Errorf("pane process-info %s: cannot parse herdr reply: %v", pane, err)
	}
	pi := got.Result.ProcessInfo
	info := ProcessInfo{ShellPID: pi.ShellPID, PaneID: pi.PaneID}
	for _, f := range pi.Foreground {
		info.Foreground = append(info.Foreground, ForegroundProc{
			PID:     f.PID,
			Name:    f.Name,
			Argv0:   f.Argv0,
			Cmdline: f.Cmdline,
			Cwd:     f.Cwd,
		})
	}
	return info, nil
}
