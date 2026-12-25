package ledger

import (
	"database/sql"
	"fmt"
)

// YesOptionKey is the setting that holds the letter of the option that means
// yes on decision id.
func YesOptionKey(id int64) string { return fmt.Sprintf("decision.yes-option.D-%d", id) }

// ChoiceKey is the setting that holds the letter of the option chosen in the
// answer of decision id.
func ChoiceKey(id int64) string { return fmt.Sprintf("decision.choice.D-%d", id) }

// DetailsKey is the setting that holds the separate details text of decision id.
func DetailsKey(id int64) string { return fmt.Sprintf("decision.details.D-%d", id) }

// AddOpenDecision is AddOpenDecisionOption for a question with no yes option and
// no details.
func (l *Ledger) AddOpenDecision(question, why string) (int64, error) {
	return l.AddOpenDecisionOption(question, why, "")
}

// AnswerDecision is AnswerDecisionOption for an answer that records no choice.
func (l *Ledger) AnswerDecision(id int64, answer, decidedBy string) error {
	return l.AnswerDecisionOption(id, answer, decidedBy, "")
}

// setOption stores one option letter in tx; an empty letter stores nothing.
func setOption(tx *sql.Tx, key, letter string) error {
	if letter == "" {
		return nil
	}
	_, err := tx.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)", key, letter)
	return err
}
