package herdr

import (
	"context"
	"testing"
)

// TestPaneSessionPiPath: only the Pi shape fills SessionPath; a Claude path
// stays empty and a Pi path never reads as a session id.
func TestPaneSessionPiPath(t *testing.T) {
	tests := []struct {
		name      string
		paneAgent string
		session   string
		want      PaneSession
	}{
		{
			name:      "pi path",
			paneAgent: "pi",
			session:   `{"agent":"pi","kind":"path","source":"herdr:pi","value":"/Users/x/.pi/sessions/s.jsonl"}`,
			want:      PaneSession{Exists: true, Agent: "pi", SessionPath: "/Users/x/.pi/sessions/s.jsonl", Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "idle"},
		},
		{
			name:      "pi id is not a path",
			paneAgent: "pi",
			session:   `{"agent":"pi","kind":"id","source":"herdr:pi","value":"sess-1"}`,
			want:      PaneSession{Exists: true, Agent: "pi", SessionID: "sess-1", Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "idle"},
		},
		{
			name:      "claude path is not a pi path",
			paneAgent: "claude",
			session:   `{"agent":"claude","kind":"path","source":"herdr:claude","value":"/Users/x/.claude/projects/p/s.jsonl"}`,
			want:      PaneSession{Exists: true, Agent: "claude", Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "idle"},
		},
		{
			name:      "pi path from another source is not trusted",
			paneAgent: "pi",
			session:   `{"agent":"pi","kind":"path","source":"other","value":"/Users/x/s.jsonl"}`,
			want:      PaneSession{Exists: true, Agent: "pi", Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "idle"},
		},
		{
			name:      "path of another agent is not a pi path",
			paneAgent: "pi",
			session:   `{"agent":"codex","kind":"path","source":"herdr:pi","value":"/Users/x/s.jsonl"}`,
			want:      PaneSession{Exists: true, Agent: "pi", Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "idle"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reply := `{"result":{"pane":{"agent":"` + tt.paneAgent + `","agent_session":` + tt.session +
				`,"agent_status":"idle","cwd":"/Users/x/proj","pane_id":"w8:p1"}}}`
			r := &paneStateRunner{out: reply}
			got, err := New(r).PaneSession(context.Background(), "w8:p1")
			if err != nil {
				t.Fatalf("PaneSession: %v", err)
			}
			if got != tt.want {
				t.Fatalf("PaneSession = %+v, want %+v", got, tt.want)
			}
		})
	}
}
