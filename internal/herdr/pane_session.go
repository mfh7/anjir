package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// PaneSession is what herdr reports about the agent session of one pane. A
// pane herdr does not know has Exists false and no other field. SessionID is
// set only when herdr knows the agent's session id (agent_session kind "id");
// otherwise it is empty. SessionPath is set only for a Pi session, which herdr
// reports as a path (agent_session agent "pi", kind "path", source
// "herdr:pi"); a Claude session that reports a path leaves it empty. Agent is
// "" when no agent runs in the pane.
//
// Cwd is the directory of the agent process: the `foreground_cwd` field of
// `pane get`, or the `cwd` field when foreground_cwd is empty. ShellCwd is the
// raw `cwd` field, the directory the pane's shell started in, which can differ
// from where the agent runs (the shell may have started elsewhere).
type PaneSession struct {
	Exists      bool
	SessionID   string
	SessionPath string
	Cwd         string
	ShellCwd    string
	Agent       string
	Status      string
	// CanonicalPane is the pane id herdr itself reports for the pane, set
	// together with TerminalID. It is the canonical spelling of an alias or a
	// moved public id, and is empty when herdr does not report the pair.
	CanonicalPane string
	// TerminalID is the opaque terminal id herdr binds to the pane. It is the
	// stable terminal identity a native Pi send is verified against, and is
	// empty when herdr does not report one.
	TerminalID string
}

// PaneSession reads the pane's agent session with `pane get`, a read-only call.
// A pane herdr does not know is reported with Exists false, not as an error.
// Any other herdr failure, or a reply that is not JSON, is an error.
func (c *Client) PaneSession(ctx context.Context, pane string) (PaneSession, error) {
	if pane == "" {
		return PaneSession{}, fmt.Errorf("pane session: empty pane")
	}
	out, err := c.r.Run(ctx, "pane", "get", pane)
	if err != nil {
		if strings.Contains(err.Error(), "pane_not_found") {
			return PaneSession{}, nil
		}
		return PaneSession{}, fmt.Errorf("pane get %s: %w", pane, err)
	}
	var got paneGetReply
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return PaneSession{}, fmt.Errorf("pane get %s: cannot parse herdr reply: %v", pane, err)
	}
	p := got.Result.Pane
	if p.PaneID == "" {
		return PaneSession{}, nil
	}
	ps := PaneSession{
		Exists:   true,
		Cwd:      p.Cwd,
		ShellCwd: p.Cwd,
		Status:   p.AgentStatus,
	}
	// The canonical pane and the terminal id are one metadata pair: an older
	// herdr that reports no terminal id leaves both unknown, and the native
	// proof requires both.
	if p.TerminalID != "" {
		ps.CanonicalPane = p.PaneID
		ps.TerminalID = p.TerminalID
	}
	if p.ForegroundCwd != "" {
		ps.Cwd = p.ForegroundCwd
	}
	if p.Agent != nil {
		ps.Agent = *p.Agent
	}
	if s := p.AgentSession; s != nil {
		switch {
		case s.Kind == "id":
			ps.SessionID = s.Value
		case s.Kind == "path" && s.Agent == "pi" && s.Source == "herdr:pi":
			ps.SessionPath = s.Value
		}
	}
	return ps, nil
}
