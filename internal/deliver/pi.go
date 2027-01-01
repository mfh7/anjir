package deliver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
	"unicode/utf8"
)

// The native Pi delivery socket carries one message into one Pi session. The
// wire comes from the reference v1 Pi extension: the session's extension
// listens at <session home>/anjir.sock and answers one delivery with one
// matching ack.
//
// The v2 frames, the contract a later extension is written against:
//
//	request>{"id":"<opaque>","text":"<message>"}\n
//	ack<{"ok":true,"id":"<the same opaque id>"}\n
//
// One JSON object on one physical line per frame, newline-terminated. Within
// the JSON string an embedded newline is escaped as \n, so the text reaches
// the session whole no matter how many lines it carries. The id is the
// caller's, stable and opaque: it is the key a swallowed send is reported
// with, never a fact the receiver interprets.
//
// sendPiSocket is the sender: one dial, one write, one ack read, no implicit
// retry. The later Deliver dispatcher wires it, with the live socket from the
// ledger and the pane's own ownership checks still in front of it.
//
// An ack tells that the Pi session accepted the delivery, so the text may be
// queued or injected; it says nothing about the agent having read it. Whether
// the session is alive and the delivery belongs to it is the caller's check.

// piRequestLimit bounds one request frame. A larger request is refused before
// any byte is written, so the refused send keeps the safe fallback to the
// inbox.
const piRequestLimit = 8 << 20

// piAckLimit bounds one ack frame. A peer that sends more, or stops inside
// one, is unconfirmed: the request itself already went through.
const piAckLimit = 64 << 10

// piTimeout (a variable, so a test can shorten it) bounds the whole exchange:
// the dial, the write and the ack read share one budget. An earlier deadline
// or cancellation of the caller's ctx still ends the send first.
var piTimeout = 10 * time.Second

// piRequest is one request frame: the caller's opaque id and the text.
type piRequest struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// piAckLine is one ack frame: ok true and the id of the delivery it
// confirms. The strict decode reads the same two names straight from the
// wire; the struct stays the shape the later dispatcher writes.
type piAckLine struct {
	OK bool   `json:"ok"`
	ID string `json:"id"`
}

// sendPiSocket delivers text into the Pi session that serves the endpoint at
// path, as one request frame with the id the caller supplied, and waits for the
// matching ack. The endpoint is a unix socket on macOS and Linux and a named
// pipe address file on Windows.
//
// A refusal before the write is a plain error: an empty or invalid-UTF-8 id
// or text, a frame over piRequestLimit, a dial failure or a write that
// accepted no byte. Nothing reached the peer, so such a failure may fall back
// to the inbox.
//
// Once a byte was accepted, every later failure is a *mayHaveArrived: a
// failed write, a deadline or cancellation, and every unconfirmed read of the
// ack. The text may already be in the session's queue, so a byte that left
// leaves no fallback and takes no retry.
func sendPiSocket(ctx context.Context, path, id, text string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("deliver: empty delivery id")
	}
	if !utf8.ValidString(id) {
		return errors.New("deliver: the delivery id is not valid UTF-8")
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("deliver: empty delivery text")
	}
	if !utf8.ValidString(text) {
		return errors.New("deliver: the delivery text is not valid UTF-8")
	}
	frame, err := encodePiRequest(id, text)
	if err != nil {
		return err
	}
	sctx, cancel := context.WithTimeout(ctx, piTimeout)
	defer cancel()

	conn, derr := dialPiSocket(sctx, path)
	if derr != nil {
		return derr
	}
	defer conn.Close()
	if dl, ok := sctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	stop := context.AfterFunc(sctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	n, werr := conn.Write(frame)
	switch {
	case werr == nil:
		if aerr := readPiAck(conn, sctx, id); aerr != nil {
			return &mayHaveArrived{err: aerr}
		}
		return nil
	case n == 0:
		return werr
	default:
		return &mayHaveArrived{err: fmt.Errorf("deliver: the delivery socket took %d of %d bytes and then failed (%v): %w", n, len(frame), werr, piCause(sctx))}
	}
}

// encodePiRequest builds the one request frame, a {"id":...,"text":...} line
// with HTML escaping off: Unicode rides as it is and an embedded newline is
// escaped as \n, so the frame stays one line. A frame over piRequestLimit is
// refused whole, before any byte is written.
func encodePiRequest(id, text string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(piRequest{ID: id, Text: text}); err != nil {
		return nil, err
	}
	if buf.Len() > piRequestLimit {
		return nil, fmt.Errorf("deliver: the request frame of %d bytes exceeds the %d-byte limit", buf.Len(), piRequestLimit)
	}
	return buf.Bytes(), nil
}

// piCause names the context error a bounded exchange ended with: the caller's
// own cancellation first, the send's deadline otherwise.
func piCause(sctx context.Context) error {
	if err := sctx.Err(); err != nil {
		return err
	}
	return context.DeadlineExceeded
}

// readPiAck reads the one ack frame and stops at its newline: a real
// extension sends the ack and keeps the connection open, so nothing waits
// for EOF. The read holds at most piAckLimit bytes, and a frame of that size
// without a newline inside is unconfirmed. Every ending but one good frame is
// one error (which piCause wraps when the caller cancelled): the read cut
// short, a frame over the limit, unparseable JSON, a key outside the
// contract, ok not the literal true, a repeated or non-string or different
// id.
func readPiAck(conn net.Conn, sctx context.Context, id string) error {
	line, rerr := readAckLine(conn, piAckLimit)
	switch {
	case errors.Is(rerr, errAckTooLong):
		return fmt.Errorf("deliver: the ack frame exceeds the %d-byte limit: %w", piAckLimit, piCause(sctx))
	case rerr != nil:
		return fmt.Errorf("deliver: the ack read failed (%v): %w", rerr, piCause(sctx))
	}
	if derr := decodePiAck(line, id); derr != nil {
		return fmt.Errorf("%w: %w", derr, piCause(sctx))
	}
	return nil
}

