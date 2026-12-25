package refresher

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// goalConfirmWait is how long restoreGoal waits for the goal record after the
// goal was typed back into the cleared session.
const goalConfirmWait = time.Minute

// goalTypedKey is the ledger setting that holds the time the goal was typed
// back into the cleared session, UTC, RFC3339Nano.
func goalTypedKey(seat string) string { return "refresh." + seat + ".goal-typed" }

// goalLostKey is the ledger setting that holds the stored goal condition that
// could not be restored, whole.
func goalLostKey(seat string) string { return "refresh." + seat + ".goal-lost" }

// restoreGoal types the seat's stored goal back into its cleared session once,
// after the continue prompt of the same clear was typed on an earlier tick. It
// returns typed true only when the /goal line was handed to Deliver. A goal
// that cannot be typed back (a control character, a transcript that cannot be
// read, or no goal record within goalConfirmWait) is stored in goal-lost and
// told to the user once.
func (r *Refresher) restoreGoal(ctx context.Context, s refreshSeat, cfg refreshConfig, ps herdr.PaneSession, now time.Time) (typed bool, err error) {
	seat := s.name
	condition, ok, err := r.ledger.Setting(goalKey(seat))
	if err != nil {
		return false, fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
	}
	if !ok || condition == "" {
		return false, nil
	}
	oldSession, _, err := r.ledger.Setting(goalSessionKey(seat))
	if err != nil {
		return false, fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
	}
	if oldSession == ps.SessionID {
		// The pane still answers the session the goal was stored from; its
		// transcript would show the old goal.
		return false, nil
	}
	found, err := r.goalInSession(cfg, seat, ps)
	if err != nil {
		return false, r.goalLost(ctx, seat, condition)
	}
	raw, ok, err := r.ledger.Setting(goalTypedKey(seat))
	if err != nil {
		return false, fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
	}
	at, perr := time.Parse(time.RFC3339Nano, raw)
	if !ok || perr != nil {
		// The goal was not typed back for this clear yet.
		if found {
			return false, r.clearGoalKeys(seat)
		}
		for _, c := range condition {
			if unicode.IsControl(c) {
				return false, r.goalLost(ctx, seat, condition)
			}
		}
		if !r.inputClear(ctx, s.pane) {
			return false, r.blocked(ctx, seat, now)
		}
		if err := r.clearBlocked(seat); err != nil {
			return false, err
		}
		if err := r.ledger.SetSetting(goalTypedKey(seat), now.UTC().Format(time.RFC3339Nano)); err != nil {
			return false, fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
		}
		if err := r.panes.Deliver(ctx, s.pane, "/goal "+condition); err != nil {
			return true, fmt.Errorf("refresh %s seat: /goal: %w", seat, err)
		}
		return true, nil
	}
	if now.Sub(at) < goalConfirmWait {
		return false, nil
	}
	if found {
		return false, r.clearGoalKeys(seat)
	}
	return false, r.goalLost(ctx, seat, condition)
}

// goalInSession reports whether the transcript of the pane's current session
// holds a goal record, active or not. A missing transcript is no record; any
// other read error is returned.
func (r *Refresher) goalInSession(cfg refreshConfig, seat string, ps herdr.PaneSession) (bool, error) {
	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err == nil {
		var goal ctxmeter.Goal
		goal, err = r.lastGoal(path)
		if err == nil {
			return goal.Found, nil
		}
	}
	if errors.Is(err, ctxmeter.ErrNoTranscript) {
		return false, nil
	}
	return false, err
}

// clearGoalKeys removes the stored goal, its session id and the goal-typed
// marker in one write.
func (r *Refresher) clearGoalKeys(seat string) error {
	del := []string{goalKey(seat), goalSessionKey(seat), goalTypedKey(seat)}
	if err := r.ledger.ReplaceSettings(nil, del); err != nil {
		return fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
	}
	return nil
}

// goalLost stores the condition whole in goal-lost, drops the goal keys and
// tells the user once. A failed notification is returned; the keys are gone,
// so a later tick finds no stored goal and retries nothing.
func (r *Refresher) goalLost(ctx context.Context, seat, condition string) error {
	set := map[string]string{goalLostKey(seat): condition}
	del := []string{goalKey(seat), goalSessionKey(seat), goalTypedKey(seat)}
	if err := r.ledger.ReplaceSettings(set, del); err != nil {
		return fmt.Errorf("refresh %s seat: restore goal: %w", seat, err)
	}
	title := fmt.Sprintf("anjir2: %s goal not restored", seat)
	body := fmt.Sprintf("%s\nRun `anjir2 get %s` to see all of it.", goalShown(condition), goalLostKey(seat))
	if err := r.panes.ShowNotification(ctx, title, body); err != nil {
		return fmt.Errorf("refresh %s seat: notification: %w", seat, err)
	}
	return nil
}

// goalShown is the first 200 runes of condition, with every control character
// shown as a space.
func goalShown(condition string) string {
	runes := []rune(condition)
	if len(runes) > 200 {
		runes = runes[:200]
	}
	out := make([]rune, len(runes))
	for i, c := range runes {
		if unicode.IsControl(c) {
			c = ' '
		}
		out[i] = c
	}
	return string(out)
}
