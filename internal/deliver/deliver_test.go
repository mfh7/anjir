package deliver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// env gives a test its own HOME and CLAUDE_CONFIG_DIR.
func env(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
}

// fakePanes is a herdr stand-in that records the lines sent to a pane.
type fakePanes struct {
	session    herdr.PaneSession
	ownsErr    error
	sendErr    error
	result     herdr.Result
	pending    int
	pendingErr error
	sent       []string
	queued     []string
	queueErr   error
	ownCalls   int
	deadline   time.Time
	// admission is what Admit reports when ownsErr is nil: zero for an own
	// pane, a tag, seat and home for a shared seat pane.
	admission herdr.Admission
}

func (f *fakePanes) Admit(ctx context.Context, _ string) (herdr.Admission, error) {
	f.ownCalls++
	f.deadline, _ = ctx.Deadline()
	if f.ownsErr != nil {
		return herdr.Admission{}, f.ownsErr
	}
	return f.admission, nil
}
func (f *fakePanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return f.session, nil
}
func (f *fakePanes) Pending(string) (int, error) {
	return f.pending, f.pendingErr
}
func (f *fakePanes) Send(_ context.Context, _, text string) (herdr.Result, error) {
	f.sent = append(f.sent, text)
	return f.result, f.sendErr
}

// QueueMessage is the queue-only capability of a Pi fallback: it records the
// pointer line without typing anything.
func (f *fakePanes) QueueMessage(_ context.Context, _, text string) error {
	if f.queueErr != nil {
		return f.queueErr
	}
	f.queued = append(f.queued, text)
	return nil
}

func claudeSession(id string) herdr.PaneSession {
	return herdr.PaneSession{Exists: true, Agent: "claude", SessionID: id}
}

// socketServer is a fake Claude messaging socket in a short temp directory (a
// unix socket path is limited to about 100 bytes). lines receives each line.
type socketServer struct {
	path  string
	lines chan string
	ln    *net.UnixListener
}

func newSocketServer(t *testing.T) *socketServer {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "dl")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	return newSocketServerAt(t, filepath.Join(dir, "s"))
}

// newSocketServerAt is newSocketServer on a path the caller chose.
func newSocketServerAt(t *testing.T, path string) *socketServer {
	t.Helper()
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &socketServer{path: path, lines: make(chan string, 8), ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				r := bufio.NewReaderSize(c, 1<<20)
				for {
					line, err := r.ReadString('\n')
					if line != "" {
						s.lines <- line
					}
					if err != nil {
						return
					}
				}
			}()
		}
	}()
	return s
}

// got returns the next line, or "" when none arrives soon.
func (s *socketServer) got() string {
	select {
	case l := <-s.lines:
		return l
	case <-time.After(300 * time.Millisecond):
		return ""
	}
}

func target(t *testing.T, sock string) Target {
	t.Helper()
	return Target{
		Repo: "/r", Seat: "manager", Pane: "p1", InboxDir: filepath.Join(t.TempDir(), "inbox"),
		Socket: sock, SocketPane: "p1", SocketSession: "sess-new",
	}
}

