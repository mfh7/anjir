package herdr

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/mfh7/anjir/v2/internal/seathold"
)

// Owned is the herdr client anjir2 types through. It embeds *Client, so reads
// and every other method behave as before. The methods that type text or keys
// into a pane (Prompt, SendKeys, Notify, Interrupt, RunCommand) first call
// Owns: the pane must belong to the repository, or nothing is typed and the
// call returns the error. Reads (Read, ReadANSI, PaneState, PaneSession) are
// not checked. NewBoardPane is gated too: the pane it splits from and the new
// pane are checked before anything is split or typed. The message methods
// (Prompt, Notify, Send, Deliver, QueueMessage) call Admit instead, which also
// admits a seat pane another repository shares (SetShared).
type Owned struct {
	*Client
	repo    string
	resolve func(dir string) (string, error)
	warn    func(msg string)
	queue   PaneQueue
	seatOf  func(pane string) string
	hold    func(ctx context.Context, seat, home string) bool
	// inputClear reports whether the input line of a pane is free to type
	// into; nil means no check.
	inputClear func(ctx context.Context, pane string) bool
	// seatRoute tries the native delivery of a seat pane; nil means every
	// message is typed.
	seatRoute SeatRoute
	// shared admits a message to a seat pane of another repository; nil
	// admits none.
	shared SharedSeat
	// hint is added to the warning of a refused message to a pane of another
	// repository; nil adds nothing.
	hint func(ctx context.Context, refused *OtherRepoError) string
}

// SharedSeat reports whether a message may go to pane although Owns refused it
// as another repository's (refused names both main worktrees), the tag put
// before every admitted message and the seat ("manager" or "architect") it
// admitted the pane as. It must not type into the pane.
type SharedSeat func(ctx context.Context, pane string, refused *OtherRepoError) (tag, seat string, ok bool)

// SetShared gives o the shared-seat check. Without it, Admit is Owns and every
// refusal stays as before.
func (o *Owned) SetShared(shared SharedSeat) {
	o.shared = shared
}

// SetSharedHint gives o the text added to the one warning of a refused message
// to a pane of another repository, such as how to share the pane; an empty
// text adds nothing. Keys, Escape and commands get no hint.
func (o *Owned) SetSharedHint(hint func(ctx context.Context, refused *OtherRepoError) string) {
	o.hint = hint
}

// SharedHome reports the repository that shares pane with this one as a seat:
// the main worktree of the pane's directory when err is Owns's refusal of pane
// as another repository's and SetShared's check admits it, else "". It types
// nothing.
func (o *Owned) SharedHome(ctx context.Context, pane string, err error) string {
	var other *OtherRepoError
	if o.shared == nil || !errors.As(err, &other) {
		return ""
	}
	if tag, _, ok := o.shared(ctx, pane, other); !ok || tag == "" {
		return ""
	}
	return other.Got
}

// PaneQueue stores the messages a seat pane could not take. Pending reports
// how many messages of the pane wait.
type PaneQueue interface {
	Enqueue(pane, seat, text string) error
	Pending(pane string) (int, error)
}

// Result tells what Send did with a message.
type Result int

const (
	// Sent: herdr accepted the message.
	Sent Result = iota
	// Queued: the message waits in the queue; nothing was typed.
	Queued
	// QueuedTyping: like Queued, because the input line of the pane holds
	// text someone typed (or could not be read).
	QueuedTyping
	// QueuedHold: like Queued, because the seat is being refreshed; the line
	// is delivered after its continue line.
	QueuedHold
)

// SetQueue gives o the queue and the seat resolver (SeatOf returns "manager",
// "architect" or "" for a pane that is no seat). Without both, nothing is
// queued and Owned behaves as before.
func (o *Owned) SetQueue(q PaneQueue, seatOf func(pane string) string) {
	o.queue, o.seatOf = q, seatOf
}

// Pending reports how many messages wait in the pane's queue. Without a queue
// it is zero.
func (o *Owned) Pending(pane string) (int, error) {
	if o.queue == nil {
		return 0, nil
	}
	return o.queue.Pending(pane)
}

// SetInputGuard gives o the check that a seat pane's input line is clear.
// Send queues a message for a seat pane when it returns false. Deliver, the
// queue drain, never calls it.
func (o *Owned) SetInputGuard(clear func(ctx context.Context, pane string) bool) {
	o.inputClear = clear
}

