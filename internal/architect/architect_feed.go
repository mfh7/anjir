package architect

import (
	"context"
	"strconv"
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
	DeleteSetting(key string) error
	RenewClaim(key, owner string, ttl time.Duration) (bool, error)
	Tasks() ([]ledger.Task, error)
	LastEvent(task, kind string) (line string, ok bool, err error)
	AddEvent(task, kind, line string) error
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

// Feed sends the architect pane one summary per ended ticket and nothing for
// an event as itself (D-145). It returns how many summaries were sent.
//
//  1. architect.pane empty or absent: return 0, nil.
//  2. Claim "architect.feed" for owner (10s); not won: return 0, nil. The
//     claim is released on return.
//  3. The cursor architect.cursor must be a number when present; a bad one is
//     an error. Events are skipped, never sent: the cursor only moves to the
//     newest event id, and only after the summaries of this pass had no error.
//     An absent cursor is set to MaxEventID (no replay).
//  4. sendSummaries sends the summary of every task that ended and has no
//     marker (see architect_summary.go).
//
// A failed send returns the error and leaves the cursor where it was.
func Feed(ctx context.Context, send Notifier, l Ledger, owner string) (int, error) {
	pane, ok, err := l.Setting(PaneKey)
	if err != nil || !ok || pane == "" {
		return 0, err
	}

	won, err := l.Claim(claimKey, owner, claimTTL)
	if err != nil || !won {
		return 0, err
	}
	defer func() { _, _ = l.ReleaseClaim(claimKey, owner) }()

	cursorStr, haveCursor, err := l.Setting(CursorKey)
	if err != nil {
		return 0, err
	}
	var cursor int64
	if haveCursor {
		if cursor, err = strconv.ParseInt(cursorStr, 10, 64); err != nil {
			return 0, err
		}
	}

	count, err := sendSummaries(ctx, send, l, pane, owner)
	if err != nil {
		return count, err
	}

	if !haveCursor {
		maxID, err := l.MaxEventID()
		if err != nil {
			return count, err
		}
		return count, l.SetSetting(CursorKey, strconv.FormatInt(maxID, 10))
	}
	events, err := l.EventsSince(cursor, 100)
	if err != nil || len(events) == 0 {
		return count, err
	}
	return count, l.SetSetting(CursorKey, strconv.FormatInt(events[len(events)-1].ID, 10))
}
