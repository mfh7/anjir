package app

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// GoalSet stores a new active goal through the ledger and returns the line to
// print. It checks the decision id before it opens the ledger, so a bad id
// creates no ledger file.
func (a *App) GoalSet(repo, target, decision, evidence, accept string) (string, error) {
	id, err := ParseDecisionID(decision)
	if err != nil {
		return "", fmt.Errorf("goal set: --decision %q is not a decision id (use D-n)", decision)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	g, err := l.SetGoal(target, id, evidence, accept)
	if err != nil {
		return "", fmt.Errorf("goal set: %w", err)
	}
	return fmt.Sprintf("goal %s is set: %s", ledger.GoalName(g.ID), g.Target), nil
}
