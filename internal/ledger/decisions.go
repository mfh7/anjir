package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Limits of a decision's text, in runes. A longer text is an error, never cut:
// a decision that is cut loses the part that says what was settled.
const (
	maxDecisionQuestion = 2000
	maxDecisionAnswer   = 2000
	maxDecisionWhy      = 1000
	maxDecisionDetails  = 8000
)

// Decision is one settled question of the project, kept in the ledger so the
// architect and the user can read it back after a context refresh. Why is
// empty when none was given. An open decision is a question with no answer yet:
// Open is true and Answer and DecidedBy are empty. Answering it sets them, clears
// Open and records AnsweredAt; Time stays the time the question was asked.
// AnsweredAt is the zero time for a decision that was never open. Details is the
// separate details text, empty when none, kept after the decision is answered.
type Decision struct {
	ID         int64
	Time       time.Time
	Question   string
	Answer     string
	DecidedBy  string
	Why        string
	Details    string
	Open       bool
	AnsweredAt time.Time
}

// questionTooLong refuses a question of n runes and names the field that takes
// the rest: an open question has a why too, and anjir2 decision ls prints it.
func questionTooLong(n int) error {
	return fmt.Errorf("question is %d characters; the limit is %d: put the rest in --why (up to %d)", n, maxDecisionQuestion, maxDecisionWhy)
}

// questionTooLongOpen refuses an open question of n runes and names the field
// that takes the rest: --details.
func questionTooLongOpen(n int) error {
	return fmt.Errorf("question is %d characters; the limit is %d: put the rest in --details (up to %d)", n, maxDecisionQuestion, maxDecisionDetails)
}