func TestNativeOneJSONLineExactShape(t *testing.T) {
	env(t)
	srv := newSocketServer(t)
	fp := &fakePanes{session: claudeSession("sess-new")}
	tgt := target(t, srv.path)

	texts := []string{
		"hello",
		"line one\nline two \"quoted\" <b>&</b> héllo 日本語 ✓",
		strings.Repeat("é", 5000),
	}
	for _, text := range texts {
		res, err := Deliver(context.Background(), fp, tgt, "pm", text)
		if err != nil || !res.Native || res.Path != "" || res.Why != "" {
			t.Fatalf("Deliver = %+v, %v; want native", res, err)
		}
		line := srv.got()
		if !strings.HasSuffix(line, "\n") || strings.Count(line, "\n") != 1 {
			t.Fatalf("got %d bytes, want exactly one line", len(line))
		}
		var m struct {
			Type    string `json:"type"`
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		if m.Type != "user" || m.Message.Role != "user" || m.Message.Content != text {
			t.Errorf("message = %+v, want the text intact", m)
		}
		if want := `{"type":"user","message":{"role":"user","content":`; !strings.HasPrefix(line, want) {
			t.Errorf("line starts %.60q, want %q", line, want)
		}
		if strings.Contains(line, "\\u00e9") || strings.Contains(line, "\\u003c") {
			t.Error("non-ASCII or HTML characters were escaped")
		}
	}
	if len(fp.sent) != 0 {
		t.Errorf("a native send also typed %v into the pane", fp.sent)
	}
	if _, err := os.Stat(tgt.InboxDir); err == nil {
		t.Error("a native send wrote an inbox file")
	}
}

// Every binding check that fails sends the message whole through the inbox and
// the old listener receives nothing.
func TestBindingFailuresFallBackAndNeverDial(t *testing.T) {
	env(t)
	tests := []struct {
		name    string
		mutate  func(*Target)
		session herdr.PaneSession
	}{
		{"recorded old, current empty", func(t *Target) { t.SocketSession = "sess-old" }, claudeSession("")},
		{"recorded empty, current new", func(t *Target) { t.SocketSession = "" }, claudeSession("sess-new")},
		{"recorded old, current new", func(t *Target) { t.SocketSession = "sess-old" }, claudeSession("sess-new")},
		{"recorded same, current empty", func(*Target) {}, claudeSession("")},
		{"no socket", func(t *Target) { t.Socket = "" }, claudeSession("sess-new")},
		{"no recorded pane", func(t *Target) { t.SocketPane = "" }, claudeSession("sess-new")},
		{"recorded pane differs", func(t *Target) { t.SocketPane = "p9" }, claudeSession("sess-new")},
		{"other harness", func(*Target) {}, herdr.PaneSession{Exists: true, Agent: "codex", SessionID: "sess-new"}},
		{"unknown pane", func(*Target) {}, herdr.PaneSession{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newSocketServer(t)
			tgt := target(t, srv.path)
			tt.mutate(&tgt)
			fp := &fakePanes{session: tt.session}

			res, err := Deliver(context.Background(), fp, tgt, "", "the whole message\nline two")
			if err != nil {
				t.Fatalf("Deliver: %v", err)
			}
			if res.Native || res.Path == "" || res.Why == "" {
				t.Fatalf("result = %+v, want the inbox file with a reason", res)
			}
			if got := srv.got(); got != "" {
				t.Errorf("the listener received %q, want nothing", got)
			}
			if len(fp.sent) != 1 || fp.sent[0] != "anjir2: message, read "+res.Path {
				t.Errorf("sent %v, want the one pointer line", fp.sent)
			}
			data, _ := os.ReadFile(res.Path)
			if string(data) != "the whole message\nline two\n" {
				t.Errorf("file = %q, want the whole message", data)
			}
		})
	}
}

func TestForeignPaneRefusesBeforeAnything(t *testing.T) {
	env(t)
	srv := newSocketServer(t)
	tgt := target(t, srv.path)
	fp := &fakePanes{session: claudeSession("sess-new"), ownsErr: errors.New("pane owner: not in this repo")}

	_, err := Deliver(context.Background(), fp, tgt, "", "hi")
	if err == nil || !strings.Contains(err.Error(), "not in this repo") {
		t.Fatalf("error = %v, want the ownership refusal", err)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Error("a refusal must be a plain error")
	}
	if got := srv.got(); got != "" || len(fp.sent) != 0 {
		t.Errorf("listener got %q, pane got %v; want nothing", got, fp.sent)
	}
	if _, err := os.Stat(tgt.InboxDir); err == nil {
		t.Error("an inbox file was written for a foreign pane")
	}
}

func TestDeadAndRefusingSocketsFallBack(t *testing.T) {
	env(t)
	// A path with no socket at all.
	tgt := target(t, filepath.Join(t.TempDir(), "nope"))
	fp := &fakePanes{session: claudeSession("sess-new")}
	res, err := Deliver(context.Background(), fp, tgt, "pm", "hello")
	if err != nil || res.Native || !strings.Contains(res.Why, "socket failed") {
		t.Fatalf("dead path: %+v, %v", res, err)
	}
	if want := "anjir2: message from pm, read " + res.Path; len(fp.sent) != 1 || fp.sent[0] != want {
		t.Errorf("sent %v, want %q", fp.sent, want)
	}

	// A socket file whose listener is gone: the connection is refused.
	srv := newSocketServer(t)
	srv.ln.SetUnlinkOnClose(false)
	srv.ln.Close()
	tgt = target(t, srv.path)
	fp = &fakePanes{session: claudeSession("sess-new")}
	res, err = Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil || res.Native || res.Path == "" {
		t.Fatalf("refusing listener: %+v, %v", res, err)
	}
}

// Once a byte reached the socket there is no fallback; the error says the
// message may have arrived.
func TestPartialSocketWriteIsUnconfirmedAndNeverFallsBack(t *testing.T) {
	env(t)
	// nativeTimeout bounds the dial too: a budget a busy machine's dial can use
	// up writes nothing and correctly falls back, so it stays well above a dial.
	old := nativeTimeout
	nativeTimeout = 2 * time.Second
	t.Cleanup(func() { nativeTimeout = old })

	dir, err := os.MkdirTemp("/tmp", "dl")
	if err != nil {
		t.Skip(err)
	}
	path := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() { // accepts and never reads
		c, err := ln.Accept()
		if err == nil {
			<-done
			c.Close()
		}
	}()
	defer close(done)

	tgt := target(t, path)
	fp := &fakePanes{session: claudeSession("sess-new")}
	_, err = Deliver(context.Background(), fp, tgt, "", strings.Repeat("x", 64<<20))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want one that wraps DeadlineExceeded", err)
	}
	if len(fp.sent) != 0 {
		t.Errorf("fell back to the pane after bytes were written: %v", fp.sent)
	}
	if _, err := os.Stat(tgt.InboxDir); err == nil {
		t.Error("fell back to the inbox after bytes were written")
	}
}

