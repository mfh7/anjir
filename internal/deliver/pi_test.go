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
)

// piServer is a fake Pi delivery socket: one listener on a short private path
// (a unix socket path is limited to about 100 bytes), bounded cleanup through
// t.Cleanup, and channel handshakes for the request seen and the delivery
// taken. After the ack the connection stays open, like the real extension's:
// the peer holds it until the server is closed. allowClose, closed only by a
// test that ends about the socket, releases the peer then.
type piServer struct {
	path       string
	requests   chan string
	ready      chan struct{}
	taken      chan struct{}
	held       chan struct{} // closed once the peer's ack went out
	allowClose chan struct{} // closed: the peer may drop the connection
	ln         *net.UnixListener
	ackFor     func(req piRequest) (string, bool) // reply line; true keeps the connection silent
	refuse     chan struct{}                      // closed: stop serving, drop every connection
}

func newPiServer(t *testing.T) *piServer {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "pi")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	s := &piServer{
		path:       path,
		requests:   make(chan string, 8),
		ready:      make(chan struct{}),
		taken:      make(chan struct{}, 8),
		held:       make(chan struct{}),
		allowClose: make(chan struct{}),
		ln:         ln,
		refuse:     make(chan struct{}),
	}
	go servePi(s, ln)
	t.Cleanup(func() {
		close(s.allowClose) // the peer may drop the connection now
		close(s.refuse)
		_ = ln.Close()
	})
	return s
}

// servePi accepts connections until the server's refuse channel closes. Each
// connection is one request: it reads the one frame, hands it out, then
// answers with the server's ack.
func servePi(s *piServer, ln *net.UnixListener) {
	close(s.ready)
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go handlePi(c, s)
	}
}

// handlePi reads the one request frame and answers it. The stop goroutine
// bounds everything: closing refuse sets a past deadline, so a peer stuck on
// read or write is released and the goroutine ends. After its ack, the peer
// holds the connection open until allowClose is closed by the cleanup.
func handlePi(c net.Conn, s *piServer) {
	defer c.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-s.refuse:
			_ = c.SetDeadline(time.Now())
		case <-done:
		}
	}()
	line, err := bufio.NewReaderSize(c, piAckLimit).ReadString('\n')
	if line != "" {
		select {
		case s.requests <- line:
		case <-s.refuse:
		}
	}
	if err != nil || line == "" {
		return
	}
	// The frame is in: every fake delivery counts as taken here, and the
	// ack below says the peer is through, so a test that awaits taken knows
	// the ack is already away.
	close(s.held)
	select {
	case s.taken <- struct{}{}:
	default:
	}
	var req piRequest
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		return
	}
	ack := `{"ok":true,"id":` + piQuote(req.ID) + "}\n"
	if s.ackFor != nil {
		line2, silent := s.ackFor(req)
		if silent {
			<-s.refuse // hold until the test stops the server
			return
		}
		ack = line2
	}
	if ack == "" {
		<-s.allowClose
		return
	}
	_, _ = io.WriteString(c, ack)
	<-s.allowClose // the ack is out: the connection stays open, held, until the test ends
}

// piQuote marshals one JSON string, `""` when it cannot.
func piQuote(v string) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `""`
	}
	return string(b)
}

// next returns the next request line, or "" when none arrives in good time.
func (s *piServer) next() string {
	select {
	case l := <-s.requests:
		return l
	case <-time.After(2 * time.Second):
		return ""
	}
}

// awaitTaken waits until the fake has consumed one delivery and sent its ack.
func (s *piServer) awaitTaken(t *testing.T) {
	t.Helper()
	select {
	case <-s.taken:
	case <-time.After(2 * time.Second):
		t.Fatal("the fake Pi socket never completed one delivery")
	}
}

const anjirText = "héllo 日本語 ✓\nline two \"quoted\""

// send delivers text through the fake Pi socket with the id the test gives.
func send(t *testing.T, path, id, text string) error {
	t.Helper()
	return sendPiSocket(context.Background(), path, id, text)
}

