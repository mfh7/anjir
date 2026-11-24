package herdr

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// TestPaneSessionTerminalBinding: pane get carries the canonical pane and the
// terminal id next to the session binding, an absent field stays empty, and the
// read issues no second herdr command.
func TestPaneSessionTerminalBinding(t *testing.T) {
	reply := `{"result":{"pane":{"agent":"pi","agent_session":{"agent":"pi","kind":"path","source":"herdr:pi","value":"/Users/x/.pi/sessions/s.jsonl"},"agent_status":"idle","cwd":"/Users/x/proj","pane_id":"w8:pEX","terminal_id":"term_66011ee2cf8391f4"}}}`
	r := &paneStateRunner{out: reply}
	got, err := New(r).PaneSession(context.Background(), "wC:p1")
	if err != nil {
		t.Fatalf("PaneSession: %v", err)
	}
	if got.CanonicalPane != "w8:pEX" || got.TerminalID != "term_66011ee2cf8391f4" {
		t.Fatalf("PaneSession = %+v, want the canonical pane and terminal", got)
	}
	if got.SessionPath != "/Users/x/.pi/sessions/s.jsonl" || got.Agent != "pi" {
		t.Fatalf("PaneSession = %+v, want the unchanged path and agent", got)
	}
	if !reflect.DeepEqual(r.args, []string{"pane", "get", "wC:p1"}) {
		t.Fatalf("args = %v, want the one pane get and no process command", r.args)
	}

	// A reply without the terminal id leaves the pair unknown, and an unknown
	// pane has none either.
	r = &paneStateRunner{out: `{"result":{"pane":{"agent":"pi","agent_session":{"agent":"pi","kind":"path","source":"herdr:pi","value":"/Users/x/s.jsonl"},"cwd":"/Users/x/proj","pane_id":"w8:pEX"}}}`}
	got, err = New(r).PaneSession(context.Background(), "w8:pEX")
	if err != nil {
		t.Fatalf("PaneSession: %v", err)
	}
	if got.CanonicalPane != "" || got.TerminalID != "" {
		t.Fatalf("PaneSession = %+v, want the pair unknown without a terminal id", got)
	}
	if got, err := New(&paneStateRunner{err: errors.New("herdr: pane_not_found")}).PaneSession(context.Background(), "gone"); err != nil || got.Exists || got.CanonicalPane != "" || got.TerminalID != "" {
		t.Fatalf("unknown pane = %+v, %v; want the zero value", got, err)
	}
}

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
