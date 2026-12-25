package ledger

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func goalCheckCount(t *testing.T, l *Ledger) int {
	t.Helper()
	var n int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM goal_checks`).Scan(&n); err != nil {
		t.Fatalf("count goal checks: %v", err)
	}
	return n
}

func TestJudgeGoal(t *testing.T) {
	type judgeCase struct {
		name   string
		accept GoalAccept
		stdout string
		result string
		value  string
		detail string
	}
	met := map[string]bool{"8": true, "10": false, "12": false}
	opMet := map[string]map[string]bool{
		"<":  met,
		"<=": {"8": true, "10": true, "12": false},
		">":  {"8": false, "10": false, "12": true},
		">=": {"8": false, "10": true, "12": true},
		"=":  {"8": false, "10": true, "12": false},
	}
	var cases []judgeCase
	for _, op := range []string{"<", "<=", ">", ">=", "="} {
		for _, number := range []string{"8", "10", "12"} {
			result := GoalNotMet
			if opMet[op][number] {
				result = GoalMet
			}
			cases = append(cases, judgeCase{
				name:   op + " " + number,
				accept: GoalAccept{Op: op, Number: 10},
				stdout: number,
				result: result,
				value:  number,
			})
		}
	}
	cases = append(cases, judgeCase{
		"unit matches",
		GoalAccept{Op: "<", Number: 10, Unit: "s"},
		"8 s",
		GoalMet, "8", "",
	}, judgeCase{
		"unit absent from line",
		GoalAccept{Op: "<", Number: 10, Unit: "s"},
		"8",
		GoalMet, "8", "",
	}, judgeCase{
		"wrong unit",
		GoalAccept{Op: "<", Number: 10, Unit: "s"},
		"8 ms",
		GoalCheckError, "", `the last line has the unit "ms"; the acceptance has "s"`,
	}, judgeCase{
		"unit with no acceptance unit",
		GoalAccept{Op: "<", Number: 10},
		"8 ms",
		GoalCheckError, "", `the last line has the unit "ms"; the acceptance has none`,
	}, judgeCase{
		"negative number",
		GoalAccept{Op: "<", Number: 0},
		"-5",
		GoalMet, "-5", "",
	}, judgeCase{
		"signed number",
		GoalAccept{Op: ">", Number: 0},
		"+5",
		GoalMet, "+5", "",
	}, judgeCase{
		"trailing zero equals shorter decimal",
		GoalAccept{Op: "=", Number: 0.1},
		"0.10",
		GoalMet, "0.10", "",
	}, judgeCase{
		"earlier lines and trailing blanks",
		GoalAccept{Op: "=", Number: 42},
		"noise\n\n 42 \n\n",
		GoalMet, "42", "",
	}, judgeCase{
		"carriage return on judged line",
		GoalAccept{Op: "=", Number: 42},
		"42\r\n",
		GoalMet, "42", "",
	}, judgeCase{
		"empty output",
		GoalAccept{Op: "<", Number: 10},
		"",
		GoalCheckError, "", "the command printed no line",
	}, judgeCase{
		"only blank lines",
		GoalAccept{Op: "<", Number: 10},
		"\n   \n\t\n",
		GoalCheckError, "", "the command printed no line",
	}, judgeCase{
		"word",
		GoalAccept{Op: "<", Number: 10},
		"done",
		GoalCheckError, "", `the last line is not a number: "done"`,
	}, judgeCase{
		"three words",
		GoalAccept{Op: "<", Number: 10, Unit: "s"},
		"42 s ok",
		GoalCheckError, "", `the last line is not a number: "42 s ok"`,
	}, judgeCase{
		"exponent",
		GoalAccept{Op: "<", Number: 10},
		"1e5",
		GoalCheckError, "", `the last line is not a number: "1e5"`,
	}, judgeCase{
		"comma number",
		GoalAccept{Op: "<", Number: 10},
		"1,000",
		GoalCheckError, "", `the last line is not a number: "1,000"`,
	}, judgeCase{
		"64-character number",
		GoalAccept{Op: ">", Number: 0},
		strings.Repeat("1", 64),
		GoalMet, strings.Repeat("1", 64), "",
	}, judgeCase{
		"65-character number",
		GoalAccept{Op: ">", Number: 0},
		strings.Repeat("1", 65),
		GoalCheckError, "", "the number on the last line is too long",
	}, judgeCase{
		"zero accept with line",
		GoalAccept{},
		"42",
		GoalCheckError, "", "the goal has no acceptance",
	}, judgeCase{
		"zero accept with empty output",
		GoalAccept{},
		"",
		GoalCheckError, "", "the goal has no acceptance",
	})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result, value, detail := JudgeGoal(c.accept, c.stdout)
			if result != c.result || value != c.value || detail != c.detail {
				t.Fatalf("JudgeGoal(%+v, %q) = %q, %q, %q; want %q, %q, %q",
					c.accept, c.stdout, result, value, detail, c.result, c.value, c.detail)
			}
		})
	}
}

func TestAddGoalCheckReturnsPrevious(t *testing.T) {
	l := newGoalLedger(t)
	d := addUserDecision(t, l, "yes")
	g, err := l.SetGoal("ship v2.1", d, "go test ./...", "< 3600 s")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	before := time.Now()
	first := GoalCheck{Goal: g.ID, Task: "", SHA: "abc123", Result: GoalMet, Value: "12", Detail: ""}
	prev, hasPrev, err := l.AddGoalCheck(first)
	if err != nil {
		t.Fatalf("first AddGoalCheck: %v", err)
	}
	if hasPrev || prev != (GoalCheck{}) {
		t.Fatalf("first AddGoalCheck prev = %+v, %v; want zero, false", prev, hasPrev)
	}
	storedFirst, ok, err := l.LatestGoalCheck(g.ID)
	if err != nil || !ok {
		t.Fatalf("LatestGoalCheck first = %+v, %v, %v", storedFirst, ok, err)
	}
	if storedFirst.Goal != g.ID || storedFirst.Task != first.Task || storedFirst.SHA != first.SHA ||
		storedFirst.Result != first.Result || storedFirst.Value != first.Value || storedFirst.Detail != first.Detail {
		t.Fatalf("stored first check = %+v; want fields of %+v", storedFirst, first)
	}

	oldTime := time.Date(2000, 1, 2, 3, 4, 5, 0, time.UTC)
	second := GoalCheck{
		ID:     9999,
		Goal:   g.ID,
		Time:   oldTime,
		Task:   "T-7",
		SHA:    "def456",
		Result: GoalNotMet,
		Value:  "99",
		Detail: "missed the target",
	}
	prev, hasPrev, err = l.AddGoalCheck(second)
	if err != nil {
		t.Fatalf("second AddGoalCheck: %v", err)
	}
	if !hasPrev {
		t.Fatalf("second AddGoalCheck hasPrev = false; want true")
	}
	if prev.ID != storedFirst.ID || prev.Goal != storedFirst.Goal || !prev.Time.Equal(storedFirst.Time) ||
		prev.Task != storedFirst.Task || prev.SHA != storedFirst.SHA || prev.Result != storedFirst.Result ||
		prev.Value != storedFirst.Value || prev.Detail != storedFirst.Detail {
		t.Fatalf("second AddGoalCheck prev = %+v; want %+v", prev, storedFirst)
	}
	after := time.Now().UTC()
	latest, ok, err := l.LatestGoalCheck(g.ID)
	if err != nil || !ok {
		t.Fatalf("LatestGoalCheck second = %+v, %v, %v", latest, ok, err)
	}
	if latest.ID <= storedFirst.ID || latest.ID == 9999 {
		t.Fatalf("latest id = %d; want above %d and not 9999", latest.ID, storedFirst.ID)
	}
	if latest.Goal != g.ID || latest.Task != second.Task || latest.SHA != second.SHA ||
		latest.Result != second.Result || latest.Value != second.Value || latest.Detail != second.Detail {
		t.Fatalf("latest check = %+v; want fields of %+v", latest, second)
	}
	if latest.Time.Before(before) || latest.Time.After(after) {
		t.Fatalf("latest time = %v; want between %v and %v", latest.Time, before, after)
	}
}

func TestAddGoalCheckGoalNotActive(t *testing.T) {
	l := newGoalLedger(t)
	d1 := addUserDecision(t, l, "yes")
	g, err := l.SetGoal("ship v2.1", d1, "go test ./...", "< 3600 s")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	if _, _, err := l.AddGoalCheck(GoalCheck{Goal: g.ID, SHA: "abc123", Result: GoalMet, Value: "1"}); err != nil {
		t.Fatalf("AddGoalCheck before end: %v", err)
	}
	d2 := addUserDecision(t, l, "yes")
	if err := l.EndGoal(g.ID, d2, GoalDone); err != nil {
		t.Fatalf("EndGoal: %v", err)
	}
	before := goalCheckCount(t, l)
	for _, goalID := range []int64{g.ID, 9999} {
		prev, hasPrev, err := l.AddGoalCheck(GoalCheck{Goal: goalID, SHA: "def456", Result: GoalMet, Value: "2"})
		if !errors.Is(err, ErrGoalNotActive) {
			t.Fatalf("AddGoalCheck goal %d error = %v; want ErrGoalNotActive", goalID, err)
		}
		if hasPrev || prev != (GoalCheck{}) {
			t.Fatalf("AddGoalCheck goal %d prev = %+v, %v; want zero, false", goalID, prev, hasPrev)
		}
		if got := goalCheckCount(t, l); got != before {
			t.Fatalf("goal check rows = %d after refusal; want %d", got, before)
		}
	}
}

func TestAddGoalCheckRefusals(t *testing.T) {
	l := newGoalLedger(t)
	d := addUserDecision(t, l, "yes")
	if _, err := l.SetGoal("ship v2.1", d, "go test ./...", "< 3600 s"); err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	before := goalCheckCount(t, l)
	cases := []struct {
		name   string
		result string
		sha    string
		want   string
	}{
		{"unmeasurable result", GoalUnmeasurable, "abc123", `goal check result "unmeasurable" is not met, not met or error`},
		{"empty result", "", "abc123", `goal check result "" is not met, not met or error`},
		{"capitalised result", "Met", "abc123", `goal check result "Met" is not met, not met or error`},
		{"blank sha", GoalMet, "", "a goal check needs a sha"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := l.AddGoalCheck(GoalCheck{Goal: 1, SHA: c.sha, Result: c.result})
			if err == nil || err.Error() != c.want {
				t.Fatalf("AddGoalCheck error = %v; want %q", err, c.want)
			}
			if got := goalCheckCount(t, l); got != before {
				t.Fatalf("goal check rows = %d after refusal; want %d", got, before)
			}
		})
	}
}

func TestAddGoalCheckCutsDetail(t *testing.T) {
	l := newGoalLedger(t)
	d := addUserDecision(t, l, "yes")
	g, err := l.SetGoal("ship v2.1", d, "go test ./...", "< 3600 s")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	atLimit := strings.Repeat("é", 196) + "\n" + "abc"
	if n := len([]rune(atLimit)); n != 200 {
		t.Fatalf("atLimit runes = %d; want 200", n)
	}
	if _, _, err := l.AddGoalCheck(GoalCheck{Goal: g.ID, SHA: "abc123", Result: GoalCheckError, Detail: atLimit}); err != nil {
		t.Fatalf("AddGoalCheck 200 runes: %v", err)
	}
	got, ok, err := l.LatestGoalCheck(g.ID)
	if err != nil || !ok {
		t.Fatalf("LatestGoalCheck 200 runes = %+v, %v, %v", got, ok, err)
	}
	if got.Detail != atLimit {
		t.Fatalf("stored detail = %q; want whole %q", got.Detail, atLimit)
	}

	overLimit := strings.Repeat("é", 197) + "\n" + "abc"
	if n := len([]rune(overLimit)); n != 201 {
		t.Fatalf("overLimit runes = %d; want 201", n)
	}
	if _, _, err := l.AddGoalCheck(GoalCheck{Goal: g.ID, SHA: "def456", Result: GoalCheckError, Detail: overLimit}); err != nil {
		t.Fatalf("AddGoalCheck 201 runes: %v", err)
	}
	got, ok, err = l.LatestGoalCheck(g.ID)
	if err != nil || !ok {
		t.Fatalf("LatestGoalCheck 201 runes = %+v, %v, %v", got, ok, err)
	}
	want := string([]rune(overLimit)[:199]) + "…"
	if got.Detail != want {
		t.Fatalf("stored detail = %q; want %q", got.Detail, want)
	}
	if n := len([]rune(got.Detail)); n != 200 {
		t.Fatalf("stored detail runes = %d; want 200", n)
	}
}

func TestLatestGoalCheckNoRow(t *testing.T) {
	t.Run("no check", func(t *testing.T) {
		l := newGoalLedger(t)
		d := addUserDecision(t, l, "yes")
		g, err := l.SetGoal("ship v2.1", d, "go test ./...", "< 3600 s")
		if err != nil {
			t.Fatalf("SetGoal: %v", err)
		}
		got, ok, err := l.LatestGoalCheck(g.ID)
		if err != nil || ok || got != (GoalCheck{}) {
			t.Fatalf("LatestGoalCheck = %+v, %v, %v; want zero, false, nil", got, ok, err)
		}
	})

	t.Run("other goal", func(t *testing.T) {
		l := newGoalLedger(t)
		d1 := addUserDecision(t, l, "yes")
		first, err := l.SetGoal("first goal", d1, "go test ./...", "< 3600 s")
		if err != nil {
			t.Fatalf("SetGoal first: %v", err)
		}
		if _, _, err := l.AddGoalCheck(GoalCheck{Goal: first.ID, SHA: "abc123", Result: GoalMet, Value: "1"}); err != nil {
			t.Fatalf("AddGoalCheck: %v", err)
		}
		d2 := addUserDecision(t, l, "yes")
		if err := l.EndGoal(first.ID, d2, GoalDone); err != nil {
			t.Fatalf("EndGoal: %v", err)
		}
		d3 := addUserDecision(t, l, "yes")
		second, err := l.SetGoal("second goal", d3, "", "")
		if err != nil {
			t.Fatalf("SetGoal second: %v", err)
		}
		got, ok, err := l.LatestGoalCheck(second.ID)
		if err != nil || ok || got != (GoalCheck{}) {
			t.Fatalf("LatestGoalCheck for new goal = %+v, %v, %v; want zero, false, nil", got, ok, err)
		}
	})

	t.Run("read-only v13", func(t *testing.T) {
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
		got, ok, err := ro.LatestGoalCheck(1)
		if err != nil || ok || got != (GoalCheck{}) {
			t.Fatalf("LatestGoalCheck on read-only v13 ledger = %+v, %v, %v; want zero, false, nil", got, ok, err)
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
		var tables int
		if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goal_checks'`).Scan(&tables); err != nil {
			t.Fatal(err)
		}
		if tables != 0 {
			t.Fatalf("goal_checks table count = %d; want 0", tables)
		}
	})

	t.Run("damaged time", func(t *testing.T) {
		l := newGoalLedger(t)
		d := addUserDecision(t, l, "yes")
		g, err := l.SetGoal("ship v2.1", d, "go test ./...", "< 3600 s")
		if err != nil {
			t.Fatalf("SetGoal: %v", err)
		}
		res, err := l.db.Exec(
			`INSERT INTO goal_checks (goal, time, task, sha, result, value, detail) VALUES (?, 'not-a-time', '', 'abc123', 'met', '1', '')`,
			g.ID,
		)
		if err != nil {
			t.Fatalf("insert damaged check: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		got, ok, err := l.LatestGoalCheck(g.ID)
		if err == nil || ok {
			t.Fatalf("LatestGoalCheck damaged time = %+v, %v, %v; want an error", got, ok, err)
		}
		if !strings.Contains(err.Error(), strconv.FormatInt(id, 10)) {
			t.Fatalf("LatestGoalCheck error = %q; want it to name check id %d", err.Error(), id)
		}
	})
}