// unconfirmed is what every post-write failure of the sender must be.
func unconfirmed(t *testing.T, err error) *mayHaveArrived {
	t.Helper()
	if err == nil {
		t.Fatal("want an unconfirmed error")
	}
	var m *mayHaveArrived
	if !errors.As(err, &m) {
		t.Fatalf("error = %v (%T), want a *mayHaveArrived", err, err)
	}
	return m
}

// TestPiSocketAck: the exact v2 framing, Unicode and embedded newlines
// whole, and the matching strict ack, with the peer's connection still open
// once send returns.
func TestPiSocketAck(t *testing.T) {
	srv := newPiServer(t)
	err := send(t, srv.path, "t-1", anjirText)
	if err != nil {
		t.Fatalf("sendPiSocket: %v", err)
	}
	srv.awaitTaken(t)
	line := srv.next()
	if line == "" {
		t.Fatal("no request reached the fake Pi socket")
	}
	var req piRequest
	if jerr := json.Unmarshal([]byte(line), &req); jerr != nil {
		t.Fatalf("parse %q: %v", line, jerr)
	}
	if req.ID != "t-1" || req.Text != anjirText {
		t.Errorf("request = {%q, %q}, want the id and the text intact", req.ID, req.Text)
	}
	if want := `{"id":"t-1","text":`; !strings.HasPrefix(line, want) {
		t.Errorf("frame starts %.40q, want the %q prefix", line, want)
	}
	if strings.Contains(line, `h\u00e9llo`) || strings.Contains(line, `\\u`) {
		t.Errorf("the frame escaped non-ASCII text: %q", line)
	}
	if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "}\n") {
		t.Errorf("frame = %q, want exactly one newline-terminated line", line)
	}
}

// TestPiSocketUnconfirmed: after accepted bytes, a missing, invalid,
// truncated, oversized, mismatched, repeated-key or non-contract ack is
// unconfirmed; a duplicate decoded key never reads as accepted. Refusals
// before the write stay plain errors.
func TestPiSocketUnconfirmed(t *testing.T) {
	acks := []struct {
		name string
		ack  func(piRequest) (string, bool)
	}{
		{"no ack, connection just closes", func(piRequest) (string, bool) { return "", false }},
		{"truncated ack without the newline", func(piRequest) (string, bool) { return `{"ok":true,"id":"t-1"}`, false }},
		{"oversized ack", func(piRequest) (string, bool) {
			return `{"ok":true,"id":"t-1","junk":"` + strings.Repeat("x", 1<<16) + `"}`, false
		}},
		{"not JSON", func(piRequest) (string, bool) { return "not json\n", false }},
		{"ok false", func(piRequest) (string, bool) { return `{"ok":false,"id":"t-1"}` + "\n", false }},
		{"ok string", func(piRequest) (string, bool) { return `{"ok":"true","id":"t-1"}` + "\n", false }},
		{"another id", func(piRequest) (string, bool) { return `{"ok":true,"id":"t-2"}` + "\n", false }},
		{"empty id", func(piRequest) (string, bool) { return `{"ok":true,"id":""}` + "\n", false }},
		{"id not a string", func(piRequest) (string, bool) { return `{"ok":true,"id":7}` + "\n", false }},
		{"repeated ok key", func(piRequest) (string, bool) { return `{"ok":true,"id":"t-1","ok":null}` + "\n", false }},
		{"uppercase keys", func(piRequest) (string, bool) { return `{"OK":true,"ID":"t-1"}` + "\n", false }},
		{"extra key", func(piRequest) (string, bool) { return `{"ok":true,"id":"t-1","x":1}` + "\n", false }},
	}
	for _, a := range acks {
		t.Run(a.name, func(t *testing.T) {
			srv := newPiServer(t)
			srv.ackFor = a.ack
			err := send(t, srv.path, "t-1", "hello")
			unconfirmed(t, err)
		})
	}
	// A cancellation the caller makes after the peer took the request wakes
	// the blocked ack read and ends the send wrapping context.Canceled. The
	// short private piTimeout keeps the worst case at five seconds.
	t.Run("cancel while the ack is pending", func(t *testing.T) {
		srv := newPiServer(t)
		srv.ackFor = func(piRequest) (string, bool) { return "", true }
		old := piTimeout
		piTimeout = 5 * time.Second
		t.Cleanup(func() { piTimeout = old })
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-srv.taken
			cancel()
		}()
		err := sendPiSocket(ctx, srv.path, "t-1", "hello")
		if err == nil {
			t.Fatal("want an unconfirmed error")
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want one that wraps context.Canceled", err)
		}
	})
	// Refusals before any byte is written are plain errors, not unconfirmed.
	refusals := []struct {
		name string
		id   string
		text string
	}{
		{"empty id", "  ", "hello"},
		{"empty text", "t-1", " \n\t"},
		{"invalid UTF-8 id", "\xff\xfe", "hello"},
		{"invalid UTF-8 text", "t-1", "bad \xff tail"},
	}
	for _, r := range refusals {
		t.Run(r.name+" refused before the write", func(t *testing.T) {
			srv := newPiServer(t)
			err := send(t, srv.path, r.id, r.text)
			if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				t.Errorf("error = %v, want a plain refusal", err)
			}
			var m *mayHaveArrived
			if errors.As(err, &m) {
				t.Errorf("error = %v, want no mayHaveArrived before any write", err)
			}
			if got := srv.next(); got != "" {
				t.Errorf("the refused request was written: %.40q", got)
			}
		})
	}
	t.Run("oversized request refused before the write", func(t *testing.T) {
		srv := newPiServer(t)
		err := send(t, srv.path, "t-1", strings.Repeat("x", piRequestLimit))
		if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want a plain refusal", err)
		}
		if got := srv.next(); got != "" {
			t.Errorf("the oversized request was written: %.40q", got)
		}
	})
}

