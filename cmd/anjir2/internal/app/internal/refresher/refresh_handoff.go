package refresher

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// clearAfterHandoff runs when a handoff newer than the wrap request exists. A
// handoff is stale when the session took a user prompt after the handoff was
// written: then /clear would load an out-of-date handoff, so the refresher asks
// for a new handoff instead. Otherwise it clears the session as before.
//
// The transcript is read only when the pane has been idle long enough to act.
// A transcript that cannot be read leaves the seat alone: nothing is typed, and
// the warning is returned once per seat and text.
func (r *Refresher) clearAfterHandoff(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, idleFor time.Duration, now time.Time) error {
	if idleFor < clearIdleFor {
		return nil
	}
	at, ok, err := r.handoffTime(s.name)
	if err != nil || !ok || now.Sub(at) < clearIdleFor {
		return err
	}
	prompt, ok, err := r.lastPromptOf(s.name, cfg, ps)
	if err != nil || !ok {
		return err
	}
	if !prompt.IsZero() && prompt.After(at) {
		return r.rewrap(ctx, s, cfg, ps, idleFor, now)
	}
	return r.clearSession(ctx, s, cfg, ps, idleFor, now)
}

// lastPromptOf returns the time of the seat's last user prompt. ok is false
// when the transcript cannot be read; the error is then a warning, returned
// once per seat and text (nil after that).
func (r *Refresher) lastPromptOf(seat string, cfg refreshConfig, ps herdr.PaneSession) (time.Time, bool, error) {
	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err == nil {
		var at time.Time
		at, err = r.lastPrompt(path)
		if err == nil {
			return at, true, nil
		}
	}
	return time.Time{}, false, r.warnOnce(seat, fmt.Sprintf("refresh: cannot check the %s seat transcript for new input: %v", seat, err))
}

// rewrap sends the wrap request again, once the pane has been idle for
// refreshIdleFor and the guard and the hook allow it, and starts a new wait
// for a handoff from now: a handoff written before this request cannot clear.
func (r *Refresher) rewrap(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, idleFor time.Duration, now time.Time) error {
	if idleFor < refreshIdleFor {
		return nil
	}
	res, ok, _, err, _ := r.measureSeat(s.name, ps, cfg)
	if err != nil || !ok {
		return err
	}
	return r.requestWrap(ctx, s, cfg, res, now)
}
