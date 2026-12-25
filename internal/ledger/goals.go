package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// States of a goal row: active while the repository is locked to it, then
// done or cleared when it ends. The partial unique index allows at most one
// active row.
const (
	GoalActive  = "active"
	GoalDone    = "done"
	GoalCleared = "cleared"
)

// Goal is one locked goal of the repository. EndedAt and EndDecision stay
// zero while the goal is active. Evidence is empty when the goal has none, and
// Accept is the normalised text of ParseGoalAccept, empty without evidence.
type Goal struct {
	ID          int64
	SetAt       time.Time
	Target      string
	SetDecision int64
	Evidence    string
	Accept      string
	State       string
	EndedAt     time.Time
	EndDecision int64
}

// GoalName returns the display id of a goal, such as G-1.
func GoalName(id int64) string {
	return fmt.Sprintf("G-%d", id)
}

// GoalAccept is a parsed acceptance: an operator and a number, optionally
// followed by one unit word. Text keeps the number as the user typed it.
type GoalAccept struct {
	Op     string
	Number float64
	Unit   string
	Text   string
}

// ActiveGoal returns the active goal. A ledger with no goal row, or a
// read-only ledger from before the goals table, answers with ok false and no
// error. It never writes.
func (l *Ledger) ActiveGoal() (Goal, bool, error) {
	var found int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goals'`).Scan(&found); err != nil {
		return Goal{}, false, fmt.Errorf("read goals schema: %w", err)
	}
	if found == 0 {
		return Goal{}, false, nil
	}
	var g Goal
	var setAt string
	var endedAt sql.NullString
	err := l.db.QueryRow(
		`SELECT id, set_at, target, set_decision, evidence, accept, state, ended_at, end_decision FROM goals WHERE state = 'active' ORDER BY id ASC LIMIT 1`,
	).Scan(&g.ID, &setAt, &g.Target, &g.SetDecision, &g.Evidence, &g.Accept, &g.State, &endedAt, &g.EndDecision)
	if errors.Is(err, sql.ErrNoRows) {
		return Goal{}, false, nil
	}
	if err != nil {
		return Goal{}, false, fmt.Errorf("query active goal: %w", err)
	}
	if g.SetAt, err = time.Parse(time.RFC3339Nano, setAt); err != nil {
		return Goal{}, false, fmt.Errorf("goal %s set_at %q: %w", GoalName(g.ID), setAt, err)
	}
	if endedAt.Valid {
		if g.EndedAt, err = time.Parse(time.RFC3339Nano, endedAt.String); err != nil {
			return Goal{}, false, fmt.Errorf("goal %s ended_at %q: %w", GoalName(g.ID), endedAt.String, err)
		}
	}
	return g, true, nil
}

// ParseGoalAccept parses an acceptance such as "< 3600 s". It accepts an
// operator (< <= > >= =), a plain decimal number with an optional sign, and
// optionally one unit word after a space. Anything else is refused; exponents,
// NaN and Inf are not decimal numbers.
func ParseGoalAccept(s string) (GoalAccept, error) {
	text := strings.TrimSpace(s)
	if text == "" {
		return GoalAccept{}, fmt.Errorf(`accept %q: an acceptance needs an operator and a number, for example "< 3600 s"`, s)
	}
	var op string
	for _, candidate := range []string{"<=", ">=", "<", ">", "="} {
		if strings.HasPrefix(text, candidate) {
			op = candidate
			break
		}
	}
	if op == "" {
		return GoalAccept{}, fmt.Errorf(`accept %q: an operator is needed (< <= > >= =), for example "< 3600 s"`, s)
	}
	rest := strings.TrimSpace(text[len(op):])
	if rest == "" {
		return GoalAccept{}, fmt.Errorf("accept %q: the operator needs a decimal number after it", s)
	}
	fields := strings.Fields(rest)
	number := fields[0]
	if !isDecimalNumber(number) {
		return GoalAccept{}, fmt.Errorf("accept %q: %q is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)", s, number)
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || math.IsInf(value, 0) {
		return GoalAccept{}, fmt.Errorf("accept %q: %q is too large a number", s, number)
	}
	if len(fields) > 2 {
		return GoalAccept{}, fmt.Errorf("accept %q: the unit is one word after a space", s)
	}
	unit := ""
	normalised := op + " " + number
	if len(fields) == 2 {
		unit = fields[1]
		normalised += " " + unit
	}
	return GoalAccept{Op: op, Number: value, Unit: unit, Text: normalised}, nil
}

// isDecimalNumber reports whether s is an optional sign, one or more digits,
// and optionally a point followed by one or more digits. No exponent.
func isDecimalNumber(s string) bool {
	if s == "" {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	digits := 0
	point := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '.' && !point:
			if i == len(s)-1 || digits == 0 {
				return false
			}
			point = true
		default:
			return false
		}
	}
	return digits > 0
}
