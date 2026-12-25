package refresher

import (
	"errors"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// goalKey is the ledger setting that holds the seat's active goal, stored
// before the session is cleared.
func goalKey(seat string) string { return "refresh." + seat + ".goal" }

// goalSessionKey is the ledger setting that holds the session id the seat had
// before the clear that stored the goal.
func goalSessionKey(seat string) string { return "refresh." + seat + ".goal-session" }

// storeGoal reads the seat's goal from its transcript and stores it, with the
// session id before the clear, in the ledger. A goal that cannot be read keeps
// a stored goal and returns one warning per seat and text; a ledger failure is
// returned as an error so the clear waits.
func (r *Refresher) storeGoal(seat string, cfg refreshConfig, ps herdr.PaneSession) (warn, storeErr error) {
	stored, ok, err := r.ledger.Setting(goalKey(seat))
	if err != nil {
		return nil, fmt.Errorf("refresh %s seat: store goal: %w", seat, err)
	}
	hasStored := ok && stored != ""

	path, err := ctxmeter.TranscriptPath(cfg.homeFor(seat), ps.Cwd, ps.SessionID)
	if err != nil {
		warn = r.warnOnce(seat, fmt.Sprintf("refresh: cannot read the goal of the %s seat: %v", seat, err))
		return warn, r.moveGoalSession(seat, ps.SessionID, hasStored)
	}
	goal, err := r.lastGoal(path)
	switch {
	case err == nil && goal.Found && goal.Active:
		set := map[string]string{
			goalKey(seat):        goal.Condition,
			goalSessionKey(seat): ps.SessionID,
		}
		if err := r.ledger.ReplaceSettings(set, []string{goalTypedKey(seat)}); err != nil {
			return nil, fmt.Errorf("refresh %s seat: store goal: %w", seat, err)
		}
		return nil, nil
	case err == nil && goal.Found:
		if !hasStored {
			return nil, nil
		}
		if err := r.ledger.ReplaceSettings(nil, []string{goalKey(seat), goalSessionKey(seat), goalTypedKey(seat)}); err != nil {
			return nil, fmt.Errorf("refresh %s seat: store goal: %w", seat, err)
		}
		return nil, nil
	case err == nil || errors.Is(err, ctxmeter.ErrNoTranscript):
		return nil, r.moveGoalSession(seat, ps.SessionID, hasStored)
	default:
		warn = r.warnOnce(seat, fmt.Sprintf("refresh: cannot read the goal of the %s seat: %v", seat, err))
		return warn, r.moveGoalSession(seat, ps.SessionID, hasStored)
	}
}

// moveGoalSession keeps a stored goal and records the current session id for
// it; with no stored goal it writes nothing.
func (r *Refresher) moveGoalSession(seat, sessionID string, hasStored bool) error {
	if !hasStored {
		return nil
	}
	if err := r.ledger.ReplaceSettings(map[string]string{goalSessionKey(seat): sessionID}, []string{goalTypedKey(seat)}); err != nil {
		return fmt.Errorf("refresh %s seat: store goal: %w", seat, err)
	}
	return nil
}
