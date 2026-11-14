package herdr

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// eventServer is a fake herdr event server for the event stream tests. It
// listens on a loopback TCP address and is reached through the client's own
// dial field, never through the real herdr socket; path is the socket path the
// client is told about and never dials. It records the request line of every connection and
// hands each connection to handle.
type eventServer struct {
	t    *testing.T
	path string
	addr string
	ln   net.Listener
	stop chan struct{}

	mu    sync.Mutex
	reqs  []string
	conns int
}

func newEventServer(t *testing.T, handle func(s *eventServer, conn net.Conn, req string)) *eventServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &eventServer{t: t, path: filepath.Join(os.TempDir(), "herdr-test.sock"), addr: ln.Addr().String(), ln: ln, stop: make(chan struct{})}
	t.Cleanup(func() {
		close(s.stop)
		ln.Close()
	})
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
			go func() {
				defer conn.Close()
				line, err := bufio.NewReader(conn).ReadString('\n')
				if err != nil {
					return
				}
				s.mu.Lock()
				s.reqs = append(s.reqs, line)
				s.mu.Unlock()
				handle(s, conn, line)
			}()
		}
	}()
	return s
}

func (s *eventServer) waitConns(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		got := s.conns
		s.mu.Unlock()
		if got >= n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("server saw fewer than %d connections", n)
}

func (s *eventServer) request(t *testing.T, i int) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		if len(s.reqs) > i {
			req := s.reqs[i]
			s.mu.Unlock()
			return req
		}
		s.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("server did not record request %d", i)
	return ""
}

// writeOK writes the success reply frame herdr sends for events.subscribe.
func writeOK(conn net.Conn) {
	conn.Write([]byte(`{"id":"events.subscribe","result":{"type":"subscription_started"}}` + "\n"))
}

// writeEvent writes one subscription event frame.
func writeEvent(conn net.Conn, kind string, data any) {
	b, err := json.Marshal(map[string]any{"event": kind, "data": data})
	if err != nil {
		panic(err)
	}
	conn.Write(append(b, '\n'))
}

// newEventClient returns a Client pointed at the fake server. The dial lives
// on this client alone, so nothing global is restored and a subscription
// goroutine that outlives the test cannot race a cleanup.
func newEventClient(s *eventServer) *Client {
	c := New(&fakeRunner{})
	c.Socket = s.path
	c.dialConn = func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", s.addr)
	}
	return c
}

func TestSubscribeRequestLine(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1"); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	got := s.request(t, 0)
	want := `{"id":"events.subscribe","method":"events.subscribe","params":{"subscriptions":[{"type":"pane.agent_status_changed","pane_id":"pane-1"}]}}` + "\n"
	if got != want {
		t.Fatalf("request line:\n got %q\nwant %q", got, want)
	}
}

func TestSubscribeOutputMatchedRequestLine(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sub := Subscription{
		Type:   EventOutputMatched,
		PaneID: "pane-1",
		Source: "visible",
		Match:  &OutputMatch{Type: "substring", Value: "done"},
	}
	if _, err := c.SubscribeAll(ctx, sub); err != nil {
		t.Fatalf("SubscribeAll: %v", err)
	}
	got := s.request(t, 0)
	want := `{"id":"events.subscribe","method":"events.subscribe","params":{"subscriptions":[{"type":"pane.output_matched","pane_id":"pane-1","source":"visible","match":{"type":"substring","value":"done"}}]}}` + "\n"
	if got != want {
		t.Fatalf("request line:\n got %q\nwant %q", got, want)
	}
}

