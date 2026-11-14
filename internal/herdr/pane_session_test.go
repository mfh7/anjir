package herdr

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// TestPaneSession checks the agent session read from `pane get`: a session id
// herdr knows, a pane with no agent_session, a session that is a path rather
// than an id, a pane herdr does not know, and the failures that are errors.
func TestPaneSession(t *testing.T) {
	const realReply = `{"id":"cli:pane:get","result":{"pane":{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"1c63d2a3-dc0b-45d0-b789-b8929dce97b6"},"agent_status":"idle","cwd":"/Users/x/proj","pane_id":"w8:p1"}}}`
	tests := []struct {
		name    string
		pane    string
		reply   string
		err     error
		want    PaneSession
		wantErr bool
	}{
		{
			name:  "real reply with session id",
			pane:  "w8:p1",
			reply: realReply,
			want: PaneSession{
				Exists:    true,
				SessionID: "1c63d2a3-dc0b-45d0-b789-b8929dce97b6",
				Cwd:       "/Users/x/proj",
				ShellCwd:  "/Users/x/proj",
				Agent:     "claude",
				Status:    "idle",
			},
		},
		{
			name:  "no agent_session gives no session id",
			pane:  "w8:p1",
			reply: `{"result":{"pane":{"agent":"claude","agent_status":"working","cwd":"/Users/x/proj","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Agent: "claude", Status: "working"},
		},
		{
			name:  "agent_session kind path gives no session id",
			pane:  "w8:p1",
			reply: `{"result":{"pane":{"agent":"claude","agent_session":{"agent":"claude","kind":"path","source":"herdr:claude","value":"/Users/x/.claude/projects/p/s.jsonl"},"agent_status":"idle","cwd":"/Users/x/proj","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Agent: "claude", Status: "idle"},
		},
		{
			name:  "null agent is empty",
			pane:  "w8:p1",
			reply: `{"result":{"pane":{"agent":null,"agent_session":null,"agent_status":"unknown","cwd":"/Users/x/proj","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/proj", ShellCwd: "/Users/x/proj", Status: "unknown"},
		},
		{
			name: "pane not found is not an error",
			pane: "gone",
			err:  errors.New("herdr: pane_not_found"),
			want: PaneSession{},
		},
		{name: "other herdr failure is an error", pane: "w8:p1", err: errors.New("socket closed"), wantErr: true},
		{name: "invalid JSON is an error", pane: "w8:p1", reply: "not json", wantErr: true},
		{name: "empty pane is an error", pane: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &paneStateRunner{out: tc.reply, err: tc.err}
			got, err := New(r).PaneSession(context.Background(), tc.pane)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("PaneSession = %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("PaneSession: %v", err)
			}
			if got != tc.want {
				t.Fatalf("PaneSession = %+v, want %+v", got, tc.want)
			}
			if tc.pane != "" && !reflect.DeepEqual(r.args, []string{"pane", "get", tc.pane}) {
				t.Fatalf("args = %v, want pane get %s", r.args, tc.pane)
			}
		})
	}
}

// TestPaneSessionCwd checks which directory PaneSession.Cwd names: the
// foreground_cwd of the agent process, falling back to cwd when it is absent
// or empty, while ShellCwd always carries the raw cwd field.
func TestPaneSessionCwd(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		want  PaneSession
	}{
		{
			name:  "both fields equal",
			reply: `{"result":{"pane":{"agent":"claude","agent_status":"idle","cwd":"/Users/x/a","foreground_cwd":"/Users/x/a","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/a", ShellCwd: "/Users/x/a", Agent: "claude", Status: "idle"},
		},
		{
			name:  "fields differ: Cwd is foreground_cwd, ShellCwd is cwd",
			reply: `{"result":{"pane":{"agent":"claude","agent_status":"idle","cwd":"/Users/x/accept-m3/repo","foreground_cwd":"/Users/x/VSCode/anjir2","pane_id":"w8:pEX"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/VSCode/anjir2", ShellCwd: "/Users/x/accept-m3/repo", Agent: "claude", Status: "idle"},
		},
		{
			name:  "foreground_cwd absent: Cwd is cwd",
			reply: `{"result":{"pane":{"agent":"claude","agent_status":"idle","cwd":"/Users/x/a","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/a", ShellCwd: "/Users/x/a", Agent: "claude", Status: "idle"},
		},
		{
			name:  "foreground_cwd empty: Cwd is cwd",
			reply: `{"result":{"pane":{"agent":"claude","agent_status":"idle","cwd":"/Users/x/a","foreground_cwd":"","pane_id":"w8:p1"}}}`,
			want:  PaneSession{Exists: true, Cwd: "/Users/x/a", ShellCwd: "/Users/x/a", Agent: "claude", Status: "idle"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &paneStateRunner{out: tc.reply}
			got, err := New(r).PaneSession(context.Background(), "w8:p1")
			if err != nil {
				t.Fatalf("PaneSession: %v", err)
			}
			if got != tc.want {
				t.Fatalf("PaneSession = %+v, want %+v", got, tc.want)
			}
		})
	}
}
