package deliver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// piDir returns a short private directory: a unix socket path is limited to
// about 100 bytes.
func piDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "pi")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// piTestTerminal is the opaque terminal id the Pi fixtures bind to. The real
// value is evidence only, never a product constant.
const piTestTerminal = "term_test_0001"

// piSession is a Pi pane session with a session file and the verified terminal
// and canonical pane pair the native proof needs.
func piSession(file string) herdr.PaneSession {
	return herdr.PaneSession{Exists: true, Agent: "pi", SessionPath: file, CanonicalPane: "p1", TerminalID: piTestTerminal}
}

// piListener listens on the endpoint of terminal and file, owner-only like the
// receiver.
func piListener(t *testing.T, dir, terminal, file string) string {
	t.Helper()
	path, err := piEndpoint(dir, terminal, file)
	if err != nil {
		t.Fatalf("piEndpoint: %v", err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod the fake endpoint: %v", err)
	}
	return path
}

// piCloseServer reads one frame and closes without an ack, so the send is
// unconfirmed.
type piCloseServer struct {
	path     string
	requests chan string
	ln       *net.UnixListener
}

func newPiCloseServer(t *testing.T, path string) *piCloseServer {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod the fake endpoint: %v", err)
	}
	s := &piCloseServer{path: path, requests: make(chan string, 4), ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReaderSize(c, piAckLimit).ReadString('\n')
			if line != "" {
				s.requests <- line
			}
			_ = c.Close()
		}
	}()
	return s
}

func (s *piCloseServer) next() string {
	select {
	case l := <-s.requests:
		return l
	case <-time.After(2 * time.Second):
		return ""
	}
}

// TestPiEndpointMatchesReceiver pins the endpoint name to the receiver's
// native-v2 formula with a golden hash, and pins that the public pane string
// never enters it. It asks for the unix form by system value, so the test runs
// the same on Windows.
func TestPiEndpointMatchesReceiver(t *testing.T) {
	const terminal = "term_66011ee2cf8391f4"
	const session = "/tmp/anjir2-pi/session.jsonl"
	got, err := piEndpointFor(piSystemUnix, "/tmp/anjir2-pi", terminal, session)
	if err != nil {
		t.Fatalf("piEndpointFor: %v", err)
	}
	if want := filepath.FromSlash("/tmp/anjir2-pi/p-f74c3106470acd90.sock"); got != want {
		t.Fatalf("piEndpointFor = %q, want %q", got, want)
	}
	// The public, alias and canonical pane strings are not part of the hash:
	// only the terminal and the session are.
	if again, err := piEndpointFor(piSystemUnix, "/tmp/anjir2-pi", terminal, session); err != nil || again != got {
		t.Fatalf("piEndpointFor = %q, %v; want the same endpoint for the same binding", again, err)
	}
	if other, err := piEndpointFor(piSystemUnix, "/tmp/anjir2-pi", "term_other", session); err != nil || other == got {
		t.Fatalf("piEndpointFor = %q, %v; want a second terminal to reach a second endpoint", other, err)
	}
	// The session file is cleaned before it is hashed, as the receiver's
	// resolve() does, so two spellings of one path reach one endpoint.
	vol := filepath.VolumeName(t.TempDir())
	file, err := normalizeSessionFile(vol + "/tmp/anjir2-pi/./x/../session.jsonl")
	if want := filepath.Clean(vol + "/tmp/anjir2-pi/session.jsonl"); err != nil || file != want {
		t.Fatalf("normalizeSessionFile = %q, %v; want %q", file, err, want)
	}
	if _, err := normalizeSessionFile("relative/session.jsonl"); err == nil {
		t.Error("a relative session file must be refused")
	}
	// A path over the unix limit is refused, because the receiver would not
	// have listened there; exactly the limit is accepted.
	if endpoint, err := piEndpointFor(piSystemUnix, "/tmp/"+strings.Repeat("d", 71), terminal, session); err != nil || len(endpoint) != piEndpointMaxBytes {
		t.Fatalf("endpoint of %d bytes = %q, %v; want the limit %d accepted", len(endpoint), endpoint, err, piEndpointMaxBytes)
	}
	if _, err := piEndpointFor(piSystemUnix, "/tmp/"+strings.Repeat("d", 72), terminal, session); err == nil {
		t.Error("an endpoint over the unix path limit must be refused")
	}
	if _, err := piEndpointFor(piSystemUnix, "/tmp/"+strings.Repeat("d", 90), terminal, "/tmp/s.jsonl"); err == nil {
		t.Error("an endpoint over the unix path limit must be refused")
	}
}

