package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// EndGoal ends an active goal as done or cleared, backed by the user's
// decision. It refuses a state other than done or cleared, a goal that does
// not exist or is no longer active, and a decision that is missing, open,
// answered by someone other than the user, or already backing a goal. The read
// and the guarded update run inside one BEGIN IMMEDIATE transaction.
func (l *Ledger) EndGoal(id, decision int64, state string) error {
	if state != GoalDone && state != GoalCleared {
		return goalRefusal{fmt.Sprintf("goal end state %q is not done or cleared", state)}
	}
	ctx := context.Background()
	return retryBusy(func() error {
		conn, err := l.db.Conn(ctx)
		if err != nil {
			return fmt.Errorf("end goal: %w", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
			return fmt.Errorf("end goal: %w", err)
		}
		committed := false
		defer func() {
			if !committed {
				conn.ExecContext(context.Background(), "ROLLBACK")
			}
		}()
		var current string
		err = conn.QueryRowContext(ctx, `SELECT state FROM goals WHERE id = ?`, id).Scan(&current)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return goalRefusal{fmt.Sprintf("goal %s does not exist", GoalName(id))}
		case err != nil:
			return fmt.Errorf("end goal: %w", err)
		case current != GoalActive:
			return goalRefusal{fmt.Sprintf("goal %s is already %s", GoalName(id), current)}
		}
		if err := checkGoalDecision(ctx, conn, decision); err != nil {
			var refusal goalRefusal
			if errors.As(err, &refusal) {
				return err
			}
			return fmt.Errorf("end goal: %w", err)
		}
		endedAt := time.Now().UTC().Format(time.RFC3339Nano)
		res, err := conn.ExecContext(ctx,
			`UPDATE goals SET state = ?, ended_at = ?, end_decision = ? WHERE id = ? AND state = 'active'`,
			state, endedAt, decision, id,
		)
		if err != nil {
			return fmt.Errorf("end goal: %w", err)
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("end goal: %w", err)
		}
		if affected == 0 {
			var ended string
			if err := conn.QueryRowContext(ctx, `SELECT state FROM goals WHERE id = ?`, id).Scan(&ended); err != nil {
				return fmt.Errorf("end goal: %w", err)
			}
			return goalRefusal{fmt.Sprintf("goal %s is already %s", GoalName(id), ended)}
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fmt.Errorf("end goal: %w", err)
		}
		committed = true
		return nil
	})
}