// SetHold gives o the check that a seat is being refreshed: a true check queues
// a line to that seat with nothing typed (QueuedHold). home is "" for this
// repository's own hold, or the main worktree of the repository that shares
// the seat pane, whose hold a shared seat also obeys; ctx is the send's. A nil
// check never holds.
func (o *Owned) SetHold(held func(ctx context.Context, seat, home string) bool) {
	o.hold = held
}

// SeatRoute tries the native delivery of one seat pane. It reports true when
// the message went to the seat's own session and nothing may be typed; false
// means the caller's normal path applies. It runs only for a pane that SeatOf
// names as a seat, after the ownership check, the refresh hold and the
// pending-message rule, and before the input-line guard: a native send types
// nothing, so it needs no clear line. It must not call Prompt, Notify or Send.
type SeatRoute func(ctx context.Context, pane, text string) bool

// SetSeatRoute gives o the native route of a seat pane. Without it, every
// message is typed as before.
func (o *Owned) SetSeatRoute(route SeatRoute) {
	o.seatRoute = route
}

// ownerWarned holds the (pane, repo) pairs already reported in this process,
// so a pane that keeps failing the check is reported once, not on every call.
var ownerWarned sync.Map

// NewOwned returns the owner-checking client of repo, a directory of the
// repository (the watchdog's repo). resolve maps a directory to its main
// worktree path; the app passes gitx.MainWorktree, so this package does not
// import gitx. warn receives one line per (pane, repo) per process when a send
// is refused; nil means no warning.
func NewOwned(c *Client, repo string, resolve func(dir string) (string, error), warn func(msg string)) *Owned {
	return &Owned{Client: c, repo: repo, resolve: resolve, warn: warn}
}

// Owns reports whether pane belongs to the repository: herdr reports a cwd for
// it (pane get, read-only), and that cwd resolves to the same main worktree as
// the repository. An unknown pane, an empty cwd, a read error, a cwd that does
// not resolve and a different repository are all errors. Owns does not warn.
func (o *Owned) Owns(ctx context.Context, pane string) error {
	if pane == "" {
		return fmt.Errorf("pane owner: empty pane")
	}
	ps, err := o.Client.PaneSession(ctx, pane)
	if err != nil {
		return fmt.Errorf("pane owner: cannot read the cwd of pane %s: %w", pane, err)
	}
	if !ps.Exists {
		return fmt.Errorf("pane owner: pane %s is unknown to herdr", pane)
	}
	if ps.Cwd == "" {
		return fmt.Errorf("pane owner: pane %s reports no cwd", pane)
	}
	want, err := o.resolve(o.repo)
	if err != nil {
		return fmt.Errorf("pane owner: repo %s: %w", o.repo, err)
	}
	got, err := o.resolve(ps.Cwd)
	if err != nil {
		return fmt.Errorf("pane owner: cwd %s of pane %s is not in a git repository: %w", ps.Cwd, pane, err)
	}
	same, err := sameDir(got, want)
	if err != nil {
		return fmt.Errorf("pane owner: compare %s with %s: %w", got, want, err)
	}
	if !same {
		return &OtherRepoError{Pane: pane, Got: got, Want: want}
	}
	return nil
}

// OtherRepoError is the owner check's refusal of a pane whose directory
// resolves to another repository than the one the client serves. Its text is
// the refusal line the check has always returned.
type OtherRepoError struct {
	Pane string // the refused pane
	Got  string // the main worktree of the pane's directory
	Want string // the main worktree of the client's repository
}

func (e *OtherRepoError) Error() string {
	return fmt.Sprintf("pane owner: pane %s is in %s, not in repo %s", e.Pane, e.Got, e.Want)
}

// sameDir reports whether a and b name the same directory once symbolic links
// are resolved. A path that does not exist is an error.
func sameDir(a, b string) (bool, error) {
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false, err
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false, err
	}
	return filepath.Clean(ra) == filepath.Clean(rb), nil
}

