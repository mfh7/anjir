// Package deliver sends one message to one seat the way that seat's harness
// takes it: one JSON line on the Claude session socket when the socket is
// provably the seat's own, one request frame on the Pi session socket when the
// pane is a Pi session this process may reach, otherwise the whole message in a
// file of the seat's inbox and one short line in the pane that names the file.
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

// Panes is what Deliver needs from herdr. *herdr.Owned satisfies it. A client
// that also answers ProcessInfo lets Deliver derive a Claude socket at send
// time; see processLister.
type Panes interface {
	// Admit reports an error unless the pane belongs to the repository or is
	// a seat pane another repository shares with it (herdr.Owned.Admit).
	Admit(ctx context.Context, pane string) (herdr.Admission, error)
	// PaneSession reads the agent and the session binding of the pane: the
	// session id of a Claude session, the session file of a Pi session.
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
	// the session-start hook for a Claude session. Any empty one rules the
	// Claude path out; a Pi pane is bound by its own session file instead, read
	// from herdr at send time, so it needs none of them.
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
	// QueueOnly is true when the seat is a Pi pane whose native route refused
	// the message: the pointer line waits in the queue untyped, and the queue
	// delivers it only through the Pi socket, so Why names what must change.
	QueueOnly bool
	// Held is true when the seat is being refreshed and the message waits for
	// its continue line.
	Held bool
	// Why says why the native path was not used, and for a Claude socket that
	// is missing or stale the remedy the reader can apply. It is empty when
	// Native.
	Why string
}

var seatPattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Deliver sends text to the seat t names. from only shapes the pointer line of
// the fallback; the text already carries any "from: " prefix.
//
// The pane must belong to the repository, or be a seat pane another repository
// shares as the seat t names, checked before anything else on every path, the
// expired one included. A shared seat that its own repository refreshes takes
// the held path with its pointer line queued, never typed; its native text gets
// the tag, and the pointer line gets it from Send or QueueMessage. The native
// path needs every binding check of nativeBlocker to pass and the Claude
// socket to take the whole line. A recorded Claude binding that is missing or
// no longer fits the pane is replaced at send time by the socket derived from
// the pane's claude process (see deriveClaudeSocket); the ledger is not written.
// When the pane is a Pi session, it needs every check of the verified binding
// (piBindingFor plus ResolvePiTarget), no message of the seat to be waiting in
// the queue, and the Pi receiver to ack the frame. A Pi refusal, including a
// failed identity proof, keeps the message in the inbox and queues its pointer
// line: a Pi screen is never typed into. Any other case, or a socket that
// failed before a byte was written, falls back to the inbox file plus one
// pointer line. At most one native transport is tried: a pane is either a
// Claude session or a Pi session, and a Pi pane never dials a recorded Claude
// socket.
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
	// An expired snapshot still admits first, under heldViaInbox's own budget:
	// a fresh MaxSend that the caller's cancel does not end, so the admission and
	// the held path that follows share one bound and cannot hang.
	if !t.HoldAt.IsZero() && ctx.Err() == context.DeadlineExceeded {
		hctx, hcancel := context.WithTimeout(context.WithoutCancel(ctx), seathold.MaxSend)
		defer hcancel()
		a, err := admit(hctx, p, t)
		if err != nil {
			return Result{}, err
		}
		return heldViaInbox(hctx, p, t, a, from, text)
	}
	a, err := admit(ctx, p, t)
	if err != nil {
		return Result{}, err
	}
	t.Hold = t.Hold || a.Held

	ps, psErr := p.PaneSession(ctx, t.Pane)
	socket, why := claudeSocketFor(ctx, p, ps, psErr, t)
	if why == "" {
		err := sendSocket(ctx, socket, a.Tag+text)
		if err == nil {
			return Result{Native: true}, nil
		}
		var late *mayHaveArrived
		if errors.As(err, &late) {
			return Result{}, err
		}
		why = "the socket failed: " + err.Error()
	}
	// A positively identified Pi pane is the one harness whose refusal is a
	// queue-only decision: its native path types nothing, and the fallback must
	// not type into a Pi screen either. A herdr read that failed, an unknown
	// pane and every other agent keep the old typed fallback.
	pi := psErr == nil && ps.Exists && ps.Agent == "pi"
	if !t.Hold && pi {
		target, piWhy, cause := resolvePiTarget(ctx, p, ps, t.Pane)
		if piWhy == "" {
			piWhy = pendingBlocker(p, t.Pane)
		}
		if piWhy == "" {
			err := sendPiNative(ctx, target.b, a.Tag+text)
			if err == nil {
				return Result{Native: true}, nil
			}
			var late *mayHaveArrived
			if errors.As(err, &late) {
				return Result{}, err
			}
			why = "the Pi socket failed: " + err.Error()
			if errors.Is(err, errPiPipeMissing) {
				why += " " + piCure(t.Seat)
			}
		} else {
			// The pane is a Pi session: its own refusal is the useful reason,
			// not the "not claude" one of the Claude binding. A directory or
			// endpoint that is not there names the receiver that creates both,
			// and a pane herdr does not bind names herdr's own integration.
			switch cause {
			case piBindingMissing:
				piWhy += " " + piCure(t.Seat)
			case piBindingNoSession:
				piWhy += " " + piSessionCure(t.Seat)
			}
			why = piWhy
		}
	}
	// A held shared seat queues its pointer: Send would read A's hold again,
	// and a hold that ended in between would let it type.
	res, err := fallback(ctx, p, t, from, text, why, pi || (t.Hold && a.Home != ""), pi)
	if err != nil {
		return Result{}, err
	}
	if t.Hold {
		res.Held = true
	}
	return res, nil
}