// AddDecision records a decision and returns its id. decidedBy must be "user",
// "architect" or "delegate"; question and answer must not be blank (limit in runes).
func (l *Ledger) AddDecision(question, answer, decidedBy, why string) (int64, error) {
	if !validDecider(decidedBy) {
		return 0, fmt.Errorf("decided-by must be user, architect or delegate, got %q", decidedBy)
	}
	if strings.TrimSpace(question) == "" {
		return 0, errors.New("question is empty")
	}
	if strings.TrimSpace(answer) == "" {
		return 0, errors.New("answer is empty")
	}
	if n := len([]rune(question)); n > maxDecisionQuestion {
		return 0, questionTooLong(n)
	}
	if n := len([]rune(answer)); n > maxDecisionAnswer {
		return 0, fmt.Errorf("answer is %d characters; the limit is %d", n, maxDecisionAnswer)
	}
	if n := len([]rune(why)); n > maxDecisionWhy {
		return 0, fmt.Errorf("why is %d characters; the limit is %d", n, maxDecisionWhy)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	err := retryBusy(func() error {
		return l.db.QueryRow(
			`INSERT INTO decisions (time, question, answer, decided_by, why) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			now, question, answer, decidedBy, why,
		).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("insert decision: %w", err)
	}
	return id, nil
}

// OpenDecisionSpec is the input of AddOpenDecisionWithSpec: an open question
// with its details text, why and optional yes option.
type OpenDecisionSpec struct {
	Question  string
	Details   string
	Why       string
	YesOption string
}

// AddOpenDecisionOption records a question with no answer yet and returns its
// id. yesOption, when not empty, is the letter of the option that means yes: it
// is stored with the question or neither is. The question must not be blank;
// the limits are those of AddDecision.
func (l *Ledger) AddOpenDecisionOption(question, why, yesOption string) (int64, error) {
	return l.AddOpenDecisionWithSpec(OpenDecisionSpec{Question: question, Why: why, YesOption: yesOption})
}

// AddOpenDecisionWithSpec records an open question and returns its id. Details,
// when not empty, is stored with the question or neither is; yesOption is stored
// the same way. The question must not be blank; the limits are those of
// AddDecision plus maxDecisionDetails for the details text.
func (l *Ledger) AddOpenDecisionWithSpec(spec OpenDecisionSpec) (int64, error) {
	if strings.TrimSpace(spec.Question) == "" {
		return 0, errors.New("question is empty")
	}
	if n := len([]rune(spec.Question)); n > maxDecisionQuestion {
		return 0, questionTooLongOpen(n)
	}
	if n := len([]rune(spec.Why)); n > maxDecisionWhy {
		return 0, fmt.Errorf("why is %d characters; the limit is %d", n, maxDecisionWhy)
	}
	if n := len([]rune(spec.Details)); n > maxDecisionDetails {
		return 0, fmt.Errorf("details is %d characters; the limit is %d", n, maxDecisionDetails)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	err := retryBusy(func() error {
		tx, err := l.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := tx.QueryRow(
			`INSERT INTO decisions (time, question, answer, decided_by, why, open) VALUES (?, ?, '', '', ?, 1) RETURNING id`,
			now, spec.Question, spec.Why,
		).Scan(&id); err != nil {
			return err
		}
		if err := setOption(tx, DetailsKey(id), spec.Details); err != nil {
			return err
		}
		if err := setOption(tx, YesOptionKey(id), spec.YesOption); err != nil {
			return err
		}
		return tx.Commit()
	})
	if err != nil {
		return 0, fmt.Errorf("insert open decision: %w", err)
	}
	return id, nil
}

// validDecider reports whether by is one of the three deciders a decision may
// record: the user, the architect, or a delegate acting on the user's behalf.
func validDecider(by string) bool {
	return by == "user" || by == "architect" || by == "delegate"
}

// AnswerDecisionOption fills the answer of the open decision id. choice, when
// not empty, is the letter of the chosen option: it is stored with the answer or
// neither is. It is an error when the decision does not exist or is already
// answered: an answer is never overwritten. The original time stays; the
// answering time is recorded.
func (l *Ledger) AnswerDecisionOption(id int64, answer, decidedBy, choice string) error {
	if !validDecider(decidedBy) {
		return fmt.Errorf("decided-by must be user, architect or delegate, got %q", decidedBy)
	}
	if strings.TrimSpace(answer) == "" {
		return errors.New("answer is empty")
	}
	if n := len([]rune(answer)); n > maxDecisionAnswer {
		return fmt.Errorf("answer is %d characters; the limit is %d", n, maxDecisionAnswer)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var updated int64
	err := retryBusy(func() error {
		tx, err := l.db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		res, err := tx.Exec(
			`UPDATE decisions SET answer = ?, decided_by = ?, open = 0, answered_at = ? WHERE id = ? AND open = 1`,
			answer, decidedBy, now, id,
		)
		if err != nil {
			return err
		}
		if updated, err = res.RowsAffected(); err != nil || updated == 0 {
			return err
		}
		if err := setOption(tx, ChoiceKey(id), choice); err != nil {
			return err
		}
		return tx.Commit()
	})
	if err != nil {
		return fmt.Errorf("answer decision: %w", err)
	}
	if updated == 1 {
		return nil
	}
	var open int
	err = l.db.QueryRow(`SELECT open FROM decisions WHERE id = ?`, id).Scan(&open)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("decision D-%d does not exist", id)
	}
	if err != nil {
		return fmt.Errorf("answer decision: %w", err)
	}
	return fmt.Errorf("decision D-%d is already answered", id)
}

// Decisions returns every recorded decision, oldest first. A read-only ledger
// before schema v5 has no decisions table and returns none.
func (l *Ledger) Decisions() ([]Decision, error) {
	decisions := []Decision{}
	if l.noDecisions {
		return decisions, nil
	}
	const joined = `SELECT d.id, d.time, d.question, d.answer, d.decided_by, d.why, d.open,
	       COALESCE(d.answered_at, ''), COALESCE(s.value, '')
	FROM decisions d
	LEFT JOIN settings s ON s.key = 'decision.details.D-' || d.id
	ORDER BY d.id ASC`
	const plain = `SELECT d.id, d.time, d.question, d.answer, d.decided_by, d.why, d.open,
	       COALESCE(d.answered_at, ''), ''
	FROM decisions d
	ORDER BY d.id ASC`
	const legacy = `SELECT id, time, question, answer, decided_by, why, 0, '', ''
	FROM decisions
	ORDER BY id ASC`
	var rows *sql.Rows
	var err error
	switch {
	case l.noOpenDecisions:
		rows, err = l.db.Query(legacy)
	default:
		rows, err = l.db.Query(joined)
		if err != nil {
			firstErr := err
			rows, err = l.db.Query(plain)
			if err != nil {
				return nil, fmt.Errorf("query decisions: %w", firstErr)
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("query decisions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var d Decision
		var at, answeredAt string
		if err := rows.Scan(&d.ID, &at, &d.Question, &d.Answer, &d.DecidedBy, &d.Why, &d.Open, &answeredAt, &d.Details); err != nil {
			return nil, fmt.Errorf("scan decision: %w", err)
		}
		if d.Time, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("decision %d time %q: %w", d.ID, at, err)
		}
		if answeredAt != "" {
			if d.AnsweredAt, err = time.Parse(time.RFC3339Nano, answeredAt); err != nil {
				return nil, fmt.Errorf("decision %d answered time %q: %w", d.ID, answeredAt, err)
			}
		}
		decisions = append(decisions, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate decisions: %w", err)
	}
	return decisions, nil
}
