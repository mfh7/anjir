package app

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
)

// handoffMaxBytes is the most bytes a handoff may hold.
const handoffMaxBytes = 16384

// handoffSeat checks the seat a handoff belongs to: the manager or the
// architect, and nothing else.
func handoffSeat(seat string) error {
	if seat != "manager" && seat != "architect" {
		return fmt.Errorf("seat must be manager or architect, got %q", seat)
	}
	return nil
}

// HandoffWrite stores the handoff of a seat in the repository's ledger and
// returns the number of bytes stored. The text loses its trailing whitespace
// first; a blank text, a text over 16384 bytes and a seat other than manager
// or architect are errors. A second write replaces the first.
//
// The ledger has no transaction for two settings, so the text is written
// first and the time last: a reader that sees the new time sees the new text.
func (a *App) HandoffWrite(repo, seat, text string) (int, error) {
	if err := handoffSeat(seat); err != nil {
		return 0, err
	}
	text = strings.TrimRightFunc(text, unicode.IsSpace)
	if text == "" {
		return 0, errors.New("handoff is blank")
	}
	if len(text) > handoffMaxBytes {
		return 0, errors.New("handoff exceeds 16 KiB")
	}
	if err := handoffRuleMarker(text); err != nil {
		return 0, err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return 0, err
	}
	defer l.Close()
	if err := l.SetSetting(refresher.HandoffKey(seat), text); err != nil {
		return 0, err
	}
	at := time.Now().UTC().Format(time.RFC3339Nano)
	if err := l.SetSetting(refresher.HandoffAtKey(seat), at); err != nil {
		return 0, err
	}
	return len(text), nil
}

// HandoffShow returns the stored handoff of a seat and the time it was written.
// It opens the ledger read-only and never creates one: with no ledger file, or
// with no handoff stored, ok is false and the error is nil. A handoff whose
// time is missing (a first write that has stored its text but not yet its
// time) comes back with the zero time.
func (a *App) HandoffShow(repo, seat string) (text string, at time.Time, ok bool, err error) {
	if err := handoffSeat(seat); err != nil {
		return "", time.Time{}, false, err
	}
	l, err := openTurnLedger(repo)
	if err != nil {
		return "", time.Time{}, false, err
	}
	if l == nil {
		return "", time.Time{}, false, nil
	}
	defer l.Close()
	text, ok, err = l.Setting(refresher.HandoffKey(seat))
	if err != nil || !ok {
		return "", time.Time{}, false, err
	}
	raw, found, err := l.Setting(refresher.HandoffAtKey(seat))
	if err != nil {
		return "", time.Time{}, false, err
	}
	if found {
		at, err = time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return "", time.Time{}, false, fmt.Errorf("handoff time for %s: %w", seat, err)
		}
	}
	return text, at, true, nil
}

// handoffRuleMarker returns an error naming the first line of text that is an
// explicit rule marker, and nil when there is none. A marker is a line that,
// after its leading spaces, is the word RULES alone, RULES followed by a colon,
// or RULES followed by a space and an opening parenthesis (any case); or a
// line that contains "(binding)" (any case). Rules belong in decisions, not in
// a handoff.
func handoffRuleMarker(text string) error {
	for i, line := range strings.Split(text, "\n") {
		if !isRuleMarker(line) {
			continue
		}
		shown := strings.TrimSpace(line)
		if r := []rune(shown); len(r) > 80 {
			shown = string(r[:80])
		}
		return fmt.Errorf("handoff: line %d looks like a rule (%q); record rules with: anjir2 decision add \"<question>\" \"<answer>\" --by user|architect|delegate", i+1, shown)
	}
	return nil
}

// isRuleMarker reports whether one line is a rule marker.
func isRuleMarker(line string) bool {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "(binding)") {
		return true
	}
	rest, ok := strings.CutPrefix(strings.TrimLeft(lower, " "), "rules")
	if !ok {
		return false
	}
	rest = strings.TrimRight(rest, "\r")
	return rest == "" || strings.HasPrefix(rest, ":") || strings.HasPrefix(rest, " (")
}
