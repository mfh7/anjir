package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

// goalUnmeasurableReason is the reason printed when a goal names no evidence
// command, in goal show and in goal check.
const goalUnmeasurableReason = "the goal names no evidence command, so the manager judges it"

// GoalShow returns the active goal and its decision for printing. It opens the
// ledger read-only and never creates one: with no ledger file, or with no
// active goal, it returns "no goal is set" and no error.
func (a *App) GoalShow(repo string) (string, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return "no goal is set", nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return "", fmt.Errorf("goal show: %w", err)
	}
	defer l.Close()
	g, ok, err := l.ActiveGoal()
	if err != nil {
		return "", fmt.Errorf("goal show: %w", err)
	}
	if !ok {
		return "no goal is set", nil
	}
	state, err := l.GoalState(g)
	if err != nil {
		return "", fmt.Errorf("goal show: %w", err)
	}
	checkText, err := goalCheckText(l, g)
	if err != nil {
		return "", fmt.Errorf("goal show: %w", err)
	}
	decisions, err := l.Decisions()
	if err != nil {
		return "", fmt.Errorf("goal show: %w", err)
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == g.SetDecision {
			d = &decisions[i]
			break
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "goal %s (%s, set %s)\n", ledger.GoalName(g.ID), state, g.SetAt.Local().Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "target: %s\n", g.Target)
	if d == nil {
		fmt.Fprintf(&b, "decision: D-%d is not in the ledger\n", g.SetDecision)
	} else {
		fmt.Fprintf(&b, "decision: D-%d by %s\n", d.ID, d.DecidedBy)
		fmt.Fprintln(&b, goalLabelLines("question", d.Question))
		if d.Details != "" {
			fmt.Fprintln(&b, goalLabelLines("details", d.Details))
		}
		fmt.Fprintln(&b, goalLabelLines("answer", d.Answer))
	}
	if g.Evidence == "" {
		fmt.Fprintln(&b, "evidence: none")
		fmt.Fprintln(&b, "accept: none")
	} else {
		fmt.Fprintln(&b, goalLabelLines("evidence", g.Evidence))
		fmt.Fprintln(&b, goalLabelLines("accept", g.Accept))
	}
	fmt.Fprintf(&b, "check: %s\n", checkText)
	return b.String(), nil
}

// goalCheckText returns the text after "check: " in goal show and the seat
// block: the unmeasurable reason without evidence, the latest stored check when
// one exists, or "not checked yet".
func goalCheckText(l *ledger.Ledger, g ledger.Goal) (string, error) {
	if g.Evidence == "" {
		return "unmeasurable: " + goalUnmeasurableReason, nil
	}
	last, hasCheck, err := l.LatestGoalCheck(g.ID)
	if err != nil {
		return "", err
	}
	if !hasCheck {
		return "not checked yet", nil
	}
	return goalCheckLine(last), nil
}

// goalCheckLine formats one stored check without the leading "check: ".
func goalCheckLine(c ledger.GoalCheck) string {
	text := c.Result + ": " + c.Value
	if c.Result == ledger.GoalCheckError {
		text = "error: " + c.Detail
	}
	who := "by hand"
	if c.Task != "" {
		who = "after " + c.Task
	}
	return fmt.Sprintf("%s at %s (%s, %s)", text, gateShortSHA(c.SHA), c.Time.Local().Format("2006-01-02 15:04"), who)
}

// goalLabelLines puts the first line of text behind label and indents every
// later line by two spaces.
func goalLabelLines(label, text string) string {
	return label + ": " + strings.ReplaceAll(text, "\n", "\n  ")
}