// TestPiBindingRefusals: every unknown or unprovable value blocks the native
// path, and the reason names the check that failed.
func TestPiBindingRefusals(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	good := piListener(t, dir, piTestTerminal, file)

	open := filepath.Join(piDir(t), "open")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(piDir(t), "link")
	if err := os.Symlink(dir, linkDir); err != nil {
		t.Fatal(err)
	}

	// Each case names a session file and, when it wants something at the
	// endpoint, creates it there: the endpoint name is the production one.
	tests := []struct {
		name    string
		dir     string
		pane    string
		session herdr.PaneSession
		psErr   error
		setup   func(t *testing.T, endpoint string)
		want    string
	}{
		{name: "default directory missing", dir: "", pane: "w8:pM", session: piSession(file), want: "not usable"},
		{name: "relative directory", dir: "rel", pane: "w8:pM", session: piSession(file), want: "not absolute"},
		{name: "directory open to others", dir: open, pane: "w8:pM", session: piSession(file), want: "owner-only"},
		{name: "directory is a symlink", dir: linkDir, pane: "w8:pM", session: piSession(file), want: "symlink"},
		{name: "empty pane", dir: dir, pane: "", session: piSession(file), want: "empty"},
		{name: "herdr read failed", dir: dir, pane: "w8:pM", psErr: errors.New("socket closed"), want: "could not read"},
		{name: "unknown pane", dir: dir, pane: "w8:pM", want: "does not know"},
		{name: "claude pane", dir: dir, pane: "w8:pM", session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "s"}, want: "not pi"},
		{name: "no session file", dir: dir, pane: "w8:pM", session: herdr.PaneSession{Exists: true, Agent: "pi"}, want: "no Pi session file"},
		{name: "relative session file", dir: dir, pane: "w8:pM", session: piSession("session.jsonl"), want: "not an absolute path"},
		{name: "endpoint absent", dir: dir, pane: "w8:pM", session: piSession(filepath.Join(dir, "other.jsonl")), want: "not there"},
		{
			name: "endpoint is a plain file", dir: dir, pane: "w8:pM", session: piSession(filepath.Join(dir, "plain.jsonl")), want: "not a socket",
			setup: func(t *testing.T, endpoint string) {
				if err := os.WriteFile(endpoint, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "endpoint is a symlink", dir: dir, pane: "w8:pM", session: piSession(filepath.Join(dir, "link.jsonl")), want: "symlink",
			setup: func(t *testing.T, endpoint string) {
				if err := os.Symlink(good, endpoint); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "endpoint open to others", dir: dir, pane: "w8:pM", session: piSession(filepath.Join(dir, "open.jsonl")), want: "owner-only",
			setup: func(t *testing.T, endpoint string) {
				ln, err := net.Listen("unix", endpoint)
				if err != nil {
					t.Skipf("unix sockets are not available: %v", err)
				}
				t.Cleanup(func() { _ = ln.Close() })
				if err := os.Chmod(endpoint, 0o777); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(PiDirEnv, tt.dir)
			if tt.setup != nil {
				endpoint, err := piEndpoint(tt.dir, tt.session.TerminalID, tt.session.SessionPath)
				if err != nil {
					t.Fatalf("piEndpoint: %v", err)
				}
				tt.setup(t, endpoint)
			}
			_, why, _ := piBindingFor(tt.session, tt.psErr, tt.pane)
			if why == "" || !strings.Contains(why, tt.want) {
				t.Fatalf("piBindingFor reason = %q, want it to contain %q", why, tt.want)
			}
		})
	}

	t.Setenv(PiDirEnv, dir)
	b, why, _ := piBindingFor(piSession(file), nil, "w8:pM")
	if why != "" || b.Endpoint != good || b.Pane != "w8:pM" || b.SessionFile != file {
		t.Fatalf("piBindingFor = %+v, %q; want the listener %s", b, why, good)
	}
}

// TestPiNativeSharedRoutine: handled only on an ack, declined without an error
// when nothing was sent, and the unconfirmed error when bytes may have left.
func TestPiNativeSharedRoutine(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}

	t.Run("default directory missing", func(t *testing.T) {
		t.Setenv(PiDirEnv, "")
		sent, err := PiNative(context.Background(), fp, "p1", "hello")
		if sent || err != nil {
			t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
		}
	})
	t.Run("acked", func(t *testing.T) {
		t.Setenv(PiDirEnv, dir)
		recv := newPiAckServer(t, dir, piTestTerminal, file)
		sent, err := PiNative(context.Background(), fp, "p1", "hello")
		if !sent || err != nil {
			t.Fatalf("PiNative = %v, %v; want true, nil", sent, err)
		}
		if recv.next() == "" {
			t.Error("the receiver got no frame")
		}
	})
	t.Run("no receiver", func(t *testing.T) {
		t.Setenv(PiDirEnv, dir)
		sent, err := PiNative(context.Background(), fp, "p1", "hello")
		if sent || err != nil {
			t.Fatalf("PiNative = %v, %v; want false, nil", sent, err)
		}
	})
	t.Run("unconfirmed", func(t *testing.T) {
		t.Setenv(PiDirEnv, dir)
		path, err := piEndpoint(dir, piTestTerminal, file)
		if err != nil {
			t.Fatal(err)
		}
		newPiCloseServer(t, path)
		sent, err := PiNative(context.Background(), fp, "p1", "hello")
		if sent || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("PiNative = %v, %v; want false and the unconfirmed error", sent, err)
		}
	})
}

