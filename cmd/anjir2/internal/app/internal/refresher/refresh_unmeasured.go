package refresher

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// Notifier delivers one message to a seat's pane. The app's seat notifier,
// which sends through deliver.Deliver, satisfies it.
type Notifier interface {
	Notify(ctx context.Context, seat, pane, text string) error
}

// Claimer stores key with value only when key is absent, atomically and with
// no expiry, and reports whether this call stored it.
type Claimer func(key, value string) (bool, error)

// unmeasuredPrefix starts the ledger setting that remembers a seat session
// that was told refresh does not measure it.
const unmeasuredPrefix = "refresh.unmeasured."

// maxAgentRunes caps the agent name in the notice and the watchdog line.
const maxAgentRunes = 32

// unmeasuredKey is the once-key of the notice: the first 16 hex digits of the
// SHA-256 of pane id, agent and session, so the key has a fixed length.
func unmeasuredKey(pane, agent, session string) string {
	sum := sha256.Sum256([]byte(pane + "\x00" + agent + "\x00" + session))
	return unmeasuredPrefix + hex.EncodeToString(sum[:])[:16]
}

// sessionOf is the session part of the key: the session id when the pane has
// one, else the session file, else empty.
func sessionOf(ps herdr.PaneSession) string {
	if ps.SessionID != "" {
		return ps.SessionID
	}
	return ps.SessionPath
}

// shortAgent is the agent name cut to maxAgentRunes runes, with "..." when cut.
func shortAgent(agent string) string {
	r := []rune(agent)
	if len(r) <= maxAgentRunes {
		return agent
	}
	return string(r[:maxAgentRunes]) + "..."
}

// unmeasuredText is the line a seat whose agent is not claude receives.
func unmeasuredText(seat, agent string) string {
	return fmt.Sprintf("anjir2: refresh does not measure this %s seat's context. Its agent is %s, and only Claude Code sessions are measured, so no handoff request will come. Write your handoff by hand with `anjir2 handoff write --seat %s` before your context fills up.", seat, agent, seat)
}

// WithNotifier gives the refresher the notifier of unmeasured seats and the
// claim of their once-keys. Without both, no unmeasured notice goes out: a seat
// whose agent is not claude, and a claude seat whose transcript is missing, are
// skipped without a word.
func (r *Refresher) WithNotifier(n Notifier, claim Claimer) *Refresher {
	r.notifier = n
	r.claim = claim
	return r
}

// unmeasured tells a seat whose agent is not claude, at most once per pane,
// agent and session, that refresh does not measure it. The once-key is claimed
// before the send, so no outcome of Notify (an error or a timeout that may
// have delivered) is ever sent again: not on a later tick, not after a crash or
// restart, not by an overlapping watchdog. The returned error is the one
// watchdog line of the key.
func (r *Refresher) unmeasured(ctx context.Context, s refreshSeat, ps herdr.PaneSession) error {
	if r.notifier == nil || r.claim == nil {
		return nil
	}
	agent := shortAgent(ps.Agent)
	fact := fmt.Sprintf("the %s seat (pane %s, agent %s) is not measured", s.name, s.pane, agent)
	return r.unmeasuredNotice(ctx, s, ps, unmeasuredText(s.name, agent), fact)
}

// transcriptMissingText is the seat-facing line for a missing transcript: it
// names the seat, the session and the searched path.
func transcriptMissingText(seat, session, path string) string {
	return fmt.Sprintf("anjir2: refresh does not measure this %s seat's context. No transcript was found at %s for session %s, so no handoff request will come. Write your handoff by hand with `anjir2 handoff write --seat %s` before your context fills up.", seat, path, session, seat)
}

// missingTranscript tells a claude seat whose transcript is not in the home
// refresh measures it under, on the same once-key and channel as unmeasured:
// one pane, agent and session ever receive at most one unmeasured notice, of
// either kind. The watchdog line names the searched path, so a wrong home shows
// in the log instead of staying silent forever.
func (r *Refresher) missingTranscript(ctx context.Context, s refreshSeat, ps herdr.PaneSession, path string) error {
	if r.notifier == nil || r.claim == nil {
		return nil
	}
	fact := fmt.Sprintf("the %s seat (pane %s) has no transcript at %s, so it is not measured", s.name, s.pane, path)
	return r.unmeasuredNotice(ctx, s, ps, transcriptMissingText(s.name, ps.SessionID, path), fact)
}

// unmeasuredNotice claims the once-key of the pane, agent and session, tells
// the seat text through the notifier, and returns the one watchdog line: the
// failure line when the send failed, the told line otherwise. A claim error is
// returned; a key another owner holds sends nothing and returns nil.
func (r *Refresher) unmeasuredNotice(ctx context.Context, s refreshSeat, ps herdr.PaneSession, text, fact string) error {
	key := unmeasuredKey(s.pane, ps.Agent, sessionOf(ps))
	won, err := r.claim(key, r.clock.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("refresh %s seat: claim the unmeasured notice: %w", s.name, err)
	}
	if !won {
		return nil
	}
	if err := r.notifier.Notify(ctx, s.name, s.pane, text); err != nil {
		return fmt.Errorf("refresh: %s; the notice failed and is not sent again: %w", fact, err)
	}
	return fmt.Errorf("refresh: %s; it was told to write its handoff by hand", fact)
}
