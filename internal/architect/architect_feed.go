package architect

import (
	"context"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// PaneKey is the ledger setting that names the architect pane.
	PaneKey = "architect.pane"
	// CursorKey is the ledger setting that holds the id of the last event fed.
	CursorKey = "architect.cursor"
	claimKey  = "architect.feed"
	claimTTL  = 10 * time.Second
	// MaxMessageRunes is the most runes of one message sent to a pane.
	MaxMessageRunes = 600
)

// Ledger is the ledger interface the feed uses.
type Ledger interface {
	Setting(key string) (value string, ok bool, err error)
	SetSetting(key, value string) error
	Claim(key, owner string, ttl time.Duration) (bool, error)
	ReleaseClaim(key, owner string) (bool, error)
	MaxEventID() (int64, error)
	EventsSince(cursor int64, limit int) ([]ledger.Event, error)
}

// SplitMessage splits text into parts of at most max runes each.
// A text of at most max runes is returned as one part, unchanged.
// A longer text is split into parts numbered (i/n), each at most max runes including prefix.
// The part count n is found by iteration: start with n=1, split, and set n to the result length;
// repeat up to 20 times until len(parts) == n (fixed point). If 20 iterations are exhausted,
// split once more with max reduced by 2 and number the result with n = len(that result).
// Never split in the middle of a multi-byte character. Broken at the last space before the limit
// when possible. No part is empty. No part starts with a space after the prefix.
func SplitMessage(text string, max int) []string {
	runes := []rune(text)
	if len(runes) <= max {
		return []string{text}
	}

	// Find fixed point: n := 1; for up to 20 iterations: parts := split(text, max, n); if len(parts) == n return parts; n = len(parts)
	n := 1
	var finalBodies []string
	for i := 0; i < 20; i++ {
		bodies := split(runes, max, n)
		if len(bodies) == n {
			finalBodies = bodies
			break
		}
		n = len(bodies)
		finalBodies = bodies
	}
	// Renumber with the actual count
	result := make([]string, n)
	for i, body := range finalBodies {
		prefix := formatPrefix(i+1, n)
		result[i] = prefix + body
	}
	return result
}

// split splits runes into parts of at most max runes each (excluding prefix).
// Each part is numbered (i/n) where n is given. Parts are broken at the last space
// before the limit when possible. No part is empty. No part starts with a space.
// Returns the body parts without prefixes (caller adds prefixes with final n).
func split(runes []rune, max, n int) []string {
	var parts []string
	pos := 0
	total := len(runes)

	// Compute prefix length once using the worst-case prefix (n, n)
	prefixLen := utf8.RuneCountInString(formatPrefix(n, n))

	for pos < total {
		available := max - prefixLen
		if available < 1 {
			available = 1
		}

		end := pos + available
		if end >= total {
			parts = append(parts, string(runes[pos:]))
			break
		}

		// Try to break at the last space before the limit
		spacePos := -1
		for j := end; j > pos; j-- {
			if runes[j-1] == ' ' {
				spacePos = j - 1 // break BEFORE the space
				break
			}
		}

		if spacePos >= pos {
			parts = append(parts, string(runes[pos:spacePos]))
			pos = spacePos
			// Skip any spaces for the next part
			for pos < total && runes[pos] == ' ' {
				pos++
			}
		} else {
			// No space found: break at the rune boundary
			parts = append(parts, string(runes[pos:end]))
			pos = end
		}
	}
	return parts
}

func formatPrefix(i, n int) string {
	return "(" + strconv.Itoa(i) + "/" + strconv.Itoa(n) + ") "
}

// Feed feeds new ledger events to the architect pane.
// Returns how many events were pushed.
// (1) read architect.pane; empty/absent: return 0, nil.
// (2) Claim("architect.feed", owner, 10s); not won: return 0, nil; ReleaseClaim on return.
// (3) read architect.cursor; ABSENT: set to MaxEventID() and return 0, nil (no history replay).
//
//	A non-numeric cursor is an error.
//
// (4) events := EventsSince(cursor, 100); keep: report, merge, escalate, close, verdict, watchdog, and test starting with "fail".
// (5) for each event: text is "<task id> <kind>: <line>" (line cut to 300 runes, newlines replaced);
//
//	send each part of SplitMessage(text, 600); after fully sent, store id as cursor.
//
// On send error: return count so far and error WITHOUT moving cursor past failed event.
func Feed(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
	pane, ok, err := l.Setting(PaneKey)
	if err != nil || !ok || pane == "" {
		return 0, err
	}

	won, err := l.Claim(claimKey, owner, claimTTL)
	if err != nil || !won {
		return 0, err
	}
	released := false
	defer func() {
		if !released {
			_, _ = l.ReleaseClaim(claimKey, owner)
		}
	}()

	cursorStr, ok, err := l.Setting(CursorKey)
	if err != nil {
		return 0, err
	}

	if !ok {
		maxID, err := l.MaxEventID()
		if err != nil {
			return 0, err
		}
		if err := l.SetSetting(CursorKey, strconv.FormatInt(maxID, 10)); err != nil {
			return 0, err
		}
		return 0, nil
	}

	cursor, err := strconv.ParseInt(cursorStr, 10, 64)
	if err != nil {
		return 0, err
	}

	events, err := l.EventsSince(cursor, 100)
	if err != nil {
		return 0, err
	}

	count := 0
	for _, event := range events {
		relevant := isRelevantEvent(event.Kind, event.Line)

		if relevant {
			text := formatEventText(event)
			parts := SplitMessage(text, MaxMessageRunes)
			for _, part := range parts {
				if err := send.Notify(ctx, pane, part); err != nil {
					return count, err
				}
			}
			count++
		}

		if err := l.SetSetting(CursorKey, strconv.FormatInt(event.ID, 10)); err != nil {
			return count, err
		}
	}

	released = true
	if _, err := l.ReleaseClaim(claimKey, owner); err != nil {
		return count, err
	}
	return count, nil
}

func isRelevantEvent(kind, line string) bool {
	switch kind {
	case "watchdog":
		// The manager nudge is the manager's business, not a prompt for the architect.
		// The architect's own API error episode is not a prompt either (D-83): a
		// prompt into a pane that sits on the error would be a retry.
		return !strings.HasPrefix(line, "manager-nudge ") && !isArchitectAPIError(line)
	case "report", "merge", "escalate", "close", "verdict":
		return true
	case "test":
		return strings.HasPrefix(line, "fail")
	default:
		return false
	}
}

// isArchitectAPIError reports whether a watchdog line is an event of the
// architect's own API error episode (the start or the end). Such events are
// skipped by the feed, not retried. The manager's episode events are forwarded.
func isArchitectAPIError(line string) bool {
	return strings.HasPrefix(line, "seat api error: architect ") || strings.HasPrefix(line, "seat api error cleared: architect")
}

func formatEventText(event ledger.Event) string {
	line := event.Line
	line = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(line)
	runes := []rune(line)
	if len(runes) > 300 {
		line = string(runes[:300])
	}
	taskID := event.Task
	if taskID == "" {
		taskID = "manager"
	}
	return taskID + " " + event.Kind + ": " + line
}