// TestPiNativeDeliverSendsExactFrame: one frame with the whole text and a fresh
// id, and nothing typed or written to the inbox.
func TestPiNativeDeliverSendsExactFrame(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	t.Setenv(PiDirEnv, dir)

	recv := newPiAckServer(t, dir, piTestTerminal, file)

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	tgt := target(t, "")
	res, err := Deliver(context.Background(), fp, tgt, "pm", anjirText)
	if err != nil || !res.Native || res.Path != "" || res.Why != "" {
		t.Fatalf("Deliver = %+v, %v; want native", res, err)
	}
	line := recv.next()
	if line == "" {
		t.Fatal("no request reached the Pi receiver")
	}
	var req piRequest
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		t.Fatalf("parse %q: %v", line, err)
	}
	if req.Text != anjirText {
		t.Errorf("text = %q, want the whole message", req.Text)
	}
	if !strings.HasPrefix(req.ID, "anjir2-") || len(req.ID) != len("anjir2-")+32 {
		t.Errorf("id = %q, want one fresh opaque id", req.ID)
	}
	if len(fp.sent) != 0 {
		t.Errorf("a native send also typed %v into the pane", fp.sent)
	}
	if _, err := os.Stat(tgt.InboxDir); err == nil {
		t.Error("a native send wrote an inbox file")
	}
}

// TestPiNativeDeliverUnconfirmed: no ack means no typing and no inbox
// fallback.
func TestPiNativeDeliverUnconfirmed(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	path, err := piEndpoint(dir, piTestTerminal, file)
	if err != nil {
		t.Fatal(err)
	}
	recv := newPiCloseServer(t, path)
	t.Setenv(PiDirEnv, dir)

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	tgt := target(t, "")
	_, err = Deliver(context.Background(), fp, tgt, "", "hello")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one that wraps DeadlineExceeded", err)
	}
	if got := recv.next(); got == "" {
		t.Error("the frame never reached the receiver")
	}
	if len(fp.sent) != 0 {
		t.Errorf("typed %v after an unconfirmed native send", fp.sent)
	}
	if _, err := os.Stat(tgt.InboxDir); err == nil {
		t.Error("fell back to the inbox after an unconfirmed native send")
	}
}

// TestPiNativeDeliverFallsBackWhenNotSent: no receiver is a refusal before any
// byte, so the message goes to the inbox with one pointer line that is queued,
// never typed.
func TestPiNativeDeliverFallsBackWhenNotSent(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	t.Setenv(PiDirEnv, dir)

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	tgt := target(t, "")
	res, err := Deliver(context.Background(), fp, tgt, "", "the whole message")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" || !strings.Contains(res.Why, "Pi endpoint") {
		t.Fatalf("result = %+v, want the inbox file with the Pi reason", res)
	}
	if len(fp.sent) != 0 {
		t.Errorf("typed %v into a Pi pane, want nothing", fp.sent)
	}
	if len(fp.queued) != 1 || fp.queued[0] != "anjir2: message, read "+res.Path {
		t.Errorf("queued %v, want the one pointer line", fp.queued)
	}
}