// errAckTooLong marks an ack line over the caller's limit.
var errAckTooLong = errors.New("deliver: the ack frame exceeds the limit")

// readAckLine reads one newline-terminated frame from r. The io.LimitedReader
// of limit bytes caps what is ever read and held: readOneByte fills the frame
// byte by byte until its newline, and a newline that would not fit any more
// ends as errAckTooLong with the frame never grown. The boundary is inclusive
// one way: a frame of limit bytes including the newline fits.
func readAckLine(r io.Reader, limit int) (string, error) {
	lr := &io.LimitedReader{R: r, N: int64(limit)}
	var line []byte
	for {
		b, err := readOneByte(lr)
		if err != nil {
			return "", err
		}
		if b == '\n' {
			return string(line), nil
		}
		line = append(line, b)
		if lr.N == 0 {
			// The limit is gone and no newline came: whatever follows is one
			// frame over the limit.
			return "", errAckTooLong
		}
	}
}

// readOneByte reads one byte out of the LimitedReader: its N is the only
// bound, the deadline of conn bounds every wait, one read of one byte keeps
// nothing buffered beyond what the frame already holds.
func readOneByte(lr *io.LimitedReader) (byte, error) {
	var one [1]byte
	if _, err := io.ReadFull(lr, one[:]); err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return 0, io.EOF
		}
		return 0, err
	}
	return one[0], nil
}

// decodePiAck checks one ack line against the contract: exactly the two keys
// ok and id on the decoded names, ok the literal true, id one JSON string
// equal to the delivered id. encoding/json matches keys case-insensitively
// and folds a repeated key into one map entry, so the line is parsed as an
// ordered list of decoded name and raw value pairs instead: a repeated key,
// however spelled on the wire, shows as two pairs and is refused here.
func decodePiAck(line, id string) error {
	fields, err := parseAckFields(line)
	if err != nil {
		return err
	}
	// Members seen once fill ok and id; a second member of the same decoded
	// name, whichever spelling, or a key outside the contract, is an extra
	// that names the refusal with every key on the wire.
	var okRaw, idRaw json.RawMessage
	var extras []string
	seen := map[string]int{}
	for _, f := range fields {
		seen[f.key]++
	}
	for _, f := range fields {
		switch {
		case f.key == "ok" && okRaw == nil:
			okRaw = f.val
		case f.key == "id" && idRaw == nil:
			idRaw = f.val
		default:
			extras = append(extras, f.key)
		}
	}
	if len(fields) != 2 || len(extras) > 0 || seen["ok"] != 1 || seen["id"] != 1 {
		return fmt.Errorf("deliver: the ack has keys %v, want exactly ok and id", sortedKeys(fields, extras))
	}
	if string(okRaw) != "true" {
		return fmt.Errorf("deliver: the ack has ok=%s, want the literal true", okRaw)
	}
	var ackid string
	if err := json.Unmarshal(idRaw, &ackid); err != nil {
		return fmt.Errorf("deliver: the ack id %s is not a JSON string", idRaw)
	}
	if ackid != id {
		return fmt.Errorf("deliver: the ack id %q, want %q", ackid, id)
	}
	return nil
}

// ackField is one decoded member of the ack object: the key as unescaped by
// encoding/json, and its raw value. A repeated key shows as two ackField
// entries with the same key, so duplicates survive parsing.
type ackField struct {
	key string
	val json.RawMessage
}

// parseAckFields parses one ack line that must be exactly one JSON object:
// its members in wire order, each key decoded, duplicates kept apart. The
// decoded names alone decide, so an escaped spelling such as o\u006b lands
// beside the key it repeats. A top-level value that is not an object, or
// anything after the object on the line, is refused.
func parseAckFields(line string) ([]ackField, error) {
	dec := json.NewDecoder(strings.NewReader(line))
	var root json.RawMessage
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("deliver: parse the ack: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(root))
	tok, err := d.Token()
	if err != nil {
		return nil, fmt.Errorf("deliver: parse the ack: %w", err)
	}
	if tok != json.Delim('{') {
		return nil, errors.New("deliver: the ack is not one JSON object")
	}
	var fields []ackField
	for d.More() {
		kt, err := d.Token()
		if err != nil {
			return nil, fmt.Errorf("deliver: parse the ack: %w", err)
		}
		var val json.RawMessage
		if err := d.Decode(&val); err != nil {
			return nil, fmt.Errorf("deliver: parse the ack: %w", err)
		}
		fields = append(fields, ackField{key: kt.(string), val: val})
	}
	if _, err := d.Token(); err != nil {
		return nil, fmt.Errorf("deliver: parse the ack: %w", err)
	}
	// A second Decode on the same stream names the trailing matter: one that
	// yields more data is a second JSON value on the frame, one that ends
	// with EOF after the object is whitespace, and both are refused: the ack
	// contract carries nothing after the object.
	var extra json.RawMessage
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("deliver: the ack line carries a second JSON value after the object")
	} else if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("deliver: the ack line carries trailing data after the object: %w", err)
	}
	return fields, nil
}

// sortedKeys names the decoded keys of one parsed ack for the refusal text:
// extras first, then every member in wire order, one per repeat.
func sortedKeys(fields []ackField, extras []string) []string {
	keys := append([]string{}, extras...)
	for _, f := range fields {
		keys = append(keys, f.key)
	}
	return keys
}
