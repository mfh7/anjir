package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/deliver"
)

const (
	sayMaxStdinBytes  = 8 << 10 // 8 KiB
	sayTimeoutSeconds = 15
)

// sayFromPattern is the allowed shape of a --from name.
var sayFromPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// sayPanes is what Say needs from herdr: what deliver needs and a liveness
// check. *herdr.Owned satisfies it; a test replaces sayPaneClient with a fake.
type sayPanes interface {
	deliver.Panes
	PaneAlive(ctx context.Context, pane string) bool
}

// sayPaneClient returns the pane client Say sends through: the same herdr
// client the event feed uses. It is a variable so a test can record the sends
// without a herdr.
var sayPaneClient = func(a *App, repo string) sayPanes { return a.herdrClient(repo) }

// Say sends a message to the manager or the architect pane. It is the one way
// the manager, the architect and the user's tools send a message to the other
// seat, in place of a manual `herdr pane send-text`.
//
// to is "manager" or "architect". from is optional; when non-empty the message
// is "from: text". The caller (the command) reads stdin for a text of "-" and
// joins the arguments.
//
// Rules:
//   - --to manager reads the ledger setting manager.pane; --to architect reads
//     architect.pane. The ledger is opened read-only and written never; a
//     missing ledger means no pane is set. Unset or empty: the error is
//     "no architect pane is set (anjir2 set architect.pane <pane id>)" or, for
//     the manager, "no manager pane is known yet; it is set by anjir2 run".
//   - Before the send the target pane must be alive: it exists and holds an
//     agent. Not alive: "the <target> pane <id> is gone or holds no agent;
//     nothing was sent".
//   - The message is ONE message, however long: deliver.Deliver sends it through
//     the seat's own socket when that is provably the seat's, otherwise as a
//     file in the seat's inbox with one pointer line in the pane. A seat pane
//     another repository shares with this one takes it with the tag of the
//     shared seat; a refused pane of another repository adds
//     " (<it> does not list <this one> in serves)" when it does not list it.
//   - Delivery is confirmed only when the pane was alive before the send, the
//     send was accepted, and the pane is still alive after it. If it is gone
//     after the send, the error says the message was accepted, so the caller
//     does not resend. A send that timed out may have arrived and says so.
//
// This is acceptance, not proof that the agent has read the message. The whole
// send runs under a 15 second timeout. Say reads the ledger only; the one write
// is the queue of a blocked seat pane, and the inbox file of the fallback.
func (a *App) Say(ctx context.Context, repo, to, from, text string) (deliver.Result, error) {
	if to != "manager" && to != "architect" {
		return deliver.Result{}, fmt.Errorf("bad --to value %q; must be manager or architect", to)
	}
	if from != "" && !validFromName(from) {
		return deliver.Result{}, fmt.Errorf("bad --from value %q; letters, digits, dash, underscore only, at most 20 characters", from)
	}
	if strings.TrimSpace(text) == "" {
		return deliver.Result{}, errors.New("TEXT empty or blank")
	}
	if repo == "" {
		return deliver.Result{}, errors.New("no repository to read the ledger from")
	}

	target, err := sayTarget(repo, to)
	if err != nil {
		return deliver.Result{}, err
	}

	messageText := text
	if from != "" {
		messageText = from + ": " + text
	}

	ctx, cancel := context.WithTimeout(ctx, sayTimeoutSeconds*time.Second)
	defer cancel()

	client := sayPaneClient(a, repo)
	if !client.PaneAlive(ctx, target.Pane) {
		return deliver.Result{}, fmt.Errorf("the %s pane %s is gone or holds no agent; nothing was sent", to, target.Pane)
	}

	res, err := deliver.Deliver(ctx, client, target, from, messageText)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return deliver.Result{}, fmt.Errorf("send to %s failed: %w; the message may have arrived, do not resend", to, err)
		}
		return deliver.Result{}, fmt.Errorf("send to %s failed: %w%s; nothing was sent", to, err, refusalHint(ctx, err))
	}
	if res.Queued {
		return res, nil
	}
	if !client.PaneAlive(ctx, target.Pane) {
		return res, fmt.Errorf("the message was accepted, but the %s pane %s is gone or holds no agent; do not resend", to, target.Pane)
	}
	return res, nil
}

// sayTarget reads the target seat from the repository's ledger, read only: the
// pane, the socket settings and the refresh state of one settings snapshot.
func sayTarget(repo, to string) (deliver.Target, error) {
	key := architectPaneKey
	if to == "manager" {
		key = managerPaneKey
	}
	inbox, err := inboxDir(repo)
	if err != nil {
		return deliver.Target{}, err
	}
	l, err := openTurnLedger(repo)
	if err != nil {
		return deliver.Target{}, fmt.Errorf("open ledger: %w", err)
	}
	if l == nil {
		return deliver.Target{}, sayNoPaneError(to)
	}
	defer l.Close()

	pane, ok, err := l.Setting(key)
	if err != nil {
		return deliver.Target{}, fmt.Errorf("read ledger setting %q: %w", key, err)
	}
	if !ok || pane == "" {
		return deliver.Target{}, sayNoPaneError(to)
	}
	return deliver.TargetFor(l, repo, to, pane, inbox, time.Now())
}

// sayNoPaneError is the error for a target whose pane is not set.
func sayNoPaneError(to string) error {
	if to == "manager" {
		return errors.New("no manager pane is known yet; it is set by anjir2 run")
	}
	return errors.New("no architect pane is set (anjir2 set architect.pane <pane id>)")
}

// validFromName reports whether s is a valid --from name:
// letters, digits, dash, underscore only, at most 20 characters.
func validFromName(s string) bool {
	return s != "" && len(s) <= 20 && sayFromPattern.MatchString(s)
}

// SayFromStdin reads the text for `anjir2 say -` from r: at most 8 KiB
// (more is an error), with trailing newlines trimmed. A short read is not an
// error: the whole input is read up to the limit.
func SayFromStdin(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, sayMaxStdinBytes+1))
	if err != nil {
		return "", fmt.Errorf("read stdin: %w", err)
	}
	if len(data) > sayMaxStdinBytes {
		return "", errors.New("stdin exceeds 8 KiB limit")
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}
