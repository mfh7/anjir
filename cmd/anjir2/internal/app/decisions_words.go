package app

import (
	"fmt"
	"slices"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// AnswerDecisionInWords answers the open lettered decision id with words that
// choose none of its options: the answer is kept verbatim and no letter is
// recorded, so no gate takes it as the yes. An answer that is only one of the
// shown letters is refused, and so is a decision without lettered options,
// which AnswerDecision answers in words anyway.
func (a *App) AnswerDecisionInWords(repo string, id int64, answer, by string) error {
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	decisions, err := l.Decisions()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(decisions, func(d ledger.Decision) bool { return d.ID == id })
	if i < 0 {
		return fmt.Errorf("decision D-%d does not exist", id)
	}
	yes, _, err := l.Setting(ledger.YesOptionKey(id))
	if err != nil {
		return err
	}
	if yes == "" {
		return fmt.Errorf("D-%d asks no lettered options; answer it without --no-option", id)
	}
	if letter, ok := DecisionOptionLetter(answer); ok && (letter == yes || DecisionShowsOption(decisions[i].Question, decisions[i].Details, letter)) {
		return fmt.Errorf("D-%d: the answer is option %s; record it with --option %s, not --no-option", id, letter, letter)
	}
	return l.AnswerDecisionOption(id, answer, by, "")
}
