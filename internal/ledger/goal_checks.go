package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Results of a goal check row. GoalUnmeasurable is shown but never stored.
const (
	GoalMet          = "met"
	GoalNotMet       = "not met"
	GoalCheckError   = "error"
	GoalUnmeasurable = "unmeasurable" // shown, never stored
)

// GoalCheck is one stored check of a goal. Task is empty for a check by hand.
// Value is the number as the command printed it, empty for an error; Detail
// carries the reason of an error and is empty otherwise.
type GoalCheck struct {
	ID     int64
	Goal   int64
	Time   time.Time
	Task   string
	SHA    string
	Result string
	Value  string
	Detail string
}

// ErrGoalNotActive is returned when a check names a goal that is missing or no
// longer active.
var ErrGoalNotActive = errors.New("the goal is no longer active")

// maxGoalCheckDetail is the limit of a check's detail, in runes.
const maxGoalCheckDetail = 200

// JudgeGoal reads the acceptance from the last non-blank line of stdout. The
// line is a decimal number alone, or followed by one space and the
// acceptance's unit; a number alone is judged even when a unit is named. It
// returns the result together with the number as printed, or an error result
// with its reason in detail.
func JudgeGoal(accept GoalAccept, stdout string) (result, value, detail string) {
	switch accept.Op {
	case "<", "<=", ">", ">=", "=":
	default:
		return GoalCheckError, "", "the goal has no acceptance"
	}
	line := lastNonBlankLine(stdout)
	if line == "" {
		return GoalCheckError, "", "the command printed no line"
	}
	fields := strings.Fields(line)
	if len(fields) >= 3 {
		return GoalCheckError, "", fmt.Sprintf("the last line is not a number: %q", line)
	}
	number := fields[0]
	if !isDecimalNumber(number) {
		return GoalCheckError, "", fmt.Sprintf("the last line is not a number: %q", line)
	}
	if len(fields) == 2 && fields[1] != accept.Unit {
		if accept.Unit == "" {
			return GoalCheckError, "", fmt.Sprintf("the last line has the unit %q; the acceptance has none", fields[1])
		}
		return GoalCheckError, "", fmt.Sprintf("the last line has the unit %q; the acceptance has %q", fields[1], accept.Unit)
	}
	if len(number) > 64 {
		return GoalCheckError, "", "the number on the last line is too long"
	}
	n, err := strconv.ParseFloat(number, 64)
	if err != nil || math.IsInf(n, 0) {
		return GoalCheckError, "", "the number on the last line is too large"
	}
	met := false
	switch accept.Op {
	case "<":
		met = n < accept.Number
	case "<=":
		met = n <= accept.Number
	case ">":
		met = n > accept.Number
	case ">=":
		met = n >= accept.Number
	case "=":
		met = n == accept.Number
	}
	if met {
		return GoalMet, number, ""
	}
	return GoalNotMet, number, ""
}

// lastNonBlankLine returns stdout's last line that is not blank, with its
// surrounding space removed, or "" when every line is blank.
func lastNonBlankLine(stdout string) string {
	lines := strings.Split(stdout, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// cutGoalCheckDetail keeps a detail whole up to the limit and cuts a longer
// one to the limit minus one runes with an ellipsis appended.
func cutGoalCheckDetail(detail string) string {
	runes := []rune(detail)
	if len(runes) <= maxGoalCheckDetail {
		return detail
	}
	return string(runes[:maxGoalCheckDetail-1]) + "…"
}

// AddGoalCheck stores a check of an active goal and returns the previous check
// of that goal when there is one. It refuses a result outside met, not met and
// error, a blank sha, and a goal that is missing or no longer active. The read
// and the insert run inside one BEGIN IMMEDIATE transaction.
func (l *Ledger) AddGoalCheck(c GoalCheck) (prev GoalCheck, hasPrev bool, err error) {
	if c.Result != GoalMet && c.Result != GoalNotMet && c.Result != GoalCheckError {
		return GoalCheck{}, false, goalRefusal{fmt.Sprintf("goal check result %q is not met, not met or error", c.Result)}
	}
	if strings.TrimSpace(c.SHA) == "" {
		return GoalCheck{}, false, goalRefusal{"a goal check needs a sha"}
	}
	ctx := context.Background()
	err = retryBusy(func() error {
		conn, err := l.db.Conn(ctx)
		if err != nil {
			return fmt.Errorf("add goal check: %w", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
			return fmt.Errorf("add goal check: %w", err)
		}
		committed := false
		defer func() {
			if !committed {
				conn.ExecContext(context.Background(), "ROLLBACK")
			}
		}()
		var state string
		err = conn.QueryRowContext(ctx, `SELECT state FROM goals WHERE id = ?`, c.Goal).Scan(&state)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrGoalNotActive
		case err != nil:
			return fmt.Errorf("add goal check: %w", err)
		case state != GoalActive:
			return ErrGoalNotActive
		}
		var p GoalCheck
		var prevTime string
		found := false
		err = conn.QueryRowContext(ctx,
			`SELECT id, goal, time, task, sha, result, value, detail FROM goal_checks WHERE goal = ? ORDER BY id DESC LIMIT 1`,
			c.Goal,
		).Scan(&p.ID, &p.Goal, &prevTime, &p.Task, &p.SHA, &p.Result, &p.Value, &p.Detail)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return fmt.Errorf("add goal check: %w", err)
		default:
			if p.Time, err = time.Parse(time.RFC3339Nano, prevTime); err != nil {
				return fmt.Errorf("add goal check: goal check %d time %q: %w", p.ID, prevTime, err)
			}
			found = true
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO goal_checks (goal, time, task, sha, result, value, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			c.Goal, now, c.Task, c.SHA, c.Result, c.Value, cutGoalCheckDetail(c.Detail),
		); err != nil {
			return fmt.Errorf("add goal check: %w", err)
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return fmt.Errorf("add goal check: %w", err)
		}
		committed = true
		prev = p
		hasPrev = found
		return nil
	})
	if err != nil {
		return GoalCheck{}, false, err
	}
	return prev, hasPrev, nil
}

// LatestGoalCheck returns the newest check of a goal. A ledger with no
// goal_checks table, or no row for the goal, answers false with no error. It
// never writes.
func (l *Ledger) LatestGoalCheck(goal int64) (GoalCheck, bool, error) {
	var found int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goal_checks'`).Scan(&found); err != nil {
		return GoalCheck{}, false, fmt.Errorf("read goal check schema: %w", err)
	}
	if found == 0 {
		return GoalCheck{}, false, nil
	}
	var c GoalCheck
	var timeText string
	err := l.db.QueryRow(
		`SELECT id, goal, time, task, sha, result, value, detail FROM goal_checks WHERE goal = ? ORDER BY id DESC LIMIT 1`,
		goal,
	).Scan(&c.ID, &c.Goal, &timeText, &c.Task, &c.SHA, &c.Result, &c.Value, &c.Detail)
	if errors.Is(err, sql.ErrNoRows) {
		return GoalCheck{}, false, nil
	}
	if err != nil {
		return GoalCheck{}, false, fmt.Errorf("query goal check: %w", err)
	}
	if c.Time, err = time.Parse(time.RFC3339Nano, timeText); err != nil {
		return GoalCheck{}, false, fmt.Errorf("goal check %d time %q: %w", c.ID, timeText, err)
	}
	return c, true, nil
}