func TestSubscribeRejectsInvalidSubscriptions(t *testing.T) {
	// The server accepts and completes a handshake, so a subscription that
	// passes validation succeeds here: the test fails on the bypass, not on a
	// missing socket.
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cases := []struct {
		name string
		call func() error
	}{
		{"no kinds", func() error { _, err := c.Subscribe(ctx); return err }},
		{"bare pane kind", func() error { _, err := c.Subscribe(ctx, EventAgentStatusChanged); return err }},
		{"bare scroll kind", func() error { _, err := c.Subscribe(ctx, EventScrollChanged); return err }},
		{"output without source and match", func() error {
			_, err := c.Subscribe(ctx, EventOutputMatched+":pane-1")
			return err
		}},
		{"no subscriptions", func() error { _, err := c.SubscribeAll(ctx); return err }},
		{"output without match", func() error {
			_, err := c.SubscribeAll(ctx, Subscription{Type: EventOutputMatched, PaneID: "p", Source: "visible"})
			return err
		}},
		{"output with bad source", func() error {
			_, err := c.SubscribeAll(ctx, Subscription{Type: EventOutputMatched, PaneID: "p", Source: "bogus",
				Match: &OutputMatch{Type: "substring", Value: "x"}})
			return err
		}},
		{"output with bad match type", func() error {
			_, err := c.SubscribeAll(ctx, Subscription{Type: EventOutputMatched, PaneID: "p", Source: "visible",
				Match: &OutputMatch{Type: "bogus", Value: "x"}})
			return err
		}},
		{"empty kind", func() error { _, err := c.SubscribeAll(ctx, Subscription{}); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if err == nil {
				t.Fatal("invalid subscription was accepted")
			}
			if !strings.Contains(err.Error(), "events subscribe: ") {
				t.Fatalf("error is not a validation error: %v", err)
			}
		})
	}
}

func TestSubscribeHandshakeRejectsBadReplies(t *testing.T) {
	replies := []struct {
		name  string
		reply string
	}{
		{"null result", `{"id":"events.subscribe","result":null}`},
		{"empty result", `{"id":"events.subscribe","result":{}}`},
		{"wrong id", `{"id":"other","result":{"type":"subscription_started"}}`},
		{"missing result", `{"id":"events.subscribe"}`},
		{"error frame", `{"id":"events.subscribe","error":{"code":"invalid_request","message":"bad subscriptions"}}`},
	}
	for _, tc := range replies {
		t.Run(tc.name, func(t *testing.T) {
			s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
				conn.Write([]byte(tc.reply + "\n"))
			})
			c := newEventClient(s)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if _, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1"); err == nil {
				t.Fatalf("Subscribe accepted reply %s", tc.reply)
			}
		})
	}
}

func TestSubscribeErrorReply(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		conn.Write([]byte(`{"id":"events.subscribe","error":{"code":"invalid_request","message":"bad subscriptions"}}` + "\n"))
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1")
	if err == nil {
		t.Fatal("Subscribe succeeded on an error reply")
	}
	if !strings.Contains(err.Error(), "bad subscriptions") {
		t.Fatalf("error does not carry the reply text: %v", err)
	}
}