// Admission is what Admit found for a message to one pane. An own pane is the
// zero Admission. A shared seat pane carries the tag put before every message,
// the seat it was admitted as, the main worktree of its own repository (Home)
// and whether that repository refreshes the seat now (Held).
type Admission struct {
	Tag, Seat, Home string
	Held            bool
}

// Admit is the owner check of a message: an own pane is admitted as the zero
// Admission; a pane Owns refuses as another repository's is admitted, with the
// tag and seat of SetShared's check, when that check takes it, and Held is the
// hold check of its own repository under ctx; every other refusal is Owns's
// error, unchanged. Admit types nothing and does not warn.
func (o *Owned) Admit(ctx context.Context, pane string) (Admission, error) {
	tag, seat, home, err := o.admission(ctx, pane)
	if home == "" {
		return Admission{}, err
	}
	held := o.hold != nil && o.hold(ctx, seat, home)
	return Admission{Tag: tag, Seat: seat, Home: home, Held: held}, nil
}

// admission runs Owns and, when it refuses a pane as another repository's,
// the shared-seat check. err is Owns's error; home is the main worktree of the
// pane's repository when the check admitted the refused pane with a non-empty
// tag and a seat, else "", and seat is the seat it was admitted as. The caller
// keeps that seat: it never asks seatOf again for a shared pane.
func (o *Owned) admission(ctx context.Context, pane string) (tag, seat, home string, err error) {
	err = o.Owns(ctx, pane)
	var other *OtherRepoError
	if err == nil || o.shared == nil || !errors.As(err, &other) {
		return "", "", "", err
	}
	// An empty tag admits nothing: Deliver tells a shared row by its tag.
	tag, seat, shared := o.shared(ctx, pane, other)
	if !shared || tag == "" || seat == "" {
		return "", "", "", err
	}
	return tag, seat, other.Got, err
}

// admitMessage is Admit that warns of a refusal once per (pane, repo), as
// guard, with the hint. For a shared seat it returns the admitted seat and its
// home; for an own pane, the seat seatOf names (or "" without a queue).
func (o *Owned) admitMessage(ctx context.Context, pane string) (tag, seat, home string, err error) {
	tag, seat, home, err = o.admission(ctx, pane)
	if home != "" {
		return tag, seat, home, nil
	}
	if err != nil {
		o.warnRefusal(ctx, pane, err)
		return "", "", "", err
	}
	if o.queue != nil && o.seatOf != nil {
		seat = o.seatOf(pane)
	}
	return "", seat, "", nil
}

// warnRefusal is warnOnce for a refused message: a refusal of a pane of
// another repository gets the hint. It shares warnOnce's one slot per (pane,
// repo): after a key, Escape or command refusal of that pane was warned, the
// hinted line is not printed.
func (o *Owned) warnRefusal(ctx context.Context, pane string, err error) {
	var other *OtherRepoError
	if o.hint == nil || !errors.As(err, &other) {
		o.warnOnce(pane, err)
		return
	}
	o.warnText(pane, func() string { return err.Error() + o.hint(ctx, other) })
}

// guard runs the owner check for a send and reports a refusal once per
// (pane, repo). It returns the check's error; a nil error lets the send go on.
func (o *Owned) guard(ctx context.Context, pane string) error {
	err := o.Owns(ctx, pane)
	if err != nil {
		o.warnOnce(pane, err)
	}
	return err
}

// warnOnce passes one line for a refused pane to warn, the first time this
// process refuses that (pane, repo).
func (o *Owned) warnOnce(pane string, err error) {
	o.warnText(pane, err.Error)
}

// warnText is warnOnce with the refusal's text built only when it is warned.
func (o *Owned) warnText(pane string, text func() string) {
	if o.warn == nil {
		return
	}
	if _, dup := ownerWarned.LoadOrStore(pane+"\x00"+o.repo, true); dup {
		return
	}
	o.warn(text() + "; nothing is typed into it")
}

// Prompt is Send that returns only the error: a queued message is nil. A seat
// pane with a route set goes native when the route takes it, so nothing is
// typed; every other case is Send.
func (o *Owned) Prompt(ctx context.Context, pane, text string) error {
	_, err := o.send(ctx, pane, text, true)
	return err
}

