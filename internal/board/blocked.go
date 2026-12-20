package board

import "strings"

// The three exact words of the manager's official blocked format, verbatim
// from the fenced block of assets/skills/manager.md:157-161, each with its
// one-space suffix. BlockedPrefix opens the board's manager line for a
// blocked manager; the watchdog stores that line under
// watchdogstate.ManagerWaitKey and the board only reads it (status.go's
// read-only rule).
const (
	BlockedTerhalang = "TERHALANG: "
	BlockedButuh     = "BUTUH: "
	BlockedTried     = "SUDAH DICOBA: "
	BlockedPrefix    = "blocked: "
)

// blockedMaxRunes is the longest cause BlockedLine keeps in the manager line.
const blockedMaxRunes = 120

// ParseBlocked is the mechanical reader of the stage-1 blocked format. It
// reads the PLAIN text of a pane (inputline.Plain strips the screen's escape
// sequences first) and scans the LAST occurrence of a three-part block: each
// part starts at the beginning of its own line with its exact word, the three
// parts appear in the order TERHALANG, BUTUH, SUDAH DICOBA, and each part's
// value runs from its word to the line opening the next word, to a blank
// line, to another part word, or to the end of the text. Continuation lines
// of one value are joined with one space and trimmed. ok is false when a
// word is missing, out of order, or any value is empty; a single word never
// makes a block.
func ParseBlocked(plain string) (cause, need, tried string, ok bool) {
	lines := strings.Split(plain, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if !strings.HasPrefix(lines[i], BlockedTerhalang) {
			continue
		}
		var next int
		if cause, next, ok = blockedValue(lines, i, BlockedTerhalang, BlockedButuh); !ok {
			continue
		}
		if need, next, ok = blockedValue(lines, next, BlockedButuh, BlockedTried); !ok {
			continue
		}
		if tried, _, ok = blockedValue(lines, next, BlockedTried, ""); !ok {
			continue
		}
		return cause, need, tried, true
	}
	return "", "", "", false
}

// blockedValue reads the value of the part whose word opens lines[at]. It
// returns the joined and trimmed value and the index of the next part's
// opening line; ok is false when the value is empty, when nextWord is set and
// its line is missing, or when a blank line or another part word ends the
// value before nextWord.
func blockedValue(lines []string, at int, word, nextWord string) (string, int, bool) {
	parts := []string{strings.TrimSpace(strings.TrimPrefix(lines[at], word))}
	for j := at + 1; j < len(lines); j++ {
		if nextWord != "" && strings.HasPrefix(lines[j], nextWord) {
			value := joinBlockedParts(parts)
			return value, j, value != ""
		}
		if strings.TrimSpace(lines[j]) == "" || isBlockedLine(lines[j]) {
			if nextWord == "" {
				break // the last part's value ends here, not a failure
			}
			return "", 0, false
		}
		parts = append(parts, strings.TrimSpace(lines[j]))
	}
	if nextWord != "" {
		return "", 0, false
	}
	value := joinBlockedParts(parts)
	return value, len(lines), value != ""
}

// isBlockedLine reports whether a line opens with any part word.
func isBlockedLine(line string) bool {
	return strings.HasPrefix(line, BlockedTerhalang) ||
		strings.HasPrefix(line, BlockedButuh) ||
		strings.HasPrefix(line, BlockedTried)
}

// joinBlockedParts joins the non-empty pieces with one space.
func joinBlockedParts(parts []string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ")
}

// BlockedLine is the board's manager line for a parsed block: BlockedPrefix
// plus the cause, cut to at most blockedMaxRunes runes.
func BlockedLine(cause string) string {
	r := []rune(cause)
	if len(r) > blockedMaxRunes {
		r = r[:blockedMaxRunes]
	}
	return BlockedPrefix + string(r)
}
