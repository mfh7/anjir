package herdr

import (
	"context"
	"errors"
	"testing"
)

// paneStateRunner is a Runner returning one canned reply and error.
type paneStateRunner struct {
	out  string
	err  error
	args []string
}

func (r *paneStateRunner) Run(_ context.Context, args ...string) (string, error) {
	r.args = args
	return r.out, r.err
}

// TestPaneState checks the pane state read from `pane get`: a live pane with
// and without an agent, an empty status, a pane herdr does not know and the
// herdr failures that are real errors.
func TestPaneState(t *testing.T) {
	tests := []struct {
		name     string
		pane     string
		reply    string
		err      error
		want     PaneState
		wantErr  bool
		wantArgs []string
	}{
		{name: "agent working", pane: "p1", reply: `{"result":{"pane":{"pane_id":"p1","agent_status":"working","agent":"claude"}}}`, want: PaneState{Exists: true, HasAgent: true, Status: "working"}},
		{name: "no agent", pane: "p1", reply: `{"result":{"pane":{"pane_id":"p1","agent_status":"idle","agent":""}}}`, want: PaneState{Exists: true, Status: "idle"}},
		{name: "empty status is unknown", pane: "p1", reply: `{"result":{"pane":{"pane_id":"p1"}}}`, want: PaneState{Exists: true, Status: "unknown"}},
		{name: "pane not found is not an error", pane: "gone", err: errors.New("herdr: pane_not_found"), want: PaneState{}},
		{name: "other herdr failure is an error", pane: "p1", err: errors.New("socket closed"), wantErr: true},
		{name: "bad reply is an error", pane: "p1", reply: "not json", wantErr: true},
		{name: "empty pane is an error", pane: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &paneStateRunner{out: tc.reply, err: tc.err}
			got, err := New(r).PaneState(context.Background(), tc.pane)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("PaneState = %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("PaneState: %v", err)
			}
			if got != tc.want {
				t.Fatalf("PaneState = %+v, want %+v", got, tc.want)
			}
			if tc.pane != "" && len(r.args) != 3 {
				t.Fatalf("args = %v, want pane get <pane>", r.args)
			}
		})
	}
}

// TestPaneAlive is the resume's pane check over a fake herdr runner: a pane
// with an agent is alive, a pane without one, a pane herdr does not know and a
// herdr failure are not.
func TestPaneAlive(t *testing.T) {
	tests := []struct {
		name  string
		reply string
		err   error
		want  bool
	}{
		{name: "agent present", reply: `{"result":{"pane":{"pane_id":"p1","agent_status":"working","agent":"claude"}}}`, want: true},
		{name: "no agent", reply: `{"result":{"pane":{"pane_id":"p1","agent_status":"idle","agent":""}}}`, want: false},
		{name: "pane not found", err: errors.New("herdr: pane_not_found"), want: false},
		{name: "herdr failure", err: errors.New("socket closed"), want: false},
		{name: "bad reply", reply: "not json", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := New(&paneStateRunner{out: tc.reply, err: tc.err})
			if got := c.PaneAlive(context.Background(), "p1"); got != tc.want {
				t.Fatalf("PaneAlive = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestWaitsForInput checks that idle and done wait for input, and that every
// other status, including the empty one, does not.
func TestWaitsForInput(t *testing.T) {
	tests := map[string]bool{
		"idle":    true,
		"done":    true,
		"working": false,
		"blocked": false,
		"unknown": false,
		"":        false,
	}
	for status, want := range tests {
		if got := WaitsForInput(status); got != want {
			t.Errorf("WaitsForInput(%q) = %v, want %v", status, got, want)
		}
	}
}