// Send submits text to the agent in the pane when the pane belongs to the
// repository; otherwise nothing is typed or queued and the error is returned.
// For a seat pane with a queue set: a pane that already has queued messages
// queues the new one without calling herdr (order is kept), and a prompt that
// herdr refuses because the agent is blocked is queued instead of lost. When
// an input guard is set and says the line holds typed text or cannot be read,
// the message is queued with nothing typed (QueuedTyping). A seat pane whose
// hold check is set and true queues the message (QueuedHold) whatever the pane.
// A failed enqueue is returned. A blocked pane that is no seat is an error as
// before. Send never takes the seat route: the fallback pointer line of a
// delivery is typed, never sent natively a second time.
//
// A seat pane herdr reports as pi is queued instead of typed once the ownership,
// hold, pending and optional native route have let it through: a Pi session
// takes no typed line, and its fallback is a queued pointer. A herdr read that
// fails there refuses the message without typing.
func (o *Owned) Send(ctx context.Context, pane, text string) (Result, error) {
	return o.send(ctx, pane, text, false)
}

// send is Send with the seat route optional: route is true only for the direct
// Prompt and Notify edges. A pane admitted as a shared seat gets its tag before
// the text, so a queued row carries it too.
func (o *Owned) send(ctx context.Context, pane, text string, route bool) (Result, error) {
	tag, seat, home, err := o.admitMessage(ctx, pane)
	if err != nil {
		return Sent, err
	}
	text = tag + text
	if o.queue == nil {
		seat = ""
	}
	if seat != "" {
		if o.hold != nil {
			// A shared seat also waits while its own repository refreshes it.
			if o.hold(ctx, seat, "") || (home != "" && o.hold(ctx, seat, home)) {
				if _, err := o.enqueue(pane, seat, text); err != nil {
					return Sent, err
				}
				return QueuedHold, nil
			}
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, seathold.MaxSend)
			defer cancel()
		}
		n, err := o.queue.Pending(pane)
		if err != nil {
			return Sent, fmt.Errorf("pane queue: %w", err)
		}
		if n > 0 {
			return o.enqueue(pane, seat, text)
		}
		// The route goes before the input-line guard: a native send types
		// nothing, so a draft or a screen without the Claude prompt marker is
		// no reason to hold it. The guard still decides the typed fallback.
		if route && o.seatRoute != nil && o.seatRoute(ctx, pane, text) {
			return Sent, nil
		}
		// A Pi seat takes no typed line. The metadata read goes before the
		// guard: a Pi pane is queued whatever the screen shows, and a read that
		// fails refuses the message instead of typing into an unknown pane.
		pi, err := o.piSeat(ctx, pane)
		if err != nil {
			return Sent, err
		}
		if pi {
			return o.enqueue(pane, seat, text)
		}
		if o.inputClear != nil && !o.inputClear(ctx, pane) {
			if _, err := o.enqueue(pane, seat, text); err != nil {
				return Sent, err
			}
			return QueuedTyping, nil
		}
	}
	err = o.Client.Prompt(ctx, pane, text)
	if err == nil {
		return Sent, nil
	}
	if seat != "" && errors.Is(err, ErrAgentBlocked) {
		return o.enqueue(pane, seat, text)
	}
	return Sent, err
}

// Deliver types text into the pane for the watchdog's delivery of a queued
// message: the ownership check first (a foreign pane is refused), then the
// prompt DIRECTLY, never the queue, so a pane with pending messages is not
// queued again. A pane whose agent is blocked returns an error that satisfies
// errors.Is(err, ErrAgentBlocked) and nothing else happens.
//
// A shared seat pane takes only a text that already starts with its tag: a
// row an admitted send or QueueMessage queued. Deliver adds no tag, and every
// other text (the refresher's wrap request, /clear and continue line) is
// refused with Owns's error. While the pane's own repository refreshes that
// seat, the row is refused and waits; the typed rest has seathold.MaxSend.
// A long slash command free of control characters is typed in pieces by
// typeLine, so Claude Code reads it as a command; every other text goes to
// Prompt.
func (o *Owned) Deliver(ctx context.Context, pane, text string) error {
	tag, seat, home, err := o.admission(ctx, pane)
	if err != nil && !(home != "" && strings.HasPrefix(text, tag)) {
		o.warnRefusal(ctx, pane, err)
		return err
	}
	if home != "" && o.hold != nil {
		if o.hold(ctx, seat, home) {
			return fmt.Errorf("pane %s: %s refreshes its %s seat; the line waits", pane, home, seat)
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, seathold.MaxSend)
		defer cancel()
	}
	return o.Client.typeLine(ctx, pane, text)
}

