package herdr

import (
	"context"
	"encoding/json"
	"fmt"
)

// PanesWithSession returns the ids of the panes whose agent session id (the
// agent_session of kind "id") equals session, in the order `pane list` reports
// them. It is a read-only call. An empty session, a herdr failure or a reply
// that is not JSON is an error; no pane carrying the session is an empty result.
func (c *Client) PanesWithSession(ctx context.Context, session string) ([]string, error) {
	if session == "" {
		return nil, fmt.Errorf("panes with session: empty session")
	}
	out, err := c.r.Run(ctx, "pane", "list")
	if err != nil {
		return nil, fmt.Errorf("pane list: %w", err)
	}
	var got struct {
		Result struct {
			Panes []struct {
				PaneID       string `json:"pane_id"`
				AgentSession *struct {
					Kind  string `json:"kind"`
					Value string `json:"value"`
				} `json:"agent_session"`
			} `json:"panes"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return nil, fmt.Errorf("pane list: cannot parse herdr reply: %v", err)
	}
	var panes []string
	for _, p := range got.Result.Panes {
		if s := p.AgentSession; p.PaneID != "" && s != nil && s.Kind == "id" && s.Value == session {
			panes = append(panes, p.PaneID)
		}
	}
	return panes, nil
}