func TestSubscribeAgentStatusEvent(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		writeEvent(conn, EventAgentStatusChanged, map[string]any{
			"pane_id":      "pane-1",
			"workspace_id": "ws-1",
			"agent_status": "blocked",
			"agent":        "claude",
			"title":        "ignored",
		})
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	select {
	case ev := <-ch:
		if ev.Kind != EventAgentStatusChanged {
			t.Errorf("Kind = %q", ev.Kind)
		}
		if ev.PaneID != "pane-1" {
			t.Errorf("PaneID = %q", ev.PaneID)
		}
		if ev.WorkspaceID != "ws-1" {
			t.Errorf("WorkspaceID = %q", ev.WorkspaceID)
		}
		if ev.Status != "blocked" {
			t.Errorf("Status = %q", ev.Status)
		}
		if ev.Agent != "claude" {
			t.Errorf("Agent = %q", ev.Agent)
		}
		if !strings.Contains(string(ev.Raw), `"pane_id":"pane-1"`) {
			t.Errorf("Raw does not hold the event line: %s", ev.Raw)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event received")
	}
}

func TestSubscribeOutputAndScrollEvents(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		writeEvent(conn, EventOutputMatched, map[string]any{
			"pane_id": "pane-1", "matched_line": "done", "read": map[string]any{
				"pane_id": "pane-1", "workspace_id": "ws-1", "tab_id": "tab-1",
				"source": "visible", "format": "text", "text": "done",
				"revision": 7, "truncated": false,
			},
		})
		writeEvent(conn, EventScrollChanged, map[string]any{
			"pane_id": "pane-2", "workspace_id": "ws-1", "scroll": map[string]any{
				"offset_from_bottom": 3, "max_offset_from_bottom": 9, "viewport_rows": 24,
			},
		})
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.SubscribeAll(ctx,
		Subscription{Type: EventOutputMatched, PaneID: "pane-1", Source: "visible",
			Match: &OutputMatch{Type: "substring", Value: "done"}},
		Subscription{Type: EventScrollChanged, PaneID: "pane-2"},
	)
	if err != nil {
		t.Fatalf("SubscribeAll: %v", err)
	}
	select {
	case ev := <-ch:
		if ev.Kind != EventOutputMatched || ev.PaneID != "pane-1" {
			t.Fatalf("output event = %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no output event")
	}
	select {
	case ev := <-ch:
		if ev.Kind != EventScrollChanged || ev.PaneID != "pane-2" || ev.WorkspaceID != "ws-1" {
			t.Fatalf("scroll event = %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no scroll event")
	}
}

func TestSubscribeSkipsUnknownAndMalformed(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		writeEvent(conn, "workspace.created", map[string]any{"workspace_id": "ws-1"})
		conn.Write([]byte("not json\n"))
		writeEvent(conn, EventAgentStatusChanged, map[string]any{
			"pane_id": "pane-2", "workspace_id": "ws-1", "agent_status": "idle",
		})
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-2")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	select {
	case ev := <-ch:
		if ev.PaneID != "pane-2" {
			t.Fatalf("first event is %+v, want the valid one", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event received")
	}
	if got := c.Dropped(); got != 1 {
		t.Fatalf("Dropped = %d, want 1 (the malformed line)", got)
	}
}

func TestSubscribeSkipsInvalidKnownEvents(t *testing.T) {
	invalid := []string{
		`{"event":"pane.agent_status_changed","data":null}`,
		`{"event":"pane.agent_status_changed","data":{}}`,
		`{"event":"pane.agent_status_changed","data":{"pane_id":"p","workspace_id":"w"}}`,
		`{"event":"pane.agent_status_changed","data":{"pane_id":"","workspace_id":"w","agent_status":"idle"}}`,
		`{"event":"pane.output_matched","data":{"pane_id":"p","matched_line":"x"}}`,
		`{"event":"pane.output_matched","data":{"pane_id":"p","matched_line":"x","read":null}}`,
		`{"event":"pane.scroll_changed","data":{"pane_id":"p","scroll":{}}}`,
		`{"event":"pane.scroll_changed","data":{"pane_id":"p","workspace_id":"w","scroll":null}}`,
		`null`,
	}
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		for _, line := range invalid {
			conn.Write([]byte(line + "\n"))
		}
		writeEvent(conn, EventAgentStatusChanged, map[string]any{
			"pane_id": "pane-1", "workspace_id": "ws-1", "agent_status": "idle",
		})
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	select {
	case ev := <-ch:
		if ev.PaneID != "pane-1" {
			t.Fatalf("first event is %+v, want the valid one", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event received")
	}
	if got := c.Dropped(); got != int64(len(invalid)) {
		t.Fatalf("Dropped = %d, want %d", got, len(invalid))
	}
}

func TestSubscribeTooLongLineReconnects(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		conn.Write([]byte(strings.Repeat("a", maxEventLine+10)))
		<-s.stop
	})
	c := newEventClient(s)
	slept := make(chan time.Duration, 4)
	c.sleeper = func(ctx context.Context, d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		default:
		}
		slept <- d
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1"); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	select {
	case d := <-slept:
		if d != initialBackoff {
			t.Fatalf("backoff = %v, want %v", d, initialBackoff)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a too long line did not end the stream")
	}
}

func TestSubscribeReconnectsWithBackoff(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		s.mu.Lock()
		n := s.conns
		s.mu.Unlock()
		if n == 1 {
			writeEvent(conn, EventAgentStatusChanged, map[string]any{
				"pane_id": "pane-1", "workspace_id": "ws-1", "agent_status": "idle",
			})
		}
	})
	c := newEventClient(s)
	slept := make(chan time.Duration, 16)
	c.sleeper = func(ctx context.Context, d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		default:
		}
		slept <- d
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	// The first connection delivers one event, then drops.
	select {
	case ev := <-ch:
		if ev.Kind != EventAgentStatusChanged {
			t.Fatalf("first event = %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no event from the first connection")
	}
	// Every reconnect emits stream.resumed.
	select {
	case ev := <-ch:
		if ev.Kind != EventStreamResumed {
			t.Fatalf("event after reconnect = %+v, want stream.resumed", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no stream.resumed after reconnect")
	}
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond}
	for i, w := range want {
		select {
		case d := <-slept:
			if d != w {
				t.Fatalf("backoff %d = %v, want %v", i, d, w)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no backoff %d recorded", i)
		}
	}
}

func TestSubscribeBackoffResetsAfterEvents(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		s.mu.Lock()
		n := s.conns
		s.mu.Unlock()
		if n == 3 {
			writeEvent(conn, EventAgentStatusChanged, map[string]any{
				"pane_id": "pane-1", "workspace_id": "ws-1", "agent_status": "idle",
			})
		}
	})
	c := newEventClient(s)
	slept := make(chan time.Duration, 16)
	c.sleeper = func(ctx context.Context, d time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		default:
		}
		slept <- d
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1"); err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	// Two connections drop without events, so the backoff doubles; the third
	// delivers an event, so the next backoff starts over.
	want := []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 100 * time.Millisecond}
	for i, w := range want {
		select {
		case d := <-slept:
			if d != w {
				t.Fatalf("backoff %d = %v, want %v", i, d, w)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no backoff %d recorded", i)
		}
	}
}

func TestSubscribeMissingSocketNoRetry(t *testing.T) {
	c := New(&fakeRunner{})
	c.Socket = filepath.Join(os.TempDir(), "missing-herdr-test.sock")
	c.dialConn = func(context.Context, string, string) (net.Conn, error) {
		return nil, fmt.Errorf("no such file or directory")
	}
	slept := false
	c.sleeper = func(ctx context.Context, d time.Duration) bool {
		slept = true
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1"); err == nil {
		t.Fatal("Subscribe succeeded on a missing socket")
	}
	if slept {
		t.Fatal("Subscribe retried a missing socket on the first call")
	}
}

func TestSubscribeSlowConsumerDropsOldest(t *testing.T) {
	const total = 100
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		for i := 0; i < total; i++ {
			writeEvent(conn, EventAgentStatusChanged, map[string]any{
				"pane_id": fmt.Sprintf("pane-%d", i), "workspace_id": "ws-1", "agent_status": "idle",
			})
		}
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-0")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	// Do not read: the buffer fills and the oldest events are dropped.
	deadline := time.Now().Add(3 * time.Second)
	for c.Dropped() < total-eventBuffer && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := c.Dropped(); got != total-eventBuffer {
		t.Fatalf("Dropped = %d, want %d", got, total-eventBuffer)
	}
	for i := total - eventBuffer; i < total; i++ {
		select {
		case ev := <-ch:
			want := fmt.Sprintf("pane-%d", i)
			if ev.PaneID != want {
				t.Fatalf("event %d = %q, want %q", i, ev.PaneID, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("no event %d", i)
		}
	}
}

func TestSubscribeCancelClosesPromptly(t *testing.T) {
	s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
		writeOK(conn)
		<-s.stop
	})
	c := newEventClient(s)
	ctx, cancel := context.WithCancel(context.Background())
	ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":pane-1")
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("channel delivered an event after cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("channel did not close after cancel")
	}
}
