package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// GoalEnd ends the active goal as done or cleared on the user's decision and
// returns the line to print. verb is "done" or "clear". A refusal stores
// nothing; the decision id is checked before the ledger is opened.
func (a *App) GoalEnd(repo, verb, decision string) (string, error) {
	var state string
	switch verb {
	case "done":
		state = ledger.GoalDone
	case "clear":
		state = ledger.GoalCleared
	default:
		return "", fmt.Errorf("goal %s: not a goal verb", verb)
	}
	id, err := ParseDecisionID(decision)
	if err != nil {
		return "", fmt.Errorf("goal %s: --decision %q is not a decision id (use D-n)", verb, decision)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	cmd := "goal " + verb
	g, ok, err := l.ActiveGoal()
	if err != nil {
		return "", fmt.Errorf("%s: %w", cmd, err)
	}
	if !ok {
		return "", fmt.Errorf("%s: no goal is set", cmd)
	}
	decisions, err := l.Decisions()
	if err != nil {
		return "", fmt.Errorf("%s: %w", cmd, err)
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == id {
			d = &decisions[i]
			break
		}
	}
	switch {
	case d == nil:
		return "", fmt.Errorf("%s: --decision D-%d does not exist", cmd, id)
	case d.Open:
		return "", fmt.Errorf("%s: --decision D-%d is not answered yet", cmd, id)
	case d.DecidedBy != "user":
		return "", fmt.Errorf("%s: --decision D-%d was answered by %s; ending a goal needs the user's own answer", cmd, id, d.DecidedBy)
	}
	recordCmd := fmt.Sprintf(`record it with anjir2 decision add "goal: %s %s: <question with (a) yes and (b) no>" --open --yes-option a`, verb, ledger.GoalName(g.ID))
	if prefix := fmt.Sprintf("goal: %s %s:", verb, ledger.GoalName(g.ID)); !strings.HasPrefix(d.Question, prefix) {
		return "", fmt.Errorf("%s: --decision D-%d is not the goal question of %s; %s", cmd, id, ledger.GoalName(g.ID), recordCmd)
	}
	stored, err := checkDecisionOption(l, d, cmd, "--decision")
	if err != nil {
		return "", err
	}
	if !stored {
		return "", fmt.Errorf("%s: --decision D-%d records no yes option; %s", cmd, id, recordCmd)
	}
	if err := l.EndGoal(g.ID, id, state); err != nil {
		return "", fmt.Errorf("%s: %w", cmd, err)
	}
	return fmt.Sprintf("goal %s is %s: %s", ledger.GoalName(g.ID), state, g.Target), nil
}
