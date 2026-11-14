package herdr

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Event kinds the client maps. herdr also sends other kinds; those are
// skipped.
const (
	EventAgentStatusChanged = "pane.agent_status_changed"
	EventOutputMatched      = "pane.output_matched"
	EventScrollChanged      = "pane.scroll_changed"
	// EventStreamResumed is synthetic: the client emits it after a reconnect,
	// so the consumer knows events may have been missed.
	EventStreamResumed = "stream.resumed"
)

// Event is one herdr subscription event. Kind is the event type; the other
// fields are filled for the kinds that carry them. Raw is the whole event
// line as herdr sent it.
type Event struct {
	Kind        string
	PaneID      string
	WorkspaceID string
	Status      string
	Agent       string
	Raw         json.RawMessage
}

// Subscription is one events.subscribe entry. Type is required. herdr also
// requires PaneID for the pane event kinds, and Source and Match for
// pane.output_matched.
type Subscription struct {
	Type   string
	PaneID string
	Source string
	Match  *OutputMatch
}

// OutputMatch is the text pane.output_matched looks for. Type is "substring"
// or "regex".
type OutputMatch struct {
	Type  string
	Value string
}

const (
	// eventBuffer is how many events the channel holds before the oldest is
	// dropped for a slow consumer.
	eventBuffer = 64
	// maxEventLine is the longest event line the client accepts.
	maxEventLine = 1 << 20
	// subscribeRequestID is the id of the one request sent on a connection.
	// Each connection carries a single request, so a fixed id is enough.
	subscribeRequestID = "events.subscribe"
	// subscriptionStarted is the result type of a successful subscribe reply.
	subscriptionStarted = "subscription_started"
	// initialBackoff and maxBackoff bound the wait between reconnects.
	initialBackoff = 100 * time.Millisecond
	maxBackoff     = 5 * time.Second
)

// errUnknownKind marks a well-formed event of a kind the client does not map.
var errUnknownKind = errors.New("unknown event kind")

// readSources are the values herdr accepts for a subscription source.
var readSources = map[string]bool{
	"visible":          true,
	"recent":           true,
	"recent_unwrapped": true,
	"detection":        true,
}

// subscriptionWire is one entry of the events.subscribe params, in the shape
// the herdr schema requires.
type subscriptionWire struct {
	Type   string           `json:"type"`
	PaneID string           `json:"pane_id,omitempty"`
	Source string           `json:"source,omitempty"`
	Match  *outputMatchWire `json:"match,omitempty"`
}

type outputMatchWire struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type subscribeParams struct {
	Subscriptions []subscriptionWire `json:"subscriptions"`
}

type subscribeRequest struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params subscribeParams `json:"params"`
}

type subscribeReply struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Subscribe opens herdr's event stream for the given kinds and returns a
// channel of events. Each kind is a subscription type such as
// "pane.agent_status_changed"; a kind may carry the pane it applies to as
// "pane.agent_status_changed:pane-1", which herdr requires for the pane event
// kinds. pane.output_matched also needs a source and a match, so it goes
// through SubscribeAll.
//
// The first connection is made before Subscribe returns, so a missing socket
// or an error reply is an error here. After that the stream reconnects with
// backoff and emits EventStreamResumed; the channel closes only when ctx is
// done.
func (c *Client) Subscribe(ctx context.Context, kinds ...string) (<-chan Event, error) {
	if len(kinds) == 0 {
		return nil, fmt.Errorf("events subscribe: no event kinds")
	}
	subs := make([]Subscription, 0, len(kinds))
	for _, k := range kinds {
		kind, pane, _ := strings.Cut(k, ":")
		subs = append(subs, Subscription{Type: kind, PaneID: pane})
	}
	return c.SubscribeAll(ctx, subs...)
}

// SubscribeAll opens herdr's event stream for the given subscriptions. It is
// the form for pane.output_matched, which needs a source and a match.
func (c *Client) SubscribeAll(ctx context.Context, subs ...Subscription) (<-chan Event, error) {
	if len(subs) == 0 {
		return nil, fmt.Errorf("events subscribe: no subscriptions")
	}
	wire := make([]subscriptionWire, 0, len(subs))
	for _, s := range subs {
		if err := validateSubscription(s); err != nil {
			return nil, fmt.Errorf("events subscribe: %w", err)
		}
		w := subscriptionWire{Type: s.Type, PaneID: s.PaneID, Source: s.Source}
		if s.Match != nil {
			w.Match = &outputMatchWire{Type: s.Match.Type, Value: s.Match.Value}
		}
		wire = append(wire, w)
	}
	conn, err := c.dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("events subscribe: %w", err)
	}
	ec := newEventConn(conn)
	stop := watchClose(ctx, conn)
	if err := c.handshake(ec, wire); err != nil {
		stop()
		conn.Close()
		return nil, err
	}
	ch := make(chan Event, eventBuffer)
	go c.stream(ctx, ec, stop, wire, ch)
	return ch, nil
}

// validateSubscription checks the fields herdr requires for a subscription.
func validateSubscription(s Subscription) error {
	if s.Type == "" {
		return fmt.Errorf("empty event kind")
	}
	switch s.Type {
	case EventAgentStatusChanged, EventScrollChanged:
		if s.PaneID == "" {
			return fmt.Errorf("%s needs a pane id (kind:pane_id)", s.Type)
		}
	case EventOutputMatched:
		if s.PaneID == "" {
			return fmt.Errorf("%s needs a pane id", s.Type)
		}
		if !readSources[s.Source] {
			return fmt.Errorf("%s needs a source (visible, recent, recent_unwrapped or detection)", s.Type)
		}
		if s.Match == nil {
			return fmt.Errorf("%s needs a match", s.Type)
		}
		if s.Match.Type != "substring" && s.Match.Type != "regex" {
			return fmt.Errorf("%s match type %q is not substring or regex", s.Type, s.Match.Type)
		}
	}
	return nil
}

