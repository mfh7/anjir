package deliver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// nativeTimeout (a variable so a test can shorten it) bounds the dial and the write of the socket path, so a dead
// socket leaves time for the fallback inside the caller's deadline.
var nativeTimeout = 10 * time.Second

// mayHaveArrived is the error of a socket write that reached the peer, wholly
// or in part, and then failed or timed out. It wraps context.DeadlineExceeded
// or context.Canceled, so the caller treats the message as maybe delivered.
type mayHaveArrived struct{ err error }

func (e *mayHaveArrived) Error() string { return e.err.Error() }
func (e *mayHaveArrived) Unwrap() error { return e.err }

// userLine is the JSON line Claude Code reads from its messaging socket.
type userLine struct {
	Type    string      `json:"type"`
	Message userMessage `json:"message"`
}

type userMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// encodeLine returns {"type":"user","message":{"role":"user","content":text}}
// and a newline, with non-ASCII text kept as it is.
func encodeLine(text string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(userLine{Type: "user", Message: userMessage{Role: "user", Content: text}}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sendSocket writes the message as one JSON line to the unix socket at path.
// A dial error or a write that accepted no byte is a plain error: nothing
// reached the peer and the caller may fall back. Once a byte was accepted, a
// failure is a *mayHaveArrived.
func sendSocket(ctx context.Context, path, text string) error {
	line, err := encodeLine(text)
	if err != nil {
		return err
	}
	sctx, cancel := context.WithTimeout(ctx, nativeTimeout)
	defer cancel()

	var d net.Dialer
	conn, err := d.DialContext(sctx, "unix", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := sctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(sctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	n, err := conn.Write(line)
	if err == nil {
		return nil
	}
	if n == 0 {
		return err
	}
	cause := context.DeadlineExceeded
	if ctx.Err() == context.Canceled {
		cause = context.Canceled
	}
	return &mayHaveArrived{err: fmt.Errorf("deliver: the socket took %d of %d bytes and then failed (%v): %w", n, len(line), err, cause)}
}
