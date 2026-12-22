package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fixOKReadyRefusal refuses a fix answer on a ready task, with the flow's text
// for a fix answer on any stop but a blocking verification.
const fixOKReadyRefusal = "continue refused: --fix-ok continues only a stop by a blocking verification; the last stop of this task was not one"

// checkFixOK checks Opts.FixOK and returns it as "D-n", or "" when the
// continue carries none: only the user's or a delegate's yes to
// flow.FixOKQuestion(id) passes, and the flow allows the round once per task.
// A ready task is refused first: flow.ContinueWith applies it without a plan.
// Then, once the round is spent, the answer is passed unchecked, so the flow's
// spent refusal comes before any refusal of the answer.
func (a *App) checkFixOK(l *ledger.Ledger, id string) (string, error) {
	answer := strings.TrimSpace(a.opts.FixOK)
	if answer == "" {
		return "", nil
	}
	if task, err := l.Task(id); err == nil && task.Status == "ready" {
		return "", errors.New(fixOKReadyRefusal)
	}
	if events, err := l.Events(id); err == nil && flow.VerificationFixSpent(events) {
		return answer, nil
	}
	n, err := ParseDecisionID(a.opts.FixOK)
	if err != nil {
		return "", fmt.Errorf("continue: --fix-ok %q is not a decision id (use D-n)", a.opts.FixOK)
	}
	decisions, err := l.Decisions()
	if err != nil {
		return "", err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == n {
			d = &decisions[i]
		}
	}
	question := flow.FixOKQuestion(id)
	switch {
	case d == nil:
		return "", fmt.Errorf("continue: --fix-ok D-%d does not exist", n)
	case d.Open:
		return "", fmt.Errorf("continue: --fix-ok D-%d is not answered yet", n)
	case d.DecidedBy != "user" && d.DecidedBy != "delegate":
		return "", fmt.Errorf("continue: --fix-ok D-%d was answered by %s; a fix round after a blocking verification needs the user's or a delegate's answer", n, d.DecidedBy)
	case !strings.HasPrefix(d.Question, question):
		return "", fmt.Errorf("continue: --fix-ok D-%d is not the question %s", n, question)
	}
	optionStored, err := checkDecisionOption(l, d, "continue", "--fix-ok")
	if err != nil {
		return "", err
	}
	if !optionStored && !quotaYes(d.Answer) {
		accepted, err := quotaYesAccepted(l, d)
		if err != nil {
			return "", err
		}
		if !accepted {
			if d.DecidedBy == "user" {
				return "", fmt.Errorf("continue: --fix-ok D-%d is not a yes: %q; a fix round after a blocking verification needs a yes; if the user's words are a yes, mark them with anjir2 decision answer D-%d --by user --quota-yes", n, d.Answer, n)
			}
			return "", fmt.Errorf("continue: --fix-ok D-%d is not a yes: %q; a fix round after a blocking verification needs a yes; start the answer with yes", n, d.Answer)
		}
	}
	return fmt.Sprintf("D-%d", n), nil
}
