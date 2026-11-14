package herdr

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// TestPanesWithSession checks the pane filter on a literal `pane list` capture
// where only some panes carry an agent_session.
func TestPanesWithSession(t *testing.T) {
	const list = `{"id":"cli:pane:list","result":{"panes":[` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"sess-A"},"agent_status":"idle","cwd":"/x","pane_id":"w8:pEX"},` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"id","source":"herdr:claude","value":"sess-B"},"agent_status":"idle","cwd":"/x","pane_id":"w8:p2"},` +
		`{"agent":null,"agent_session":null,"agent_status":"unknown","cwd":"/x","pane_id":"w8:p3"},` +
		`{"agent":"pi","agent_status":"working","cwd":"/x","pane_id":"w8:p4"},` +
		`{"agent":"claude","agent_session":{"agent":"claude","kind":"path","source":"herdr:claude","value":"sess-A"},"agent_status":"idle","cwd":"/x","pane_id":"w8:p5"}]}}`
	tests := []struct {
		name    string
		session string
		reply   string
		err     error
		want    []string
		wantErr bool
	}{
		{name: "one pane carries it", session: "sess-A", reply: list, want: []string{"w8:pEX"}},
		{name: "other session", session: "sess-B", reply: list, want: []string{"w8:p2"}},
		{name: "no pane carries it", session: "sess-Z", reply: list, want: nil},
		{name: "empty session", session: "", reply: list, wantErr: true},
		{name: "herdr failure", session: "sess-A", err: errors.New("socket closed"), wantErr: true},
		{name: "not json", session: "sess-A", reply: "nope", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &paneStateRunner{out: tt.reply, err: tt.err}
			got, err := New(r).PanesWithSession(context.Background(), tt.session)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("panes = %v, want %v", got, tt.want)
			}
			if tt.session != "" && !reflect.DeepEqual(r.args, []string{"pane", "list"}) {
				t.Errorf("args = %v, want pane list", r.args)
			}
		})
	}
}