// admit is the admission of Deliver: Admit, and for a shared seat pane the
// check that it was admitted as the seat t names. Every refusal is an error
// before anything is written.
func admit(ctx context.Context, p Panes, t Target) (herdr.Admission, error) {
	a, err := p.Admit(ctx, t.Pane)
	if err != nil {
		return herdr.Admission{}, fmt.Errorf("deliver: %w", err)
	}
	if a.Home != "" && a.Seat != t.Seat {
		return herdr.Admission{}, fmt.Errorf("deliver: pane %s is shared as the %s seat, not the %s seat", t.Pane, a.Seat, t.Seat)
	}
	return a, nil
}

// fallback writes the inbox file and hands over its pointer line: queued
// untyped when queueOnly, else through Send. QueueOnly in the result stays the
// Pi refusal it names.
func fallback(ctx context.Context, p Panes, t Target, from, text, why string, queueOnly, pi bool) (Result, error) {
	if !queueOnly {
		return viaInbox(ctx, p, t, from, text, why)
	}
	res, err := viaInboxQueueOnly(ctx, p, t, from, text, why)
	res.QueueOnly = res.QueueOnly && pi
	return res, err
}

// sendBound bounds a send by MaxSend from the hold read. A Target built without
// TargetFor has no hold read, so it gets the same bound from now.
func sendBound(ctx context.Context, t Target) (context.Context, context.CancelFunc) {
	if t.HoldAt.IsZero() {
		return context.WithTimeout(ctx, seathold.MaxSend)
	}
	return context.WithDeadline(ctx, t.HoldAt.Add(seathold.MaxSend))
}

// heldViaInbox takes the held path of a snapshot older than MaxSend, after the
// admission a: the whole message in the inbox file and a pointer line that
// waits in the queue. A Pi seat's and a shared seat's pointer line is queued
// without typing. ctx is the caller's fresh budget.
func heldViaInbox(ctx context.Context, p Panes, t Target, a herdr.Admission, from, text string) (Result, error) {
	why := "the hold read is older than the send bound"
	ps, psErr := p.PaneSession(ctx, t.Pane)
	pi := psErr == nil && ps.Exists && ps.Agent == "pi"
	res, err := fallback(ctx, p, t, from, text, why, pi || a.Home != "", pi)
	if err != nil {
		return Result{}, err
	}
	res.Held = true
	return res, nil
}

// seatQueue reports the messages already waiting for a pane. *herdr.Owned
// satisfies it.
type seatQueue interface {
	Pending(pane string) (int, error)
}

// pendingBlocker returns "" when the seat pane has no queued message, and
// otherwise the reason a native send would jump the queue. A client that cannot
// report the queue cannot prove the order either, so it blocks too.
func pendingBlocker(p Panes, pane string) string {
	q, ok := p.(seatQueue)
	if !ok {
		return "the client cannot report the seat's queued messages"
	}
	n, err := q.Pending(pane)
	switch {
	case err != nil:
		return "the seat queue could not be read: " + err.Error()
	case n == 1:
		return "the seat has 1 message queued"
	case n > 1:
		return fmt.Sprintf("the seat has %d messages queued", n)
	}
	return ""
}

// claudeSocketFor returns the Claude socket Deliver should dial, and "" when
// that socket is positively the seat's own. A recorded binding that matches is
// used as it is. One that is missing or no longer fits the pane is exchanged
// for the socket derived from the pane's claude process. A herdr error, an
// unknown pane and a non-claude agent are not stale: they block as before.
func claudeSocketFor(ctx context.Context, p Panes, ps herdr.PaneSession, psErr error, t Target) (string, string) {
	why := nativeBlocker(ps, psErr, t)
	if why == "" {
		return t.Socket, ""
	}
	if t.Hold {
		return "", why
	}
	if paneWhy, cause := paneSessionBlocker(ps, psErr); paneWhy != "" {
		if cure := claudeSessionCure(cause, t.Seat); cure != "" {
			return "", paneWhy + " " + cure
		}
		return "", paneWhy
	}
	path, cause, deriveWhy := deriveClaudeSocket(ctx, p, t)
	if deriveWhy != "" {
		if cure := claudeCure(cause, t.Seat); cure != "" {
			return "", deriveWhy + " " + cure
		}
		return "", deriveWhy
	}
	return path, ""
}

// nativeBlocker returns "" when the recorded Claude socket is positively the
// seat's own, and otherwise the first check that failed. Every unknown, empty
// or different value blocks. ps and psErr are the pane session Deliver read.
func nativeBlocker(ps herdr.PaneSession, psErr error, t Target) string {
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
	if why, _ := paneSessionBlocker(ps, psErr); why != "" {
		return why
	}
	if ps.SessionID != t.SocketSession {
		return "the session in the pane is not the session the socket was recorded for"
	}
	return ""
}

// paneSessionBlocker returns the first reason the pane is not a provable Claude
// session, its cause, and "" when the pane is one.
func paneSessionBlocker(ps herdr.PaneSession, psErr error) (string, paneSessionCause) {
	switch {
	case psErr != nil:
		return "herdr could not read the pane session: " + psErr.Error(), paneSessionReadError
	case !ps.Exists:
		return "herdr does not know the pane", paneSessionUnknown
	case ps.Agent != "claude":
		return fmt.Sprintf("the pane holds agent %q, not claude", ps.Agent), paneSessionOtherAgent
	case ps.SessionID == "":
		return "herdr reports no session id for the pane", paneSessionNoID
	}
	return "", paneSessionNone
}
