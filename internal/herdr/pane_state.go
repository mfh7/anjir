package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PaneState is what herdr reports about one pane: whether it exists, whether
// an agent runs in it, and the agent's status ("working", "idle", "blocked",
// ...). A pane herdr does not know has Exists false and no status.
type PaneState struct {
	Exists   bool
	HasAgent bool
	Status   string
	// Focused is true when herdr shows this pane as the focused one. A reply
	// without the field is not focused.
	Focused bool
}

// paneGetReply is the subset of herdr's `pane get` reply a pane state and a
// pane session read.
type paneGetReply struct {
	Result struct {
		Pane struct {
			PaneID        string  `json:"pane_id"`
			TerminalID    string  `json:"terminal_id"`
			AgentStatus   string  `json:"agent_status"`
			Focused       bool    `json:"focused"`
			Agent         *string `json:"agent"`
			Cwd           string  `json:"cwd"`
			ForegroundCwd string  `json:"foreground_cwd"`
			AgentSession  *struct {
				Agent  string `json:"agent"`
				Kind   string `json:"kind"`
				Source string `json:"source"`
				Value  string `json:"value"`
			} `json:"agent_session"`
		} `json:"pane"`
	} `json:"result"`
}

// PaneState reads the pane's state with `pane get`. A pane herdr does not know
// is reported as not existing, not as an error: a closed pane is a fact the
// caller acts on. Any other herdr failure is an error.
func (c *Client) PaneState(ctx context.Context, pane string) (PaneState, error) {
	if pane == "" {
		return PaneState{}, fmt.Errorf("pane state: empty pane")
	}
	out, err := c.r.Run(ctx, "pane", "get", pane)
	if err != nil {
		if strings.Contains(err.Error(), "pane_not_found") {
			return PaneState{}, nil
		}
		return PaneState{}, fmt.Errorf("pane get %s: %w", pane, err)
	}
	var got paneGetReply
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return PaneState{}, fmt.Errorf("pane get %s: cannot parse herdr reply: %v", pane, err)
	}
	p := got.Result.Pane
	if p.PaneID == "" {
		return PaneState{}, nil
	}
	st := PaneState{Exists: true, Status: p.AgentStatus, Focused: p.Focused}
	if p.Agent != nil && *p.Agent != "" {
		st.HasAgent = true
	}
	if st.Status == "" {
		st.Status = "unknown"
	}
	return st, nil
}

// PaneAlive reports whether pane still exists and holds an agent: a resume
// waits on that agent's report, so a pane herdr does not know, a pane with no
// agent, and a herdr failure all read as not alive. It never launches anything.
func (c *Client) PaneAlive(ctx context.Context, pane string) bool {
	st, err := c.PaneState(ctx, pane)
	return err == nil && st.Exists && st.HasAgent
}

// WaitsForInput reports whether an agent with this status waits for input. An
// agent waits when its status is idle or done: herdr says done for a finished
// turn in a pane that is not focused, so done is idle for every check that
// asks whether an agent can take input.
func WaitsForInput(status string) bool {
	return status == "idle" || status == "done"
}
