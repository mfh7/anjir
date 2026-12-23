package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefReasonRunes and briefTitleRunes bound the reason and the title in a
// refusal and its question.
const (
	briefReasonRunes = 160
	briefTitleRunes  = 300
)

// roundsOKKey is the ledger setting that marks a decision as used: one answer
// lets one brief round go ahead after two blocked rounds.
func roundsOKKey(id int64) string {
	return fmt.Sprintf("rounds-ok.D-%d", id)
}

// briefRoundsQuestion is the whole printed question a --rounds-ok answer
// names: the run's title's first line cut to 300 runes.
func briefRoundsQuestion(title string) string {
	return `brief: run "` + cutRunes(firstLine(title), briefTitleRunes) + `": start another brief round? (a) yes, (b) no`
}

// checkBriefRounds refuses a brief round when the goal already has
// BriefRoundsLimit blocked rounds, unless an answer (--rounds-ok D-n) is
// passed. No count runs when no round would run: a --brief-fixed run, a run
// whose resolved brief lane is empty, and a full run whose brief already
// passed (flow.BriefPassedKey). A failed read refuses the run with its error.
func (a *App) checkBriefRounds(l *ledger.Ledger, req flow.Request) error {
	if req.BriefFixed != "" {
		return nil
	}
	if req.BriefReviewer == (flow.Lane{}) {
		return nil
	}
	if !req.BriefOnly {
		id, ok, err := l.Setting(flow.BriefPassedKey(req.Prompt, req.Scope))
		if err != nil {
			return err
		}
		if ok && id != "" {
			return nil
		}
	}
	tasks, err := l.Tasks()
	if err != nil {
		return err
	}
	blocked, err := ledger.BlockedBriefRounds(tasks, req.Title, req.Supersedes, l.Events)
	if err != nil {
		return err
	}
	if a.roundsOK > 0 {
		return nil
	}
	if len(blocked) < ledger.BriefRoundsLimit {
		return nil
	}
	listed := blocked
	if n := ledger.BriefRoundsListed(); len(listed) > n {
		listed = listed[len(listed)-n:]
	}
	parts := make([]string, 0, len(listed))
	for _, b := range listed {
		parts = append(parts, b.ID+": "+cutRunes(firstLine(b.Reason), briefReasonRunes))
	}
	q := briefRoundsQuestion(req.Title)
	return fmt.Errorf(`run: %d blocked brief rounds on this goal: %s; another round needs a yes: record it with anjir2 decision add "<question>" --open --yes-option a, where the question is: %s; then run again with --rounds-ok D-n`, len(blocked), strings.Join(parts, "; "), q)
}

// checkRoundsOK checks Opts.RoundsOK against the whole question of title and
// returns the decision id, or 0 when the command carries none. The answer must
// be a lettered question with option a as its yes option, answered by the user
// or a delegate, and unused.
func (a *App) checkRoundsOK(l *ledger.Ledger, title string) (int64, error) {
	if strings.TrimSpace(a.opts.RoundsOK) == "" {
		return 0, nil
	}
	id, err := ParseDecisionID(a.opts.RoundsOK)
	if err != nil {
		return 0, fmt.Errorf("run: --rounds-ok %q is not a decision id (use D-n)", a.opts.RoundsOK)
	}
	decisions, err := l.Decisions()
	if err != nil {
		return 0, err
	}
	var d *ledger.Decision
	for i := range decisions {
		if decisions[i].ID == id {
			d = &decisions[i]
		}
	}
	switch {
	case d == nil:
		return 0, fmt.Errorf("run: --rounds-ok D-%d does not exist", id)
	case d.Open:
		return 0, fmt.Errorf("run: --rounds-ok D-%d is not answered yet", id)
	case d.DecidedBy != "user" && d.DecidedBy != "delegate":
		return 0, fmt.Errorf("run: --rounds-ok D-%d was answered by %s; another brief round needs the user's or a delegate's answer", id, d.DecidedBy)
	case !strings.HasPrefix(d.Question, briefRoundsQuestion(title)):
		return 0, fmt.Errorf("run: --rounds-ok D-%d is not the brief rounds question of this run", id)
	}
	yesOption, ok, err := l.Setting(ledger.YesOptionKey(d.ID))
	if err != nil {
		return 0, err
	}
	if !ok || yesOption == "" {
		return 0, fmt.Errorf(`run: --rounds-ok D-%d stores no yes option; ask again with anjir2 decision add "<question>" --open --yes-option a`, id)
	}
	if yesOption != "a" {
		return 0, fmt.Errorf("run: --rounds-ok D-%d has yes option %s; the question needs option a as its yes option", id, yesOption)
	}
	if _, err := checkDecisionOption(l, d, "run", "--rounds-ok"); err != nil {
		return 0, err
	}
	if v, ok, err := l.Setting(roundsOKKey(id)); err != nil {
		return 0, err
	} else if ok {
		return 0, fmt.Errorf("run: --rounds-ok D-%d is already used by %s; every brief round needs its own answer", id, v)
	}
	return id, nil
}
