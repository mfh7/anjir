package loop

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// maxBlockedGoalRunes is the longest goal target the idle nudge names.
const maxBlockedGoalRunes = 120

// blockedGoalSource is the ledger read the idle nudge uses to name a blocked
// goal. The ledger satisfies it; a settings store without it names no goal.
type blockedGoalSource interface {
	ActiveGoal() (ledger.Goal, bool, error)
	GoalState(ledger.Goal) (string, error)
}

// observeBlockedGoal returns the active goal as "G-1: <target>" when its
// computed state is blocked, and "" otherwise. A read failure is one warning
// and no goal; a store without the reads is never read.
func (o *Observer) observeBlockedGoal(warnings *[]string) string {
	if o.idle == nil || o.idle.settings == nil {
		return ""
	}
	src, has := o.idle.settings.(blockedGoalSource)
	if !has {
		return ""
	}
	goal, ok, err := src.ActiveGoal()
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("blocked goal: %v", err))
		return ""
	}
	if !ok {
		return ""
	}
	state, err := src.GoalState(goal)
	if err != nil {
		*warnings = append(*warnings, fmt.Sprintf("blocked goal: %v", err))
		return ""
	}
	if state != ledger.GoalBlocked {
		return ""
	}
	target := strings.Join(strings.Fields(goal.Target), " ")
	if n := len([]rune(target)); n > maxBlockedGoalRunes {
		target = string([]rune(target)[:maxBlockedGoalRunes])
	}
	return ledger.GoalName(goal.ID) + ": " + target
}
