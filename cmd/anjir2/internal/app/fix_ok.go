package app

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// fixOKReadyRefusal refuses a fix answer on a ready task, with the flow's text
// for a fix answer on any stop but a blocking verification.
const fixOKReadyRefusal = "continue refused: --fix-ok continues only a stop by a blocking verification; the last stop of this task was not one"

// fixOKHeldReadySuffix adds the way on for a held ready task: its outside
// review's findings open the one round after it.
const fixOKHeldReadySuffix = "; a held ready task takes one fix round after a review outside anjir2 with --fix-ok D-n --findings <file>"

// fixOKFindingsRefusal refuses --findings anywhere but on a held ready task.
const fixOKFindingsRefusal = "continue: --findings goes only with a held ready task"

// checkFixOK checks Opts.FixOK and returns it as "D-n", or "" when the
// continue carries none: only the user's or a delegate's yes to
// flow.FixOKQuestion(id) passes, and the flow allows the round once per task.
// A ready task is refused first: flow.ContinueWith applies it without a plan;
// a held ready task's refusal names the outside round with --findings. Then,
// once the verification round is spent and no --findings is given, the answer
// is passed unchecked, so the flow's spent refusal comes before any refusal of
// the answer. With --findings the answer always passes the checks, and a
// decision that already backed a fix round of the task is refused.
func (a *App) checkFixOK(l *ledger.Ledger, id string) (string, error) {
	answer := strings.TrimSpace(a.opts.FixOK)
	findings := strings.TrimSpace(a.opts.Findings) != ""
	if answer == "" {
		if findings {
			return "", errors.New(fixOKFindingsRefusal)
		}
		return "", nil
	}
	task, taskErr := l.Task(id)
	ready := taskErr == nil && task.Status == "ready"
	held := false
	if ready {
		if r, err := storedRequest(l, id); err == nil {
			held = r.Hold
		}
	}
	if findings {
		if !ready || !held {
			return "", errors.New(fixOKFindingsRefusal)
		}
	} else if ready {
		if held {
			return "", errors.New(fixOKReadyRefusal + fixOKHeldReadySuffix)
		}
		return "", errors.New(fixOKReadyRefusal)
	}
	events, eventsErr := l.Events(id)
	if !findings && eventsErr == nil && flow.VerificationFixSpent(events) {
		return answer, nil
	}
	n, err := ParseDecisionID(a.opts.FixOK)
	if err != nil {
		return "", fmt.Errorf("continue: --fix-ok %q is not a decision id (use D-n)", a.opts.FixOK)
	}
	if eventsErr == nil && flow.DecisionBackedFixRound(events, fmt.Sprintf("D-%d", n)) {
		return "", fmt.Errorf("continue: --fix-ok D-%d already backed a fix round of %s; ask again", n, id)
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

// checkFindings reads the --findings file for the outside fix round: at most
// NoteMaxBytes, valid UTF-8 and not blank. Any refusal comes before a write.
func (a *App) checkFindings() (string, error) {
	path := strings.TrimSpace(a.opts.Findings)
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("continue: the findings file %s cannot be read: %w", path, err)
	}
	if len(data) > NoteMaxBytes {
		return "", fmt.Errorf("continue: the findings file exceeds %d bytes", NoteMaxBytes)
	}
	if !utf8.Valid(data) {
		return "", errors.New("continue: the findings file is not valid UTF-8")
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", errors.New("continue: the findings file is blank")
	}
	return string(data), nil
}