func (o *Owned) enqueue(pane, seat, text string) (Result, error) {
	if err := o.queue.Enqueue(pane, seat, text); err != nil {
		return Sent, fmt.Errorf("pane queue: %w", err)
	}
	return Queued, nil
}

// QueueMessage enqueues text for a seat pane without typing it. It is the
// pointer line of a delivery to a Pi seat, whose native path types nothing.
//
// Admit runs first; a shared seat's tag goes first. The pane must be a configured seat and the
// client must have a queue: a worker, a pane no setting names and a client
// without a queue are errors, because nothing was delivered. The text is
// enqueued exactly once, and a failed enqueue is returned. QueueMessage never
// calls Prompt, Send, the seat route or the input guard.
func (o *Owned) QueueMessage(ctx context.Context, pane, text string) error {
	tag, seat, _, err := o.admitMessage(ctx, pane)
	if err != nil {
		return err
	}
	if o.queue == nil || o.seatOf == nil {
		return fmt.Errorf("pane queue: no queue is configured")
	}
	if seat == "" {
		return fmt.Errorf("pane queue: pane %s is not a configured seat", pane)
	}
	if err := o.queue.Enqueue(pane, seat, tag+text); err != nil {
		return fmt.Errorf("pane queue: %w", err)
	}
	return nil
}

// piSeat reports whether herdr positively identifies pane as a pi seat. A read
// that fails is an error, so a caller can refuse instead of typing into an
// unknown pane.
func (o *Owned) piSeat(ctx context.Context, pane string) (bool, error) {
	ps, err := o.Client.PaneSession(ctx, pane)
	if err != nil {
		return false, fmt.Errorf("pane session: %w", err)
	}
	return ps.Exists && ps.Agent == "pi", nil
}

// Notify sends one line of text to the agent in the pane, under the same
// check as Prompt.
func (o *Owned) Notify(ctx context.Context, pane, text string) error {
	return o.Prompt(ctx, pane, text)
}

// SendKeys sends keys to the pane when the pane belongs to the repository.
func (o *Owned) SendKeys(ctx context.Context, pane string, keys ...string) error {
	if err := o.guard(ctx, pane); err != nil {
		return err
	}
	return o.Client.SendKeys(ctx, pane, keys...)
}

// Interrupt sends Escape to the agent in the pane when the pane belongs to the
// repository.
func (o *Owned) Interrupt(ctx context.Context, pane string) error {
	if err := o.guard(ctx, pane); err != nil {
		return err
	}
	return o.Client.Interrupt(ctx, pane)
}

// NewBoardPane opens the board pane. The new pane must belong to the
// repository, so no board is typed into another repository's pane. The pane it
// splits from must belong to the repository too, or be the topmost pane of the
// worker column and run the board of another repository (boardFrom).
func (o *Owned) NewBoardPane(ctx context.Context, argv []string, minRows int) (string, error) {
	return o.Client.newBoardPane(ctx, argv, minRows, o.boardFrom, o.guard)
}

// boardFrom is the gate on the pane a board is split from. A pane of the
// repository passes with "". A pane of another repository passes only when it
// is the topmost pane of the worker column and runs a board (a split types
// nothing into it, a board holds no agent); it returns the repository, the
// directory of the new pane, which then passes the strict check. Every other
// pane is refused as guard refuses it.
func (o *Owned) boardFrom(ctx context.Context, pane string, column bool) (string, error) {
	err := o.Owns(ctx, pane)
	var other *OtherRepoError
	if column && errors.As(err, &other) && o.Client.BoardPaneOpen(ctx, pane) {
		return o.repo, nil
	}
	if err != nil {
		o.warnOnce(pane, err)
	}
	return "", err
}

// RunCommand starts argv in the pane when the pane belongs to the repository.
func (o *Owned) RunCommand(ctx context.Context, pane string, argv []string) error {
	if err := o.guard(ctx, pane); err != nil {
		return err
	}
	return o.Client.RunCommand(ctx, pane, argv)
}
