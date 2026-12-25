package ledger

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrateV13AddsGoalsAndKeepsRows(t *testing.T) {
	t.Run("keeps", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "l.db")
		l, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.NewTask("old task", "one-shot", "t/1-old"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent("T-1", "tier", "one-shot"); err != nil {
			t.Fatal(err)
		}
		if _, err := l.AddDecision("Q?", "A", "user", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state) VALUES (?, 'target', 1, 'active')`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
		if _, err := l.db.Exec(`INSERT INTO goal_checks (goal, time, sha, result, value) VALUES (1, ?, 'abc', 'met', '1')`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		raw, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raw.Exec("PRAGMA user_version=13"); err != nil {
			t.Fatal(err)
		}
		raw.Close()

		l, err = Open(path)
		if err != nil {
			t.Fatalf("Open v13 with goal tables: %v", err)
		}
		if !hasTable(t, l.db, "goals") || !hasTable(t, l.db, "goal_checks") {
			t.Fatal("goal tables missing after Open")
		}
		var version int
		if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version != len(steps) || version != 14 {
			t.Fatalf("user_version = %d, want %d", version, len(steps))
		}
		if task, err := l.Task("T-1"); err != nil || task.Title != "old task" {
			t.Fatalf("task after migration = %+v, %v", task, err)
		}
		if events, err := l.Events("T-1"); err != nil || len(events) != 1 {
			t.Fatalf("events after migration = %+v, %v", events, err)
		}
		if decisions, err := l.Decisions(); err != nil || len(decisions) != 1 {
			t.Fatalf("decisions after migration = %+v, %v", decisions, err)
		}
		var goals, checks int
		if err := l.db.QueryRow("SELECT COUNT(*) FROM goals").Scan(&goals); err != nil {
			t.Fatal(err)
		}
		if err := l.db.QueryRow("SELECT COUNT(*) FROM goal_checks").Scan(&checks); err != nil {
			t.Fatal(err)
		}
		if goals != 1 || checks != 1 {
			t.Fatalf("goal rows = %d, %d; want 1, 1", goals, checks)
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}

		again, err := Open(path)
		if err != nil {
			t.Fatalf("third Open: %v", err)
		}
		defer again.Close()
		if err := again.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if version != 14 {
			t.Fatalf("user_version after third Open = %d, want 14", version)
		}
	})

	t.Run("creates", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "l.db")
		l, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := l.NewTask("old task", "one-shot", "t/1-old"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent("T-1", "tier", "one-shot"); err != nil {
			t.Fatal(err)
		}
		if _, err := l.AddDecision("Q?", "A", "user", ""); err != nil {
			t.Fatal(err)
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		raw, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := raw.Exec("DROP TABLE goals; DROP TABLE goal_checks; PRAGMA user_version=13"); err != nil {
			t.Fatal(err)
		}
		raw.Close()

		l, err = Open(path)
		if err != nil {
			t.Fatalf("Open v13: %v", err)
		}
		defer l.Close()
		if !hasTable(t, l.db, "goals") || !hasTable(t, l.db, "goal_checks") {
			t.Fatal("upgrade did not recreate both goal tables")
		}
		if task, err := l.Task("T-1"); err != nil || task.Title != "old task" {
			t.Fatalf("task after migration = %+v, %v", task, err)
		}
		if events, err := l.Events("T-1"); err != nil || len(events) != 1 {
			t.Fatalf("events after migration = %+v, %v", events, err)
		}
		if decisions, err := l.Decisions(); err != nil || len(decisions) != 1 {
			t.Fatalf("decisions after migration = %+v, %v", decisions, err)
		}
		if g, ok, err := l.ActiveGoal(); err != nil || ok {
			t.Fatalf("ActiveGoal on empty table = %+v, %v, %v; want false, nil", g, ok, err)
		}
	})
}

func TestActiveGoalOnReadOnlyV13Ledger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("DROP TABLE goals; DROP TABLE goal_checks; PRAGMA user_version=13"); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if g, ok, err := ro.ActiveGoal(); err != nil || ok {
		t.Fatalf("ActiveGoal on read-only v13 ledger = %+v, %v, %v; want false, nil", g, ok, err)
	}
	if err := ro.Close(); err != nil {
		t.Fatal(err)
	}

	raw, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var version int
	if err := raw.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 13 {
		t.Fatalf("user_version = %d, want 13; the read path wrote", version)
	}
}

func TestGoalsOneActiveIndex(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state) VALUES (?, 'target', 1, 'active')`, now); err != nil {
		t.Fatal(err)
	}
	_, err = l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state) VALUES (?, 'target', 1, 'active')`, now)
	if err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		t.Fatalf("second active insert error = %v; want UNIQUE constraint failed", err)
	}
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state, ended_at) VALUES (?, 'target', 1, 'done', ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state, ended_at) VALUES (?, 'target', 1, 'cleared', ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state, ended_at) VALUES (?, 'target', 1, 'done', ?)`, now, now); err != nil {
		t.Fatal(err)
	}
}