// Dropped reports how many events were dropped: malformed lines and events
// discarded because the consumer was slower than the stream.
func (c *Client) Dropped() int64 {
	return c.dropped.Load()
}

// socketPath is the herdr unix socket: the Client's setting, then
// $HERDR_SOCKET_PATH, then ~/.config/herdr/herdr.sock.
func (c *Client) socketPath() string {
	if c.Socket != "" {
		return c.Socket
	}
	if p := os.Getenv("HERDR_SOCKET_PATH"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".config", "herdr", "herdr.sock")
	}
	return filepath.Join(home, ".config", "herdr", "herdr.sock")
}

// dialFunc is a socket dial: the address is the herdr socket path.
type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// dial opens the herdr socket. A test sets c.dialConn on its own client (a
// loopback TCP dial of its fake server); nil means the real unix dial, which
// under test refuses, so no test reaches a real herdr socket.
func (c *Client) dial(ctx context.Context) (net.Conn, error) {
	addr := c.socketPath()
	if c.dialConn != nil {
		return c.dialConn(ctx, "unix", addr)
	}
	if err := guardRealHerdr(); err != nil {
		return nil, err
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", addr)
}

// eventConn is a connection with the reader that keeps the bytes buffered
// after the handshake reply.
type eventConn struct {
	net.Conn
	r *bufio.Reader
}

func newEventConn(conn net.Conn) *eventConn {
	return &eventConn{Conn: conn, r: bufio.NewReaderSize(conn, maxEventLine)}
}

// watchClose closes conn when ctx is done. The returned func stops the
// watcher; it must be called when the connection ends.
func watchClose(ctx context.Context, conn net.Conn) func() {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-done:
		}
	}()
	return func() { close(done) }
}

// handshake sends the subscribe request and reads the first reply frame. Only
// a success frame with the request's id and a subscription_started result
// starts the stream.
func (c *Client) handshake(ec *eventConn, subs []subscriptionWire) error {
	req := subscribeRequest{
		ID:     subscribeRequestID,
		Method: "events.subscribe",
		Params: subscribeParams{Subscriptions: subs},
	}
	line, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("events subscribe: %w", err)
	}
	if _, err := ec.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("events subscribe: %w", err)
	}
	reply, err := readLine(ec.r)
	if err != nil {
		return fmt.Errorf("events subscribe: %w", err)
	}
	var rep subscribeReply
	if err := json.Unmarshal(reply, &rep); err != nil {
		return fmt.Errorf("events subscribe: cannot parse herdr reply: %v", err)
	}
	if rep.Error != nil {
		return fmt.Errorf("events subscribe: %s: %s", rep.Error.Code, rep.Error.Message)
	}
	if rep.ID != subscribeRequestID {
		return fmt.Errorf("events subscribe: reply id %q does not match request %q", rep.ID, subscribeRequestID)
	}
	var res struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(rep.Result, &res); err != nil || res.Type != subscriptionStarted {
		return fmt.Errorf("events subscribe: unexpected reply result %s", clip(string(rep.Result), 200))
	}
	return nil
}

// stream reads events until ctx is done, reconnecting with backoff whenever
// the connection drops.
func (c *Client) stream(ctx context.Context, ec *eventConn, stop func(), subs []subscriptionWire, ch chan Event) {
	defer close(ch)
	backoff := initialBackoff
	for {
		n, _ := c.readEvents(ctx, ec, ch)
		stop()
		ec.Close()
		if ctx.Err() != nil {
			return
		}
		if n > 0 {
			// The connection worked; start the backoff over.
			backoff = initialBackoff
		}
		for {
			if !c.sleep(ctx, backoff) {
				return
			}
			backoff = min(2*backoff, maxBackoff)
			conn, err := c.dial(ctx)
			if err != nil {
				continue
			}
			ec = newEventConn(conn)
			stop = watchClose(ctx, conn)
			if err := c.handshake(ec, subs); err != nil {
				stop()
				conn.Close()
				continue
			}
			break
		}
		if !c.send(ctx, ch, Event{Kind: EventStreamResumed}) {
			return
		}
	}
}

// readEvents reads and delivers events from one connection until it fails.
// It returns how many events it delivered.
func (c *Client) readEvents(ctx context.Context, ec *eventConn, ch chan Event) (int, error) {
	n := 0
	for {
		line, err := readLine(ec.r)
		if err != nil {
			return n, err
		}
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		ev, err := parseEvent(line)
		if errors.Is(err, errUnknownKind) {
			continue
		}
		if err != nil {
			c.dropped.Add(1)
			continue
		}
		if !c.send(ctx, ch, ev) {
			return n, ctx.Err()
		}
		n++
	}
}

// readLine reads one newline-terminated line. A line longer than maxEventLine
// is an error.
func readLine(r *bufio.Reader) ([]byte, error) {
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return nil, fmt.Errorf("event line longer than %d bytes", maxEventLine)
	}
	if err != nil {
		return nil, err
	}
	return line, nil
}

// send delivers ev without ever blocking the reader: when the buffer is full
// the oldest event is dropped and counted.
func (c *Client) send(ctx context.Context, ch chan Event, ev Event) bool {
	for {
		select {
		case ch <- ev:
			return true
		case <-ctx.Done():
			return false
		default:
		}
		select {
		case <-ch:
			c.dropped.Add(1)
		default:
		}
	}
}

// sleep waits for d, or returns false when ctx is done first. Tests replace
// the sleeper to record the backoff without waiting.
func (c *Client) sleep(ctx context.Context, d time.Duration) bool {
	if c.sleeper != nil {
		return c.sleeper(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
