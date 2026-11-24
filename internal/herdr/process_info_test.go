package herdr

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

// processInfoCapture is a literal reply of `herdr pane process-info --pane w8:p1`.
const processInfoCapture = `{"id":"cli:pane:process_info","result":{"process_info":{"foreground_process_group_id":34720,"foreground_processes":[{"argv":["caffeinate","-i","-t","300"],"argv0":"caffeinate","cmdline":"caffeinate -i -t 300","cwd":"/repo","name":"caffeinate","pid":2099},{"argv":["claude","--model","sonnet"],"argv0":"claude","cmdline":"claude --model sonnet","cwd":"/repo","name":"2.1.319","pid":34720}],"pane_id":"w8:p1","shell_pid":33581},"type":"pane_process_info"}}`

// TestProcessInfo checks the capture parses into the shell pid and the
// foreground processes, that the command is `pane process-info --pane <id>`,
// that a pane herdr does not know is the zero value with no error, and that
// other failures are errors.
func TestProcessInfo(t *testing.T) {
	tests := []struct {
		name    string
		pane    string
		reply   string
		err     error
		want    ProcessInfo
		wantErr bool
	}{
		{
			name:  "capture parses",
			pane:  "w8:p1",
			reply: processInfoCapture,
			want: ProcessInfo{
				ShellPID: 33581,
				PaneID:   "w8:p1",
				Foreground: []ForegroundProc{
					{PID: 2099, Name: "caffeinate", Argv0: "caffeinate", Cmdline: "caffeinate -i -t 300", Cwd: "/repo"},
					{PID: 34720, Name: "2.1.319", Argv0: "claude", Cmdline: "claude --model sonnet", Cwd: "/repo"},
				},
			},
		},
		{
			name:  "no foreground processes",
			pane:  "w8:p1",
			reply: `{"result":{"process_info":{"foreground_processes":[],"pane_id":"w8:p1","shell_pid":500}}}`,
			want:  ProcessInfo{ShellPID: 500, PaneID: "w8:p1"},
		},
		{
			// A reply without the field keeps the zero value, so an older herdr
			// cannot authorize a native send by accident.
			name:  "missing pane id is zero",
			pane:  "w8:p1",
			reply: `{"result":{"process_info":{"foreground_processes":[],"shell_pid":500}}}`,
			want:  ProcessInfo{ShellPID: 500},
		},
		{
			name: "pane not found is zero, not an error",
			pane: "gone",
			err:  errors.New("herdr: pane_not_found"),
			want: ProcessInfo{},
		},
		{name: "other herdr failure is an error", pane: "w8:p1", err: errors.New("socket closed"), wantErr: true},
		{name: "non-JSON reply is an error", pane: "w8:p1", reply: "not json", wantErr: true},
		{name: "empty pane is an error", pane: "", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &paneStateRunner{out: tc.reply, err: tc.err}
			got, err := New(r).ProcessInfo(context.Background(), tc.pane)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ProcessInfo = %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ProcessInfo: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ProcessInfo = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(r.args, []string{"pane", "process-info", "--pane", tc.pane}) {
				t.Fatalf("args = %v, want pane process-info --pane %s", r.args, tc.pane)
			}
		})
	}
}

// TestProcessInfoEmptyPaneRunsNothing checks that an empty pane is refused
// before any herdr command runs.
func TestProcessInfoEmptyPaneRunsNothing(t *testing.T) {
	r := &paneStateRunner{out: processInfoCapture}
	if _, err := New(r).ProcessInfo(context.Background(), ""); err == nil {
		t.Fatal("ProcessInfo(\"\"): want an error")
	}
	if r.args != nil {
		t.Fatalf("ran %v for an empty pane, want no command", r.args)
	}
}