func TestActiveGoalFieldsAndEndedSkipped(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	setAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := l.db.Exec(
		`INSERT INTO goals (set_at, target, set_decision, evidence, accept, state, ended_at, end_decision) VALUES (?, 'make tests pass', 7, 'D-1', '< 3600 s', 'active', NULL, 0)`,
		setAt,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state, ended_at) VALUES (?, 'done goal', 8, 'done', ?)`, setAt, setAt); err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state, ended_at) VALUES (?, 'cleared goal', 9, 'cleared', ?)`, setAt, setAt); err != nil {
		t.Fatal(err)
	}
	g, ok, err := l.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want a row", g, ok, err)
	}
	if g.ID != 1 || g.Target != "make tests pass" || g.SetDecision != 7 || g.Evidence != "D-1" || g.Accept != "< 3600 s" || g.State != "active" {
		t.Fatalf("ActiveGoal fields = %+v", g)
	}
	wantAt, err := time.Parse(time.RFC3339Nano, setAt)
	if err != nil {
		t.Fatal(err)
	}
	if !g.SetAt.Equal(wantAt) {
		t.Fatalf("SetAt = %v, want %v", g.SetAt, wantAt)
	}
	if !g.EndedAt.IsZero() || g.EndDecision != 0 {
		t.Fatalf("ended fields = %v, %d; want zero, 0", g.EndedAt, g.EndDecision)
	}
	if _, err := l.db.Exec(`UPDATE goals SET state = 'done', ended_at = ? WHERE id = 1`, setAt); err != nil {
		t.Fatal(err)
	}
	if g, ok, err := l.ActiveGoal(); err != nil || ok {
		t.Fatalf("ActiveGoal after ending = %+v, %v, %v; want false, nil", g, ok, err)
	}
}

func TestActiveGoalDamagedSetAt(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.db.Exec(`INSERT INTO goals (set_at, target, set_decision, state) VALUES ('nope', 'target', 1, 'active')`); err != nil {
		t.Fatal(err)
	}
	_, ok, err := l.ActiveGoal()
	if ok || err == nil {
		t.Fatalf("ActiveGoal = ok %v, err %v; want an error", ok, err)
	}
	if !strings.Contains(err.Error(), "G-1") || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("error = %q; want it to name G-1 and nope", err)
	}
}

func TestParseGoalAcceptValid(t *testing.T) {
	cases := []struct {
		in   string
		want GoalAccept
	}{
		{"< 3600 s", GoalAccept{Op: "<", Number: 3600, Unit: "s", Text: "< 3600 s"}},
		{"<= 3.5", GoalAccept{Op: "<=", Number: 3.5, Text: "<= 3.5"}},
		{"> 0", GoalAccept{Op: ">", Number: 0, Text: "> 0"}},
		{">= -2", GoalAccept{Op: ">=", Number: -2, Text: ">= -2"}},
		{"= 12", GoalAccept{Op: "=", Number: 12, Text: "= 12"}},
		{"<3600", GoalAccept{Op: "<", Number: 3600, Text: "< 3600"}},
		{" <  3.50   kg ", GoalAccept{Op: "<", Number: 3.5, Unit: "kg", Text: "< 3.50 kg"}},
		{"<= 3.50", GoalAccept{Op: "<=", Number: 3.5, Text: "<= 3.50"}},
	}
	for _, c := range cases {
		got, err := ParseGoalAccept(c.in)
		if err != nil {
			t.Errorf("ParseGoalAccept(%q) error = %v; want nil", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseGoalAccept(%q) = %+v; want %+v", c.in, got, c.want)
		}
	}
}

func TestParseGoalAcceptInvalid(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", `accept "": an acceptance needs an operator and a number, for example "< 3600 s"`},
		{" ", `accept " ": an acceptance needs an operator and a number, for example "< 3600 s"`},
		{"3600 s", `accept "3600 s": an operator is needed (< <= > >= =), for example "< 3600 s"`},
		{"<", `accept "<": the operator needs a decimal number after it`},
		{"< abc", `accept "< abc": "abc" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< 1e5", `accept "< 1e5": "1e5" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< NaN", `accept "< NaN": "NaN" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< Inf", `accept "< Inf": "Inf" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< 3600s", `accept "< 3600s": "3600s" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< .5", `accept "< .5": ".5" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< 3.", `accept "< 3.": "3." is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"< 1.2.3", `accept "< 1.2.3": "1.2.3" is not a decimal number (an optional sign, digits, optionally a point and more digits; no exponent)`},
		{"≈ 3600", `accept "≈ 3600": an operator is needed (< <= > >= =), for example "< 3600 s"`},
		{"< 1 s s", `accept "< 1 s s": the unit is one word after a space`},
		{"< " + strings.Repeat("9", 400), `accept "< ` + strings.Repeat("9", 400) + `": "` + strings.Repeat("9", 400) + `" is too large a number`},
	}
	for _, c := range cases {
		_, err := ParseGoalAccept(c.in)
		if err == nil {
			t.Errorf("ParseGoalAccept(%q) error = nil; want %q", c.in, c.want)
			continue
		}
		if err.Error() != c.want {
			t.Errorf("ParseGoalAccept(%q) error = %q; want %q", c.in, err.Error(), c.want)
		}
	}
}