func TestFallbackFilesAndPointer(t *testing.T) {
	env(t)
	fixed := time.Date(2026, 11, 15, 10, 20, 30, 0, time.UTC)
	old := clock
	clock = func() time.Time { return fixed }
	t.Cleanup(func() { clock = old })

	tgt := target(t, "")
	fp := &fakePanes{}
	r1, err := Deliver(context.Background(), fp, tgt, "pm", "first")
	if err != nil {
		t.Fatal(err)
	}
	r2, err := Deliver(context.Background(), fp, tgt, "pm", "second")
	if err != nil {
		t.Fatal(err)
	}
	if r1.Path == r2.Path || filepath.Base(r1.Path) != "20261115T102030Z-1.md" || filepath.Base(r2.Path) != "20261115T102030Z-2.md" {
		t.Errorf("paths = %s, %s; want two files of the same second", r1.Path, r2.Path)
	}
	if !filepath.IsAbs(r1.Path) || filepath.Dir(r1.Path) != filepath.Join(tgt.InboxDir, "manager") {
		t.Errorf("path = %s, want an absolute path in the seat inbox", r1.Path)
	}
	if len(fp.sent) != 2 || fp.sent[1] != "anjir2: message from pm, read "+r2.Path {
		t.Errorf("sent = %v", fp.sent)
	}
	di, _ := os.Stat(filepath.Dir(r1.Path))
	fi, _ := os.Stat(r1.Path)
	if !testenv.HasPerm(di, 0o700) || !testenv.HasPerm(fi, 0o600) {
		t.Errorf("modes = %v, %v; want 0700 and 0600", di.Mode().Perm(), fi.Mode().Perm())
	}
}

func TestQueuedPointerLine(t *testing.T) {
	env(t)
	fp := &fakePanes{result: herdr.Queued}
	res, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err != nil || !res.Queued || res.Path == "" {
		t.Fatalf("Deliver = %+v, %v; want queued with a path", res, err)
	}
}

