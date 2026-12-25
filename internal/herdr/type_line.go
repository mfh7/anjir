package herdr

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// pieceLen is the most runes typeLine sends in one "pane send-text" call.
const pieceLen = 500

// pieceWait is how long typeLine waits after one piece before the next.
const pieceWait = 50 * time.Millisecond

// typeLine sends text into the pane as a prompt, except a slash command
// longer than 500 runes and free of control characters: those pieces exist
// because Claude Code takes a longer "/goal ..." from "agent prompt" as a
// pasted message and sets no goal, while "pane send-text" in pieces of at
// most 500 runes keeps it a command. Such text goes in pieces, then Enter.
// A failed piece, a failed Enter or an ended ctx stops at once and never
// sends Enter after a missing piece; no piece is sent again, because a retry
// would type it twice. A failure can leave the pieces already sent in the
// input line. Every other text goes to Prompt.
func (c *Client) typeLine(ctx context.Context, pane, text string) error {
	runes := []rune(text)
	if !strings.HasPrefix(text, "/") || len(runes) <= pieceLen || hasControl(text) {
		return c.Prompt(ctx, pane, text)
	}
	for start := 0; start < len(runes); start += pieceLen {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		end := min(start+pieceLen, len(runes))
		piece := string(runes[start:end])
		if _, err := c.r.Run(ctx, "pane", "send-text", pane, piece); err != nil {
			return fmt.Errorf("pane send-text: %w", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pieceWait):
		}
	}
	return c.SendKeys(ctx, pane, "enter")
}

// hasControl reports whether s holds a control character.
func hasControl(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