// TestPiSocketDeadline: the whole exchange shares one budget. A peer that
// never answers ends at the deadline and stays unconfirmed; an earlier caller
// deadline or cancellation still ends the send first.
func TestPiSocketDeadline(t *testing.T) {
	t.Run("silent peer ends at the deadline, unconfirmed", func(t *testing.T) {
		srv := newPiServer(t)
		// Connected, then silent: the fake takes the request, sends nothing
		// back and holds the connection until the cleanup closes the server.
		srv.ackFor = func(piRequest) (string, bool) { return "", true }

		// piTimeout bounds the dial too: a budget a busy machine's dial can
		// use up ends before the write, which is not the case under test.
		old := piTimeout
		piTimeout = 2 * time.Second
		t.Cleanup(func() { piTimeout = old })

		start := time.Now()
		err := send(t, srv.path, "t-1", "hello")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want one that wraps DeadlineExceeded", err)
		}
		unconfirmed(t, err)
		if d := time.Since(start); d > 6*time.Second {
			t.Errorf("the send took %v, want the piTimeout bound", d)
		}
	})
	t.Run("a caller deadline earlier than piTimeout ends the send first", func(t *testing.T) {
		srv := newPiServer(t)
		srv.ackFor = func(piRequest) (string, bool) { return "", true }

		// The caller's deadline covers the dial too, so it gets a budget a busy
		// machine's dial cannot use up; piTimeout is far longer, so only the
		// caller's deadline can end the send inside the bound below.
		old := piTimeout
		piTimeout = time.Minute
		t.Cleanup(func() { piTimeout = old })

		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		err := sendPiSocket(ctx, srv.path, "t-1", "hello")
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want one that wraps DeadlineExceeded", err)
		}
		unconfirmed(t, err)
		if d := time.Since(start); d > 20*time.Second {
			t.Errorf("the send took %v, want the caller's earlier deadline", d)
		}
	})
	// TestPiSocketDeadline/a cancelled caller ends the send first: the
	// cancellation is real, not pre-set, so the dial is already in flight.
	t.Run("a cancelled caller ends the send first", func(t *testing.T) {
		srv := newPiServer(t)
		srv.ackFor = func(piRequest) (string, bool) { return "", true }
		ctx, cancel := context.WithCancel(context.Background())
		// The bound runs from the cancel, not from the start: the dial and the
		// fake's read before it are not the case under test.
		cancelled := make(chan time.Time, 1)
		go func() {
			<-srv.taken
			cancelled <- time.Now()
			cancel()
		}()
		err := sendPiSocket(ctx, srv.path, "t-1", "hello")
		if err == nil {
			t.Fatal("want an error")
		}
		at := <-cancelled
		if d := time.Since(at); d > 3*time.Second {
			t.Errorf("the send took %v after the cancel, want it ended well before piTimeout (%v)", d, piTimeout)
		}
	})
}

