package deliver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// claudeDir gives a test its own short socket root and points ClaudeSocketDir
// at it. The root is short because a unix socket path must stay under about
// 104 bytes on macOS, and t.TempDir() is longer than that.
func claudeDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "say1")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	old := ClaudeSocketDir
	ClaudeSocketDir = dir
	t.Cleanup(func() {
		ClaudeSocketDir = old
		os.RemoveAll(dir)
	})
	return dir
}

// derivedPanes is fakePanes with the optional ProcessInfo of a real herdr.
type derivedPanes struct {
	*fakePanes
	procs   []herdr.ForegroundProc
	infoErr error
}

func (d *derivedPanes) ProcessInfo(context.Context, string) (herdr.ProcessInfo, error) {
	return herdr.ProcessInfo{Foreground: d.procs}, d.infoErr
}

// countListener accepts connections and counts them. A refusal test reads the
// count after Deliver returned, so a dial that should not happen shows up.
type countListener struct {
	ln    *net.UnixListener
	mu    sync.Mutex
	conns int
	done  chan struct{}
}

func listenCount(t *testing.T, path string) *countListener {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	c := &countListener{ln: ln, done: make(chan struct{})}
	t.Cleanup(func() { ln.Close() })
	go func() {
		defer close(c.done)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			c.mu.Lock()
			c.conns++
			c.mu.Unlock()
			conn.Close()
		}
	}()
	return c
}

// stop closes the listener, waits for its accept loop to end and returns the
// number of connections it took.
func (c *countListener) stop(t *testing.T) int {
	t.Helper()
	c.ln.Close()
	<-c.done
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conns
}

// With a listener at <root>/<pid>.sock, a seat whose binding is missing or
// names another pane or session goes native through the derived socket.
func TestDeliverDerivedClaudeSocketNative(t *testing.T) {
	const pid = 4242
	tests := []struct {
		name   string
		mutate func(*Target, string)
	}{
		{"no recorded binding", func(tg *Target, _ string) {
			tg.Socket, tg.SocketPane, tg.SocketSession = "", "", ""
		}},
		{"recorded for another pane", func(tg *Target, root string) {
			tg.Socket, tg.SocketPane, tg.SocketSession = filepath.Join(root, "old.sock"), "p9", "sess-1"
		}},
		{"recorded for another session", func(tg *Target, root string) {
			tg.Socket, tg.SocketPane, tg.SocketSession = filepath.Join(root, "old.sock"), "p1", "sess-old"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env(t)
			root := claudeDir(t)
			srv := newSocketServerAt(t, filepath.Join(root, fmt.Sprintf("%d.sock", pid)))
			fp := &derivedPanes{
				fakePanes: &fakePanes{session: claudeSession("sess-1")},
				procs:     []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			}
			tgt := target(t, "")
			tt.mutate(&tgt, root)

			res, err := Deliver(context.Background(), fp, tgt, "", "hello")
			if err != nil {
				t.Fatalf("Deliver: %v", err)
			}
			if !res.Native || res.Path != "" || res.Why != "" {
				t.Fatalf("result = %+v, want the derived socket alone", res)
			}
			if line := srv.got(); !strings.Contains(line, `"content":"hello"`) {
				t.Errorf("the derived socket received %q, want the JSON line", line)
			}
			if len(fp.sent) != 0 {
				t.Errorf("a native send also typed %v into the pane", fp.sent)
			}
			if _, err := os.Stat(tgt.InboxDir); err == nil {
				t.Error("a native send wrote an inbox file")
			}
		})
	}
}

// claudeRefusal is one refusal of the derive: what the pane shows, and the
// cure the fallback names for it ("" for a cause that names none).
type claudeRefusal struct {
	name          string
	session       herdr.PaneSession
	procs         []herdr.ForegroundProc
	infoErr       error
	noProcessInfo bool
	hold          bool
	cure          string
	setup         func(t *testing.T, root string) *countListener
	want          string
}

// The cures a refusal names, one per cause.
const (
	startCure   = "(start one claude session in the manager pane)"
	restartCure = "(restart the claude session in the manager pane)"
)

