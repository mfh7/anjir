package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Limits of a goal's text, in runes. A longer text is an error, never cut.
const (
	maxGoalTarget   = 500
	maxGoalEvidence = 1000
)

// SetGoal stores a new active goal backed by the user's decision and returns
// it. It refuses a second active goal (the lock), a decision that is missing,
// open, answered by someone other than the user, or already backing a goal,
// and any text over its limit. Every read of the ledger runs inside one
// BEGIN IMMEDIATE transaction so the checks and the insert see the same rows.
func (l *Ledger) SetGoal(target string, decision int64, evidence, accept string) (Goal, error) {
	if strings.TrimSpace(target) == "" {
		return Goal{}, errors.New("goal target is empty")
	}
	if strings.ContainsAny(target, "\r\n") {
		return Goal{}, errors.New("goal target must be a single line")
	}
	if n := len([]rune(target)); n > maxGoalTarget {
		return Goal{}, fmt.Errorf("goal target is %d characters; the limit is %d", n, maxGoalTarget)
	}
	if n := len([]rune(evidence)); n > maxGoalEvidence {
		return Goal{}, fmt.Errorf("goal evidence is %d characters; the limit is %d", n, maxGoalEvidence)
	}
	if strings.TrimSpace(evidence) == "" {
		evidence = ""
	}
	if strings.TrimSpace(accept) == "" {
		accept = ""
	}
	if evidence != "" && accept == "" {
		return Goal{}, errors.New("goal evidence needs an acceptance")
	}
	if accept != "" && evidence == "" {
		return Goal{}, errors.New("goal acceptance needs an evidence command")
	}
	acceptText := ""
	if accept != "" {
		parsed, err := ParseGoalAccept(accept)
		if err != nil {
			return Goal{}, err
		}
		acceptText = parsed.Text
	}

	ctx := context.Background()
	var goal Goal
	err := retryBusy(func() error {
		conn, err := l.db.Conn(ctx)
		if err != nil {
			return fmt.Errorf("set goal: %w", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
			return fmt.Errorf("set goal: %w", err)
		}
		committed := false
		defer func() {
			if !committed {
				conn.ExecContext(context.Background(), "ROLLBACK")
			}
		}()
		if err := checkGoalDecision(ctx, conn, decision); err != nil {
			var refusal goalRefusal
			if errors.As(err, &refusal) {
				return err
			}
			return fmt.Errorf("set goal: %w", err)
		}
		var activeID int64
		var activeTarget string
		err = conn.QueryRowContext(ctx,
			`SELECT id, target FROM goals WHERE state = 'active' ORDER BY id ASC LIMIT 1`,
		).Scan(&activeID, &activeTarget)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return fmt.Errorf("set goal: %w", err)
		default:
			return fmt.Errorf("goal %s is already active: %q", GoalName(activeID), activeTarget)
		}
		setAtText := time.Now().UTC().Format(time.RFC3339Nano)
		setAt, err := time.Parse(time.RFC3339Nano, setAtText)
		if err != nil {
			return fmt.Errorf("set goal: %w", err)
		}
		var id int64
		if err := conn.QueryRowContext(ctx,
			`INSERT INTO goals (set_at, target, set_decision, evidence, accept, state, ended_at, end_decision)
			 VALUES (?, ?, ?, ?, ?, 'active', NULL, 0) RETURNING id`,
			setAtText, target, decision, evidence, acceptText,
		).Scan(&id); err != nil {
			return fmt.Errorf("set goal: %w", err)
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fmt.Errorf("set goal: %w", err)
		}
		committed = true
		goal = Goal{
			ID:          id,
			SetAt:       setAt,
			Target:      target,
			SetDecision: decision,
			Evidence:    evidence,
			Accept:      acceptText,
			State:       GoalActive,
		}
		return nil
	})
	if err != nil {
		return Goal{}, err
	}
	return goal, nil
}

// goalRefusal is a rule refusal of a goal write. Its text goes to the user as
// is, without the operation prefix that database errors get.
type goalRefusal struct{ text string }

func (e goalRefusal) Error() string { return e.text }

// checkGoalDecision runs the four checks a decision must pass before it backs
// a goal: it exists, is answered, came from the user, and does not already
// back a goal as set or end decision. It reads on conn, so it runs inside the
// caller's write transaction.
func checkGoalDecision(ctx context.Context, conn *sql.Conn, id int64) error {
	var open int
	var decidedBy string
	err := conn.QueryRowContext(ctx, `SELECT open, decided_by FROM decisions WHERE id = ?`, id).Scan(&open, &decidedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return goalRefusal{fmt.Sprintf("decision D-%d does not exist", id)}
	}
	if err != nil {
		return err
	}
	if open != 0 {
		return goalRefusal{fmt.Sprintf("decision D-%d is not answered yet", id)}
	}
	if decidedBy != "user" {
		return goalRefusal{fmt.Sprintf("decision D-%d was answered by %s; a goal must come from the user", id, decidedBy)}
	}
	var goalID int64
	var state string
	var setDecision int64
	err = conn.QueryRowContext(ctx,
		`SELECT id, state, set_decision FROM goals WHERE set_decision = ? OR end_decision = ? ORDER BY id ASC LIMIT 1`,
		id, id,
	).Scan(&goalID, &state, &setDecision)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return err
	}
	role := state
	if setDecision == id {
		role = "set"
	}
	return goalRefusal{fmt.Sprintf("decision D-%d already backs goal %s (%s)", id, GoalName(goalID), role)}
}
