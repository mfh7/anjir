package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/herdr"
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
// The text and its time are written in one transaction, so a ledger holds both
// of one write or neither.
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
	at := time.Now().UTC().Format(time.RFC3339Nano)
	if err := l.ReplaceSettings(map[string]string{
		refresher.HandoffKey(seat):   text,
		refresher.HandoffAtKey(seat): at,
	}, nil); err != nil {
		return 0, err
	}
	return len(text), nil
}

// HandoffWriteHome stores the handoff of a seat in the repository of the
// seat's pane when that pane belongs to another repository that shares it:
// repo is the repository the handoff was written from, and the seat's pane
// setting of repo names the pane. With no pane set it does nothing and makes
// no herdr call.
//
// The pane is admitted through the owner check under a 15 second bound. An
// own pane stores nothing. A shared pane admitted as the same seat stores the
// same text and a fresh time in its repository's ledger by HandoffWrite and
// returns that repository as home. A pane admitted as the other seat, or
// refused as another repository's pane, stores nothing and returns a note
// naming that repository, with the serves hint when there is one. Any other
// result, a context done after the admittance, and a pane setting of repo that
// cannot be read store nothing and return a note saying that the pane's
// repository is not known.
//
// A failed store in the pane's repository is an error naming that repository
// and saying that the handoff is stored in repo only.
func (a *App) HandoffWriteHome(ctx context.Context, repo, seat, text string) (home, note string, err error) {
	if err := handoffSeat(seat); err != nil {
		return "", "", err
	}
	key := architectPaneKey
	if seat == "manager" {
		key = managerPaneKey
	}
	pane, err := handoffPane(repo, key)
	if err != nil {
		return "", unknownHandoffHomeNote(seat), nil
	}
	if pane == "" {
		return "", "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, sayTimeoutSeconds*time.Second)
	defer cancel()
	adm, err := a.herdrClient(repo).Admit(ctx, pane)
	if ctx.Err() != nil {
		return "", unknownHandoffHomeNote(seat), nil
	}
	if err != nil {
		var other *herdr.OtherRepoError
		if errors.As(err, &other) {
			return "", fmt.Sprintf("handoff not stored in %s: %v%s", other.Got, err, servesHint(ctx, other)), nil
		}
		return "", unknownHandoffHomeNote(seat), nil
	}
	if adm.Home == "" {
		return "", "", nil
	}
	if adm.Seat != seat {
		return "", fmt.Sprintf("handoff not stored in %s: the pane is the %s seat, not the %s seat", adm.Home, adm.Seat, seat), nil
	}
	if _, err := a.HandoffWrite(adm.Home, seat, text); err != nil {
		return "", "", fmt.Errorf("handoff not stored in %s: %w; the handoff is stored in %s only", adm.Home, err, repo)
	}
	return adm.Home, "", nil
}

// handoffPane reads the pane setting key of repo's ledger read-only: a missing
// ledger and a missing or empty setting leave pane empty.
func handoffPane(repo, key string) (string, error) {
	l, err := openTurnLedger(repo)
	if err != nil || l == nil {
		return "", err
	}
	defer l.Close()
	pane, ok, err := l.Setting(key)
	if err != nil || !ok {
		return "", err
	}
	return pane, nil
}

// unknownHandoffHomeNote is the note of HandoffWriteHome when the repository
// of the seat's pane is not known.
func unknownHandoffHomeNote(seat string) string {
	return fmt.Sprintf("handoff not stored in another repository: the repository of the %s pane is not known", seat)
}

// HandoffShow returns the stored handoff of a seat and the time it was written.
// It opens the ledger read-only and never creates one: with no ledger file, or
// with no handoff stored, ok is false and the error is nil. A handoff whose
// time is missing (a ledger written by an older version) comes back with the
// zero time.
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