// claudeRefusalRows is the table of every refusal of the derive.
func claudeRefusalRows() []claudeRefusal {
	const pid = 4242
	inboxOnly := func(t *testing.T, path string) *countListener { return nil }
	return []claudeRefusal{
		{
			name: "pid zero", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: 0, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener { return listenCount(t, filepath.Join(root, "0.sock")) },
			want:  "no valid pid",
		},
		{
			name: "pid negative", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: -1, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener { return listenCount(t, filepath.Join(root, "-1.sock")) },
			want:  "no valid pid",
		},
		{
			name: "dead process", session: claudeSession("sess-1"),
			cure:  restartCure,
			procs: []herdr.ForegroundProc{{PID: pid, Argv0: "claude"}},
			setup: inboxOnly,
			want:  "is not there",
		},
		{
			name: "regular file at the socket path", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener {
				if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("%d.sock", pid)), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				return nil
			},
			want: "is not a socket",
		},
		{
			name: "group-readable socket", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener {
				path := filepath.Join(root, fmt.Sprintf("%d.sock", pid))
				c := listenCount(t, path)
				if err := os.Chmod(path, 0o660); err != nil {
					t.Fatal(err)
				}
				return c
			},
			want: "is not owner-only",
		},
		{
			name: "directory not owner-only", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener {
				c := listenCount(t, filepath.Join(root, fmt.Sprintf("%d.sock", pid)))
				if err := os.Chmod(root, 0o755); err != nil {
					t.Fatal(err)
				}
				return c
			},
			want: "the Claude socket directory",
		},
		{
			// The Claude binding refuses first; the Pi path then names its own
			// reason, the default socket directory the receiver creates. A
			// claude process in the foreground must not be dialed.
			name: "agent pi", session: herdr.PaneSession{Exists: true, Agent: "pi", SessionID: "sess-1"},
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			setup: func(t *testing.T, root string) *countListener {
				return listenCount(t, filepath.Join(root, fmt.Sprintf("%d.sock", pid)))
			},
			want: "the Pi socket directory",
		},
		{
			name: "agent empty", session: herdr.PaneSession{Exists: true, SessionID: "sess-1"},
			setup: inboxOnly,
			want:  "not claude",
		},
		{
			name: "empty session id", session: herdr.PaneSession{Exists: true, Agent: "claude"},
			setup: inboxOnly,
			want:  "no session id",
		},
		{
			name: "no claude process", session: claudeSession("sess-1"),
			cure:  startCure,
			procs: []herdr.ForegroundProc{{PID: 77, Name: "node"}},
			setup: inboxOnly,
			want:  "no claude process",
		},
		{
			name: "two claude processes", session: claudeSession("sess-1"),
			cure:  startCure,
			procs: []herdr.ForegroundProc{{PID: 1, Name: "claude"}, {PID: 2, Name: "claude"}},
			setup: inboxOnly,
			want:  "2 claude processes",
		},
		{
			name: "process info error", session: claudeSession("sess-1"),
			infoErr: errors.New("herdr: no reply"),
			setup:   inboxOnly,
			want:    "could not read the pane's processes",
		},
		{
			name: "client without process info", session: claudeSession("sess-1"),
			noProcessInfo: true,
			setup:         inboxOnly,
			want:          "cannot report the pane's processes",
		},
		{
			name: "held seat", session: claudeSession("sess-1"),
			procs: []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
			hold:  true,
			setup: inboxOnly,
			want:  "being refreshed",
		},
	}
}

// runClaudeRefusal delivers into the pane the row describes and returns the
// result and the listener the row set up.
func runClaudeRefusal(t *testing.T, tt claudeRefusal) (Result, *countListener) {
	t.Helper()
	env(t)
	t.Setenv(PiDirEnv, "")
	root := claudeDir(t)
	var listener *countListener
	if tt.setup != nil {
		listener = tt.setup(t, root)
	}
	var p Panes = &derivedPanes{fakePanes: &fakePanes{session: tt.session}, procs: tt.procs, infoErr: tt.infoErr}
	if tt.noProcessInfo {
		p = &fakePanes{session: tt.session}
	}
	tgt := target(t, "")
	tgt.Socket, tgt.SocketPane, tgt.SocketSession = "", "", ""
	if tt.hold {
		tgt.Hold, tgt.HoldAt = true, time.Now()
	}
	res, err := Deliver(context.Background(), p, tgt, "", "the whole message")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	return res, listener
}

// Every failed check of the derive keeps the inbox path and names its reason.
func TestDeliverDerivedClaudeSocketRefusals(t *testing.T) {
	for _, tt := range claudeRefusalRows() {
		t.Run(tt.name, func(t *testing.T) {
			res, listener := runClaudeRefusal(t, tt)
			if res.Native || res.Path == "" {
				t.Fatalf("result = %+v, want the inbox file", res)
			}
			if !strings.Contains(res.Why, tt.want) {
				t.Errorf("Why = %q, want it to name %q", res.Why, tt.want)
			}
			if body, err := os.ReadFile(res.Path); err != nil || string(body) != "the whole message\n" {
				t.Errorf("inbox file = %q, %v; want the whole message", body, err)
			}
			if tt.hold && !res.Held {
				t.Error("Held = false for a held seat")
			}
			if listener != nil {
				if n := listener.stop(t); n != 0 {
					t.Errorf("the derived socket took %d connections, want none", n)
				}
			}
		})
	}
}

// TestDeliverClaudeCurePerCause: each refusal names the cure its cause allows,
// exactly, and no refusal names /compact: that only re-runs the SessionStart
// hook, which is what a seat without the hook never had.
func TestDeliverClaudeCurePerCause(t *testing.T) {
	for _, tt := range claudeRefusalRows() {
		t.Run(tt.name, func(t *testing.T) {
			res, _ := runClaudeRefusal(t, tt)
			if strings.Contains(res.Why, "/compact") {
				t.Errorf("Why = %q, want no /compact cure", res.Why)
			}
			if tt.cure == "" {
				for _, cure := range []string{startCure, restartCure} {
					if strings.Contains(res.Why, cure) {
						t.Errorf("Why = %q, want no cure for this cause", res.Why)
					}
				}
				return
			}
			if !strings.HasSuffix(res.Why, " "+tt.cure) {
				t.Errorf("Why = %q, want it to end with %q", res.Why, tt.cure)
			}
		})
	}
}