func TestSendErrorKinds(t *testing.T) {
	env(t)
	// A clear refusal is a plain error.
	fp := &fakePanes{sendErr: errors.New("herdr: no such pane")}
	_, err := Deliver(context.Background(), fp, target(t, ""), "", "hello")
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want a plain error", err)
	}
	// A send that fails once the deadline passed may have arrived.
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	fp = &fakePanes{sendErr: errors.New("signal: killed")}
	_, err = Deliver(ctx, fp, target(t, ""), "", "hello")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("deadline: error = %v, want DeadlineExceeded", err)
	}
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	fp = &fakePanes{sendErr: errors.New("signal: killed")}
	_, err = Deliver(cctx, fp, target(t, ""), "", "hello")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: error = %v, want Canceled", err)
	}
}

func TestBadTargets(t *testing.T) {
	env(t)
	fp := &fakePanes{}
	for name, mutate := range map[string]func(*Target){
		"bad seat": func(t *Target) { t.Seat = "../x" },
		"no pane":  func(t *Target) { t.Pane = "" },
		"no inbox": func(t *Target) { t.InboxDir = "" },
	} {
		tgt := target(t, "")
		mutate(&tgt)
		if _, err := Deliver(context.Background(), fp, tgt, "", "hi"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := Deliver(context.Background(), fp, target(t, ""), "", " \n"); err == nil {
		t.Error("blank text: want an error")
	}
	if len(fp.sent) != 0 {
		t.Errorf("sent %v for bad targets", fp.sent)
	}
}

// mapSettings is a fake ledger; calls counts the reads, so a test can see that
// TargetFor reads the binding once.
type mapSettings struct {
	m     map[string]string
	calls *int
}

func (s mapSettings) Settings(keys ...string) (map[string]string, error) {
	*s.calls++
	out := map[string]string{}
	for _, k := range keys {
		if v, ok := s.m[k]; ok {
			out[k] = v
		}
	}
	return out, nil
}

func TestTargetFor(t *testing.T) {
	env(t)
	var calls int
	now := time.Now()
	got, err := TargetFor(mapSettings{map[string]string{"architect.socket": "/s", "architect.socket-pane": "p", "architect.socket-session": "id"}, &calls}, "/r", "architect", "p", "/i", now)
	if calls != 1 {
		t.Errorf("TargetFor read the settings %d times, want one snapshot", calls)
	}
	if err != nil || got.Socket != "/s" || got.SocketPane != "p" || got.SocketSession != "id" || got.Seat != "architect" || got.InboxDir != "/i" {
		t.Errorf("TargetFor = %+v, %v", got, err)
	}
	if !got.HoldAt.Equal(now) {
		t.Errorf("HoldAt = %v, want %v", got.HoldAt, now)
	}
	empty, _ := TargetFor(mapSettings{map[string]string{}, &calls}, "/r", "manager", "p", "/i", now)
	if empty.Socket != "" || empty.SocketSession != "" {
		t.Errorf("absent settings must read empty: %+v", empty)
	}
	_ = io.Discard
}

func TestTargetForHold(t *testing.T) {
	env(t)
	now := time.Now()
	since := now.Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	m := map[string]string{
		"architect.socket":             "/s",
		"architect.socket-pane":        "p",
		"architect.socket-session":     "id",
		seathold.StateKey("architect"): seathold.StateWrapRequested,
		seathold.SinceKey("architect"): since,
	}
	var calls int
	got, err := TargetFor(mapSettings{m, &calls}, "/r", "architect", "p", "/i", now)
	if err != nil {
		t.Fatalf("TargetFor: %v", err)
	}
	if calls != 1 {
		t.Errorf("TargetFor read the settings %d times, want one snapshot", calls)
	}
	if !got.Hold {
		t.Error("Target.Hold = false, want true for a seat being refreshed")
	}
	if !got.HoldAt.Equal(now) {
		t.Errorf("HoldAt = %v, want %v", got.HoldAt, now)
	}

	m[seathold.StateKey("architect")] = "normal"
	calls = 0
	got, err = TargetFor(mapSettings{m, &calls}, "/r", "architect", "p", "/i", now)
	if err != nil || got.Hold {
		t.Errorf("TargetFor = %+v, %v; want Hold false for an unrelated state", got, err)
	}
	if calls != 1 {
		t.Errorf("TargetFor read the settings %d times, want one snapshot", calls)
	}
}

func TestDeliverHoldSkipsNative(t *testing.T) {
	env(t)
	srv := newSocketServer(t)
	tgt := target(t, srv.path)
	tgt.Hold = true
	tgt.HoldAt = time.Now()
	fp := &fakePanes{session: claudeSession("sess-new")}

	res, err := Deliver(context.Background(), fp, tgt, "", "the whole message")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" || !res.Held {
		t.Fatalf("result = %+v, want the inbox file with Held", res)
	}
	if got := srv.got(); got != "" {
		t.Errorf("the listener received %q, want nothing", got)
	}
	if len(fp.sent) != 1 {
		t.Errorf("sent %v, want the one pointer line", fp.sent)
	}
	if data, _ := os.ReadFile(res.Path); string(data) != "the whole message\n" {
		t.Errorf("file = %q, want the whole message", data)
	}
}

func TestDeliverStaleSnapshotQueues(t *testing.T) {
	env(t)
	srv := newSocketServer(t)
	tgt := target(t, srv.path)
	tgt.HoldAt = time.Now().Add(-seathold.MaxSend - time.Second)
	fp := &fakePanes{session: claudeSession("sess-new"), result: herdr.QueuedHold}

	res, err := Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil {
		t.Fatalf("stale Deliver: %v", err)
	}
	if res.Native || res.Path == "" || !res.Queued || !res.Held {
		t.Fatalf("stale result = %+v, want queued and held with the inbox file", res)
	}
	if got := srv.got(); got != "" {
		t.Errorf("the listener received %q, want nothing", got)
	}
	if len(fp.sent) != 1 {
		t.Errorf("sent %v, want the one queued pointer line", fp.sent)
	}

	tgt = target(t, srv.path)
	tgt.HoldAt = time.Now()
	fp = &fakePanes{session: claudeSession("sess-new")}
	res, err = Deliver(context.Background(), fp, tgt, "", "hello")
	if err != nil || !res.Native || res.Held || len(fp.sent) != 0 {
		t.Fatalf("fresh Deliver = %+v, %v, sent %v; want native", res, err, fp.sent)
	}
	if got := srv.got(); got == "" {
		t.Error("the fresh native send reached no listener")
	}
}

// TestDeliverSendBoundFromHoldRead: the whole send is bounded by MaxSend from
// the hold read, so a send that read "not held" before a state write ends first.
func TestDeliverSendBoundFromHoldRead(t *testing.T) {
	env(t)
	now := time.Now()
	fp := &fakePanes{session: claudeSession("sess-new")}
	tgt := target(t, filepath.Join(t.TempDir(), "missing"))
	tgt.HoldAt = now
	if _, err := Deliver(context.Background(), fp, tgt, "", "hello"); err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if want := now.Add(seathold.MaxSend); !fp.deadline.Equal(want) {
		t.Fatalf("send deadline = %v, want the hold read plus MaxSend %v", fp.deadline, want)
	}

	fp = &fakePanes{session: claudeSession("sess-new")}
	tgt = target(t, filepath.Join(t.TempDir(), "missing"))
	start := time.Now()
	if _, err := Deliver(context.Background(), fp, tgt, "", "hello"); err != nil {
		t.Fatalf("Deliver without a snapshot: %v", err)
	}
	if fp.deadline.Before(start.Add(seathold.MaxSend)) || fp.deadline.After(time.Now().Add(seathold.MaxSend)) {
		t.Fatalf("send deadline = %v, want about now plus MaxSend", fp.deadline)
	}
}