// TestPiSocketAckFrameLimit: the peer's first line carries piAckLimit spaces
// and then a valid matching ack. The sender must refuse the whole frame as
// mayHaveArrived: a bounded read that never retains more than piAckLimit
// bytes cannot see a good frame inside one over the limit, and the peer
// keeps the socket open so nothing here waits for EOF. The boundary is
// pinned the other way too: a frame of exactly piAckLimit bytes, newline
// included, is a good ack and the send succeeds.
func TestPiSocketAckFrameLimit(t *testing.T) {
	t.Run("over the limit is unconfirmed even with a valid matching ack inside", func(t *testing.T) {
		srv := newPiServer(t)
		srv.ackFor = func(piRequest) (string, bool) {
			return strings.Repeat(" ", piAckLimit) + `{"ok":true,"id":"t-1"}` + "\n", false
		}
		err := send(t, srv.path, "t-1", "hello")
		unconfirmed(t, err)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want one that wraps DeadlineExceeded", err)
		}
	})
	t.Run("a frame of exactly the limit, newline included, is a good ack", func(t *testing.T) {
		srv := newPiServer(t)
		good := `{"ok":true,"id":"t-1"}` + "\n"
		srv.ackFor = func(piRequest) (string, bool) {
			return strings.Repeat(" ", piAckLimit-len(good)) + good, false
		}
		if err := send(t, srv.path, "t-1", "hello"); err != nil {
			t.Fatalf("sendPiSocket: %v", err)
		}
	})
}

// TestPiSocketAckDuplicateDecodedKeys: a repeated contract key under an
// escaped spelling, o\u006b for ok and i\u0064 for id, decodes to the same
// name as the key before it. The sender must refuse both frames as
// mayHaveArrived: uniqueness is checked on the decoded key names, so neither
// a raw substring count nor a map that folds duplicates can pass them.
func TestPiSocketAckDuplicateDecodedKeys(t *testing.T) {
	acks := []struct {
		name string
		id   string
		ack  string
	}{
		{"ok repeated as o\\u006b", "r", `{"ok":false,"o\u006b":true,"id":"r"}` + "\n"},
		{"id repeated as i\\u0064", "t-1", `{"ok":true,"i\u0064":"t-1","id":"t-1"}` + "\n"},
	}
	for _, a := range acks {
		t.Run(a.name, func(t *testing.T) {
			srv := newPiServer(t)
			srv.ackFor = func(piRequest) (string, bool) { return a.ack, false }
			unconfirmed(t, send(t, srv.path, a.id, "hello"))
		})
	}
}

// TestPiSocketDialFailure: a path with no listener is a plain error; nothing
// reached a peer and the caller may fall back.
func TestPiSocketDialFailure(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "pi")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	err = sendPiSocket(context.Background(), filepath.Join(dir, "absent"), "t-1", "hello")
	if err == nil {
		t.Fatal("want a dial error")
	}
	var m *mayHaveArrived
	if errors.As(err, &m) {
		t.Errorf("error = %v, want a plain dial error, not unconfirmed", err)
	}

	// A socket file whose listener is gone: connection refused, same class.
	srvL, serr := net.Listen("unix", filepath.Join(dir, "stale"))
	if serr != nil {
		t.Skipf("unix sockets are not available: %v", serr)
	}
	stalePath := srvL.Addr().String()
	srvL.Close()
	err = sendPiSocket(context.Background(), stalePath, "t-1", "hello")
	if err == nil || errors.As(err, &m) {
		t.Errorf("error = %v, want a plain refusal for a dead listener", err)
	}
}