// TestPiNativeNeverDialsAStaleClaudeSocket: a Pi pane with a recorded Claude
// binding sends on the Pi socket only; the Claude listener receives nothing.
func TestPiNativeNeverDialsAStaleClaudeSocket(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	recv := newPiAckServer(t, dir, piTestTerminal, file)
	t.Setenv(PiDirEnv, dir)

	claude := newSocketServer(t)
	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	tgt := target(t, claude.path)
	res, err := Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil || !res.Native {
		t.Fatalf("Deliver = %+v, %v; want native on the Pi socket", res, err)
	}
	if got := claude.got(); got != "" {
		t.Errorf("the Claude socket received %q, want nothing", got)
	}
	if recv.next() == "" {
		t.Error("the Pi receiver got no frame")
	}
}

// TestPiNativeDeliverRespectsTheQueue: a waiting message keeps its order, so
// the new one goes to the inbox and the queue. An unreadable queue blocks too.
func TestPiNativeDeliverRespectsTheQueue(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	recv := newPiAckServer(t, dir, piTestTerminal, file)
	t.Setenv(PiDirEnv, dir)

	for _, tt := range []struct {
		name    string
		fp      *piPanes
		wantWhy string
	}{
		{"one message waiting", &piPanes{fakePanes: &fakePanes{session: piSession(file), pending: 1, result: herdr.Queued}}, "the seat has 1 message queued"},
		{"queue unreadable", &piPanes{fakePanes: &fakePanes{session: piSession(file), pendingErr: errors.New("ledger locked"), result: herdr.Queued}}, "could not be read"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Deliver(context.Background(), tt.fp, target(t, ""), "", "the newer message")
			if err != nil {
				t.Fatalf("Deliver: %v", err)
			}
			if res.Native || res.Path == "" || !strings.Contains(res.Why, tt.wantWhy) {
				t.Fatalf("result = %+v, want the inbox path and %q", res, tt.wantWhy)
			}
			if len(tt.fp.sent) != 0 {
				t.Errorf("typed %v into a Pi pane, want nothing", tt.fp.sent)
			}
			if len(tt.fp.queued) != 1 || tt.fp.queued[0] != "anjir2: message, read "+res.Path {
				t.Errorf("queued %v, want the one pointer line", tt.fp.queued)
			}
			if !res.Queued {
				t.Error("the pointer line must queue behind the waiting message")
			}
		})
	}
	if got := recv.next(); got != "" {
		t.Errorf("the receiver got %q, want nothing while the queue is not empty", got)
	}

	// The empty queue sends natively, so the check blocks only a real one.
	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err != nil || !res.Native {
		t.Fatalf("empty queue: Deliver = %+v, %v; want native", res, err)
	}
	if recv.next() == "" {
		t.Error("the receiver got no frame for an empty queue")
	}
}

// TestPiNativeDeliverHeldSeatNeverSends: a held seat waits in the inbox even
// with a live receiver.
func TestPiNativeDeliverHeldSeatNeverSends(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	recv := newPiAckServer(t, dir, piTestTerminal, file)
	t.Setenv(PiDirEnv, dir)

	fp := &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
	tgt := target(t, "")
	tgt.Hold = true
	tgt.HoldAt = time.Now()
	res, err := Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" || !res.Held {
		t.Fatalf("result = %+v, want the inbox file with Held", res)
	}
	if got := recv.next(); got != "" {
		t.Errorf("the held seat received %q, want nothing", got)
	}
	if len(fp.sent) != 0 {
		t.Errorf("typed %v into a held Pi pane, want nothing", fp.sent)
	}
	if len(fp.queued) != 1 {
		t.Errorf("queued %v, want the one pointer line", fp.queued)
	}
}

