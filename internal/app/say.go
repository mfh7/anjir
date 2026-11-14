package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/architect"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

const (
	sayMaxStdinBytes  = 8 << 10 // 8 KiB
	sayTimeoutSeconds = 15
)

// sayFromPattern is the allowed shape of a --from name.
var sayFromPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// sayPanes is what Say needs from herdr: the sender the event feed uses and a
// liveness check. *herdr.Client satisfies it; a test replaces sayPaneClient
// with a fake.
type sayPanes interface {
	Send(ctx context.Context, pane, text string) (herdr.Result, error)
	PaneAlive(ctx context.Context, pane string) bool
}

// sayPaneClient returns the pane client Say sends through: the same herdr
// client the event feed uses. It is a variable so a test can record the sends
// without a herdr.
var sayPaneClient = func(a *App, repo string) sayPanes { return a.herdrClient(repo) }

// Say sends a message to the manager or the architect pane. It is the one way
// the manager, the architect and the user's tools send a message to the other
// seat's pane, in place of a manual `herdr pane send-text`.
//
// to is "manager" or "architect". from is optional; when non-empty the message
// is "from: text". It returns the number of parts sent. The caller (the
// command) reads stdin for a text of "-" and joins the arguments.
//
// Rules:
//   - --to manager reads the ledger setting manager.pane; --to architect reads
//     architect.pane. The ledger is opened read-only and written never; a
//     missing ledger means no pane is set. Unset or empty: the error is
//     "no architect pane is set (anjir2 set architect.pane <pane id>)" or, for
//     the manager, "no manager pane is known yet; it is set by anjir2 run".
//   - Before the first part the target pane must be alive: it exists and holds
//     an agent. Not alive: "the <target> pane <id> is gone or holds no agent;
//     nothing was sent".
//   - The message is split with the event feed's architect.SplitMessage (600 runes, numbered
//     "(i/n) "), and every part goes through the same sender the feed uses. If a
//     part fails, sending stops and the error names the part; the parts already
//     sent stay sent, and the error says so.
//   - Delivery is confirmed only when the pane was alive before the first part,
//     every part was accepted by herdr, and the pane is still alive after the
//     last part. If it is gone after the last part, the error says that ALL
//     parts were accepted by herdr, so the caller does not resend.
//
// This is acceptance by herdr, not proof that the agent has read the message.
// The whole send runs under a 15 second timeout. Say reads the ledger only; the
// one write is the queue of a blocked seat pane.
func (a *App) Say(ctx context.Context, repo, to, from, text string) (int, error) {
	n, _, err := a.SayQueued(ctx, repo, to, from, text)
	return n, err
}

// SayQueued is Say that also reports whether a message was queued: herdr
// refused a part because the agent in the pane is blocked on a dialog, so that
// part and every later one wait in the ledger queue (nothing is typed into the
// dialog). The returned count is the parts herdr accepted before the first
// queued one.
func (a *App) SayQueued(ctx context.Context, repo, to, from, text string) (int, bool, error) {
	n, queued, err := a.say(ctx, repo, to, from, text)
	return n, queued, err
}

func (a *App) say(ctx context.Context, repo, to, from, text string) (int, bool, error) {
	if to != "manager" && to != "architect" {
		return 0, false, fmt.Errorf("bad --to value %q; must be manager or architect", to)
	}
	if from != "" && !validFromName(from) {
		return 0, false, fmt.Errorf("bad --from value %q; letters, digits, dash, underscore only, at most 20 characters", from)
	}
	if strings.TrimSpace(text) == "" {
		return 0, false, errors.New("TEXT empty or blank")
	}
	if repo == "" {
		return 0, false, errors.New("no repository to read the ledger from")
	}

	pane, err := sayTargetPane(repo, to)
	if err != nil {
		return 0, false, err
	}

	messageText := text
	if from != "" {
		messageText = from + ": " + text
	}

	ctx, cancel := context.WithTimeout(ctx, sayTimeoutSeconds*time.Second)
	defer cancel()

	client := sayPaneClient(a, repo)
	if !client.PaneAlive(ctx, pane) {
		return 0, false, fmt.Errorf("the %s pane %s is gone or holds no agent; nothing was sent", to, pane)
	}

	parts := architect.SplitMessage(messageText, architect.MaxMessageRunes)
	sent, queued := 0, false
	for i, part := range parts {
		res, err := client.Send(ctx, pane, part)
		if err != nil {
			if i == 0 {
				return 0, false, fmt.Errorf("part 1 of %d failed: %w; nothing was sent", len(parts), err)
			}
			return i, queued, fmt.Errorf("part %d of %d failed: %w; %s", i+1, len(parts), err, alreadySent(i))
		}
		if res == herdr.Queued {
			queued = true
		} else if !queued {
			sent++
		}
	}
	if queued {
		return sent, true, nil
	}

	if !client.PaneAlive(ctx, pane) {
		return len(parts), false, fmt.Errorf("all %d part(s) were accepted by herdr, but the %s pane %s is gone or holds no agent; do not resend", len(parts), to, pane)
	}
	return len(parts), false, nil
}

// sayTargetPane reads the target pane id from the repository's ledger, read
// only. A missing ledger, or an unset or empty setting, is the "no pane" error.
func sayTargetPane(repo, to string) (string, error) {
	key := architectPaneKey
	if to == "manager" {
		key = managerPaneKey
	}
	l, err := openTurnLedger(repo)
	if err != nil {
		return "", fmt.Errorf("open ledger: %w", err)
	}
	if l == nil {
		return "", sayNoPaneError(to)
	}
	defer l.Close()

	pane, ok, err := l.Setting(key)
	if err != nil {
		return "", fmt.Errorf("read ledger setting %q: %w", key, err)
	}
	if !ok || pane == "" {
		return "", sayNoPaneError(to)
	}
	return pane, nil
}

// sayNoPaneError is the error for a target whose pane is not set.
func sayNoPaneError(to string) error {
	if to == "manager" {
		return errors.New("no manager pane is known yet; it is set by anjir2 run")
	}
	return errors.New("no architect pane is set (anjir2 set architect.pane <pane id>)")
}

// alreadySent says which parts were sent before a failed part n+1.
func alreadySent(n int) string {
	if n == 1 {
		return "part 1 was already sent"
	}
	return fmt.Sprintf("parts 1-%d were already sent", n)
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
