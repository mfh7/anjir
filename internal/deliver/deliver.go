// Package deliver sends one message to one seat the way that seat's harness
// takes it: one JSON line on the Claude session socket when the socket is
// provably the seat's own, otherwise the whole message in a file of the seat's
// inbox and one short line in the pane that names the file.
package deliver

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/seathold"
)

// Panes is what Deliver needs from herdr. *herdr.Owned satisfies it.
type Panes interface {
	// Owns reports an error unless the pane belongs to the repository.
	Owns(ctx context.Context, pane string) error
	// PaneSession reads the agent and the session id of the pane.
	PaneSession(ctx context.Context, pane string) (herdr.PaneSession, error)
	// Send types one line into the pane, or queues it for a blocked seat.
	Send(ctx context.Context, pane, text string) (herdr.Result, error)
}

// Target is the seat a message goes to and what is known about its socket.
type Target struct {
	// Repo is the repository root, used in error text only.
	Repo string
	// Seat is "manager" or "architect"; it names the inbox folder.
	Seat string
	// Pane is the seat's current pane id.
	Pane string
	// InboxDir is the repository inbox root; the message file goes under
	// InboxDir/<Seat>.
	InboxDir string
	// Socket, SocketPane and SocketSession are the ledger settings recorded by
	// the session-start hook. Any empty one rules the native path out.
	Socket, SocketPane, SocketSession string
	// Hold is true when the seat is being refreshed: the message waits for
	// its continue line instead of going native.
	Hold bool
	// HoldAt is when the hold was read, the now TargetFor took its settings
	// snapshot at. A zero value means no snapshot was taken.
	HoldAt time.Time
}

// Result tells how a message went.
type Result struct {
	// Native is true when the message went through the session socket.
	Native bool
	// Path is the absolute path of the inbox file, set on the fallback.
	Path string
	// Queued is true when herdr refused the pointer line for a blocked pane and
	// it waits in the ledger queue.
	Queued bool
	// Typing is true when the pointer line was queued because the input line
	// of the pane holds text the user typed.
	Typing bool
	// Held is true when the seat is being refreshed and the message waits for
	// its continue line.
	Held bool
	// Why says why the native path was not used. It is empty when Native.
	Why string
}

var seatPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Deliver sends text to the seat t names. from only shapes the pointer line of
// the fallback; the text already carries any "from: " prefix.
//
// The pane must belong to the repository, checked before anything else. The
// native path needs every binding check of nativeBlocker to pass and the
// socket to take the whole line. Any other case, or a socket that failed
// before a byte was written, falls back to the inbox file plus one pointer line.
//
// It honours ctx for the whole send. An error that wraps context.DeadlineExceeded
// or context.Canceled means the message may have arrived (a byte reached the
// socket, or the pointer send timed out); the caller must not send it again. Any
// other error means nothing was delivered.
//
// The whole send is bounded by seathold.MaxSend from the hold read (t.HoldAt);
// an older snapshot waits in the queue (Held) and the drain delivers it after.
func Deliver(ctx context.Context, p Panes, t Target, from, text string) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, errors.New("deliver: empty message")
	}
	if !seatPattern.MatchString(t.Seat) {
		return Result{}, fmt.Errorf("deliver: bad seat name %q", t.Seat)
	}
	if t.Pane == "" {
		return Result{}, fmt.Errorf("deliver: no pane for the %s seat", t.Seat)
	}

	ctx, cancel := sendBound(ctx, t)
	defer cancel()
	if !t.HoldAt.IsZero() && ctx.Err() == context.DeadlineExceeded {
		return heldViaInbox(ctx, p, t, from, text)
	}
	if err := p.Owns(ctx, t.Pane); err != nil {
		return Result{}, fmt.Errorf("deliver: %w", err)
	}

	why := nativeBlocker(ctx, p, t)
	if why == "" {
		err := sendSocket(ctx, t.Socket, text)
		if err == nil {
			return Result{Native: true}, nil
		}
		var late *mayHaveArrived
		if errors.As(err, &late) {
			return Result{}, err
		}
		why = "the socket failed: " + err.Error()
	}
	res, err := viaInbox(ctx, p, t, from, text, why)
	if err != nil {
		return Result{}, err
	}
	if t.Hold {
		res.Held = true
	}
	return res, nil
}

// sendBound bounds a send by MaxSend from the hold read. A Target built without
// TargetFor has no hold read, so it gets the same bound from now.
func sendBound(ctx context.Context, t Target) (context.Context, context.CancelFunc) {
	if t.HoldAt.IsZero() {
		return context.WithTimeout(ctx, seathold.MaxSend)
	}
	return context.WithDeadline(ctx, t.HoldAt.Add(seathold.MaxSend))
}

// heldViaInbox takes the held path of a snapshot older than MaxSend: the whole
// message in the inbox file and a pointer line that waits in the queue.
func heldViaInbox(ctx context.Context, p Panes, t Target, from, text string) (Result, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), seathold.MaxSend)
	defer cancel()
	res, err := viaInbox(ctx, p, t, from, text, "the hold read is older than the send bound")
	if err != nil {
		return Result{}, err
	}
	res.Held = true
	return res, nil
}

// nativeBlocker returns "" when the recorded socket is positively the seat's
// own, and otherwise the first check that failed. Every unknown, empty or
// different value blocks.
func nativeBlocker(ctx context.Context, p Panes, t Target) string {
	switch {
	case t.Hold:
		return "the seat is being refreshed"
	case t.Socket == "":
		return "no socket is recorded for the seat"
	case t.SocketPane == "":
		return "no pane is recorded with the socket"
	case t.SocketSession == "":
		return "no session id is recorded with the socket"
	case t.SocketPane != t.Pane:
		return fmt.Sprintf("the socket was recorded for pane %s, the seat is now in pane %s", t.SocketPane, t.Pane)
	}
	ps, err := p.PaneSession(ctx, t.Pane)
	switch {
	case err != nil:
		return "herdr could not read the pane session: " + err.Error()
	case !ps.Exists:
		return "herdr does not know the pane"
	case ps.Agent != "claude":
		return fmt.Sprintf("the pane holds agent %q, not claude", ps.Agent)
	case ps.SessionID == "":
		return "herdr reports no session id for the pane"
	case ps.SessionID != t.SocketSession:
		return "the session in the pane is not the session the socket was recorded for"
	}
	return ""
}