// TestPiNativeClaudePaneKeepsTheClaudeFrame: the Pi environment does not
// change a Claude pane's frame.
func TestPiNativeClaudePaneKeepsTheClaudeFrame(t *testing.T) {
	env(t)
	dir := piDir(t)
	t.Setenv(PiDirEnv, dir)
	claude := newSocketServer(t)
	fp := &fakePanes{session: claudeSession("sess-new")}
	tgt := target(t, claude.path)

	res, err := Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil || !res.Native {
		t.Fatalf("Deliver = %+v, %v; want native on the Claude socket", res, err)
	}
	line := claude.got()
	if !strings.HasPrefix(line, `{"type":"user","message":{"role":"user","content":"hello"}}`) {
		t.Errorf("Claude frame = %q, want the unchanged user line", line)
	}
}

// piAckServer reads one frame and answers the matching ack.
type piAckServer struct {
	requests chan string
	ln       *net.UnixListener
}

func newPiAckServer(t *testing.T, dir, terminal, file string) *piAckServer {
	t.Helper()
	path, err := piEndpoint(dir, terminal, file)
	if err != nil {
		t.Fatalf("piEndpoint: %v", err)
	}
	return newPiAckServerAt(t, path)
}

// newPiAckServerAt listens on a path the caller pinned itself.
func newPiAckServerAt(t *testing.T, path string) *piAckServer {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod the fake endpoint: %v", err)
	}
	s := &piAckServer{requests: make(chan string, 4), ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				line, err := bufio.NewReaderSize(c, piAckLimit).ReadString('\n')
				if line == "" || err != nil {
					return
				}
				s.requests <- line
				var req piRequest
				if json.Unmarshal([]byte(line), &req) != nil {
					return
				}
				_, _ = c.Write([]byte(`{"ok":true,"id":` + piQuote(req.ID) + "}\n"))
			}()
		}
	}()
	return s
}

func (s *piAckServer) next() string {
	select {
	case l := <-s.requests:
		return l
	case <-time.After(2 * time.Second):
		return ""
	}
}

// none reports whether no frame arrives soon.
func (s *piAckServer) none() bool {
	select {
	case <-s.requests:
		return false
	case <-time.After(200 * time.Millisecond):
		return true
	}
}

// TestPiQueueDeliveryIDIsStableAndScoped: the id of a queued row is the same for
// the same queue, row and session, and different for any other.
func TestPiQueueDeliveryIDIsStableAndScoped(t *testing.T) {
	id := PiQueueDeliveryID("/repo", 7, "/s/session.jsonl")
	if id != PiQueueDeliveryID("/repo", 7, "/s/session.jsonl") {
		t.Fatal("the delivery id of one row is not stable")
	}
	if !strings.HasPrefix(id, "anjir2-q-") {
		t.Errorf("delivery id = %q, want the queue prefix", id)
	}
	for _, other := range []string{
		PiQueueDeliveryID("/other", 7, "/s/session.jsonl"),
		PiQueueDeliveryID("/repo", 8, "/s/session.jsonl"),
		PiQueueDeliveryID("/repo", 7, "/s/other.jsonl"),
	} {
		if other == id {
			t.Errorf("delivery id %q repeats across a different scope, row or session", other)
		}
	}
}

// TestPiQueueTargetSendsTheReservedID: the queue target resolves the same
// binding as PiNative and sends the caller's id, not a fresh one.
func TestPiQueueTargetSendsTheReservedID(t *testing.T) {
	env(t)
	dir := piDir(t)
	file := filepath.Join(dir, "session.jsonl")
	t.Setenv(PiDirEnv, dir)
	recv := newPiAckServer(t, dir, piTestTerminal, file)

	target, why := PiQueueBindingFor(piSession(file), "p1")
	if why != "" || target.SessionFile != file {
		t.Fatalf("PiQueueBindingFor = %+v, %q; want the session file", target, why)
	}
	id := PiQueueDeliveryID("/repo", 7, target.SessionFile)
	if err := target.Send(context.Background(), "queued text", id); err != nil {
		t.Fatalf("Send: %v", err)
	}
	line := recv.next()
	if line == "" {
		t.Fatal("no request reached the Pi receiver")
	}
	var req piRequest
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		t.Fatalf("parse %q: %v", line, err)
	}
	if req.ID != id || req.Text != "queued text" {
		t.Errorf("frame = %+v, want the reserved id and the queued text", req)
	}

	// A refusal before a byte is not an unconfirmed send.
	if _, why := PiQueueBindingFor(piSession(filepath.Join(dir, "other.jsonl")), "p1"); why == "" {
		t.Error("a pane with no endpoint must have no target")
	}
}
