package ledger

import "fmt"

// GoalBlocked is the state of a goal whose work stands still: no task is open,
// working or review, and a task is stopped or ready or a decision is open.
const GoalBlocked = "blocked"

// GoalState returns the state of a goal as a reader computes it: met when the
// latest check says met, active while a task is open, working or review,
// blocked when the work stands still, and active otherwise. It only reads and
// never changes the stored state.
func (l *Ledger) GoalState(g Goal) (string, error) {
	if g.Evidence != "" {
		last, hasCheck, err := l.LatestGoalCheck(g.ID)
		if err != nil {
			return "", fmt.Errorf("goal state: %w", err)
		}
		if hasCheck && last.Result == GoalMet {
			return GoalMet, nil
		}
	}
	tasks, err := l.Tasks()
	if err != nil {
		return "", fmt.Errorf("goal state: %w", err)
	}
	blocked := false
	for _, t := range tasks {
		switch t.Status {
		case "open", "working", "review":
			return GoalActive, nil
		case "stopped", "ready":
			blocked = true
		}
	}
	if blocked {
		return GoalBlocked, nil
	}
	open, err := l.OpenDecisionIDs()
	if err != nil {
		return "", fmt.Errorf("goal state: %w", err)
	}
	if len(open) > 0 {
		return GoalBlocked, nil
	}
	return GoalActive, nil
}
