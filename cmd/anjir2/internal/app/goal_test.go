package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// goalFixtureRepo creates an empty fixture repository with a .anjir2 directory.
// No ledger file exists until something opens one.
func goalFixtureRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo
}

// goalUserDecision adds one decision answered by the user through the
// ledgerFor handle and returns its id.
func goalUserDecision(t *testing.T, repo, answer string) int64 {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	id, err := l.AddDecision("Q?", answer, "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	return id
}

// goalDecisionArg formats a decision id as "D-n".
func goalDecisionArg(id int64) string {
	return "D-" + strconv.FormatInt(id, 10)
}

// goalRowCount reads the number of goal rows directly from the repository's
// ledger file.
func goalRowCount(t *testing.T, repo string) int {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open raw ledger: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM goals`).Scan(&n); err != nil {
		t.Fatalf("count goals: %v", err)
	}
	return n
}

// TestGoalSetStoresTheGoal: GoalSet returns the set line and stores the goal
// with the parsed decision id, the evidence as given and the normalised
// acceptance text.
func TestGoalSetStoresTheGoal(t *testing.T) {
	repo := goalFixtureRepo(t)
	decision := goalUserDecision(t, repo, "yes")
	a := New(Opts{})

	line, err := a.GoalSet(repo, "ship v2.1", "D-1", "go test ./...", "<3600 s")
	if err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	if want := "goal G-1 is set: ship v2.1"; line != want {
		t.Fatalf("GoalSet line = %q, want %q", line, want)
	}

	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	g, ok, err := l.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want one active goal", g, ok, err)
	}
	if g.Target != "ship v2.1" || g.SetDecision != decision || g.Evidence != "go test ./..." || g.Accept != "< 3600 s" || g.State != "active" {
		t.Fatalf("ActiveGoal = %+v, want target, decision %d, evidence, accept and active state", g, decision)
	}
}

// TestGoalSetRefusalPassedThrough: each refusal of SetGoal reaches the caller
// with the `goal set: ` prefix and stores nothing.
func TestGoalSetRefusalPassedThrough(t *testing.T) {
	repo := goalFixtureRepo(t)
	firstDecision := goalUserDecision(t, repo, "yes")
	secondDecision := goalUserDecision(t, repo, "yes")
	a := New(Opts{})
	if _, err := a.GoalSet(repo, "ship v2", goalDecisionArg(firstDecision), "", ""); err != nil {
		t.Fatalf("first GoalSet: %v", err)
	}
	before := goalRowCount(t, repo)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	firstGoal, ok, err := l.ActiveGoal()
	l.Close()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want the first goal", firstGoal, ok, err)
	}

	fresh := goalDecisionArg(secondDecision)
	cases := []struct {
		name   string
		target string
		ev     string
		accept string
		want   string
	}{
		{"blank target", "   ", "", "", "goal set: goal target is empty"},
		{"bad accept", "new goal", "go test", "3600 s", `goal set: accept "3600 s": an operator is needed (< <= > >= =), for example "< 3600 s"`},
		{"goal already active", "new goal", "", "", `goal set: goal G-1 is already active: "ship v2"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := a.GoalSet(repo, c.target, fresh, c.ev, c.accept)
			if err == nil || err.Error() != c.want {
				t.Fatalf("GoalSet error = %v; want %q", err, c.want)
			}
			if got := goalRowCount(t, repo); got != before {
				t.Errorf("goal rows = %d after refusal; want %d", got, before)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			active, ok, err := l.ActiveGoal()
			l.Close()
			if err != nil || !ok {
				t.Fatalf("ActiveGoal = %+v, %v, %v; want the first goal", active, ok, err)
			}
			if active.ID != firstGoal.ID || active.Target != firstGoal.Target || active.SetDecision != firstGoal.SetDecision || active.State != firstGoal.State {
				t.Errorf("ActiveGoal = %+v; want the first goal %+v unchanged", active, firstGoal)
			}
		})
	}
}

// TestGoalSetBadDecisionID: a bad decision id is refused before the ledger is
// opened, so no ledger file is created.
func TestGoalSetBadDecisionID(t *testing.T) {
	repo := goalFixtureRepo(t)
	a := New(Opts{})
	_, err := a.GoalSet(repo, "t", "x", "", "")
	if err == nil || err.Error() != `goal set: --decision "x" is not a decision id (use D-n)` {
		t.Fatalf("GoalSet error = %v; want the bad decision id refusal", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(err) {
		t.Errorf("a ledger file was created for a bad decision id: %v", err)
	}
}

// goalHeaderTime checks the header line prefix and returns the rest of the
// line after the prefix, so the caller can parse the set time.
func goalHeaderTime(t *testing.T, line, prefix string) string {
	t.Helper()
	if !strings.HasPrefix(line, prefix) {
		t.Fatalf("header = %q; want prefix %q", line, prefix)
	}
	return strings.TrimSuffix(strings.TrimPrefix(line, prefix), ")")
}

// TestGoalShowActiveGoal: GoalShow prints the active goal, its decision and
// its check line, with evidence and without.
func TestGoalShowActiveGoal(t *testing.T) {
	t.Run("with evidence", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		decision := goalUserDecision(t, repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		text, err := a.GoalShow(repo)
		if err != nil {
			t.Fatalf("GoalShow: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		at := goalHeaderTime(t, lines[0], "goal G-1 (active, set ")
		if _, err := time.Parse("2006-01-02 15:04", at); err != nil {
			t.Errorf("set time %q does not parse in 2006-01-02 15:04: %v", at, err)
		}
		want := []string{
			"target: ship v2.1",
			"decision: D-1 by user",
			"question: Q?",
			"answer: yes",
			"evidence: go test ./...",
			"accept: < 3600 s",
			"check: not checked yet",
		}
		if got := lines[1:]; !equalLines(got, want) {
			t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("without evidence", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		decision := goalUserDecision(t, repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "", ""); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		text, err := a.GoalShow(repo)
		if err != nil {
			t.Fatalf("GoalShow: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		at := goalHeaderTime(t, lines[0], "goal G-1 (active, set ")
		if _, err := time.Parse("2006-01-02 15:04", at); err != nil {
			t.Errorf("set time %q does not parse in 2006-01-02 15:04: %v", at, err)
		}
		want := []string{
			"target: ship v2.1",
			"decision: D-1 by user",
			"question: Q?",
			"answer: yes",
			"evidence: none",
			"accept: none",
			"check: unmeasurable: the goal names no evidence command, so the manager judges it",
		}
		if got := lines[1:]; !equalLines(got, want) {
			t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

// equalLines reports whether got and want hold the same lines.
func equalLines(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// TestGoalShowMultiLineIndented: continuation lines of the question, details,
// answer and evidence are indented by two spaces, and the details line sits
// between question and answer only when the decision has details.
func TestGoalShowMultiLineIndented(t *testing.T) {
	repo := goalFixtureRepo(t)
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	id, err := l.AddOpenDecisionWithSpec(ledger.OpenDecisionSpec{
		Question: "Which goal?\nsecond question line",
		Details:  "details one\ndetails two",
	})
	if err != nil {
		l.Close()
		t.Fatalf("AddOpenDecisionWithSpec: %v", err)
	}
	if err := l.AnswerDecision(id, "ship v2\nanswer second line", "user"); err != nil {
		l.Close()
		t.Fatalf("AnswerDecision: %v", err)
	}
	l.Close()

	a := New(Opts{})
	evidence := "go test ./...\nmake vet"
	if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(id), evidence, "< 3600 s"); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	text, err := a.GoalShow(repo)
	if err != nil {
		t.Fatalf("GoalShow: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	goalHeaderTime(t, lines[0], "goal G-1 (active, set ")
	want := []string{
		"target: ship v2.1",
		"decision: D-1 by user",
		"question: Which goal?",
		"  second question line",
		"details: details one",
		"  details two",
		"answer: ship v2",
		"  answer second line",
		"evidence: go test ./...",
		"  make vet",
		"accept: < 3600 s",
		"check: not checked yet",
	}
	if got := lines[1:]; !equalLines(got, want) {
		t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range lines[1:] {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "  second question line") && !strings.HasPrefix(line, "  details two") && !strings.HasPrefix(line, "  answer second line") && !strings.HasPrefix(line, "  make vet") {
			t.Errorf("unexpected indented line %q", line)
		}
	}
}

// TestGoalShowNoGoal: with no ledger file, with a v13 ledger without the goal
// tables, and with a v14 ledger without an active goal, GoalShow says no goal
// is set and creates or migrates nothing.
func TestGoalShowNoGoal(t *testing.T) {
	t.Run("no file", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		a := New(Opts{})
		text, err := a.GoalShow(repo)
		if err != nil || text != "no goal is set" {
			t.Fatalf("GoalShow = %q, %v; want %q and no error", text, err, "no goal is set")
		}
		if _, err := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(err) {
			t.Errorf("a ledger file was created by goal show: %v", err)
		}
	})

	t.Run("v13", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		l.Close()
		path := filepath.Join(repo, ledgerPath)
		raw, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatalf("open raw ledger: %v", err)
		}
		if _, err := raw.Exec("DROP TABLE goals; DROP TABLE goal_checks; PRAGMA user_version=13"); err != nil {
			raw.Close()
			t.Fatalf("drop goal tables: %v", err)
		}
		raw.Close()

		text, err := New(Opts{}).GoalShow(repo)
		if err != nil || text != "no goal is set" {
			t.Fatalf("GoalShow = %q, %v; want %q and no error", text, err, "no goal is set")
		}

		raw, err = sql.Open("sqlite", path)
		if err != nil {
			t.Fatalf("reopen raw ledger: %v", err)
		}
		defer raw.Close()
		var version int
		if err := raw.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
			t.Fatalf("read user_version: %v", err)
		}
		if version != 13 {
			t.Errorf("user_version = %d after goal show; want 13", version)
		}
		var goals int
		if err := raw.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'goals'`).Scan(&goals); err != nil {
			t.Fatalf("read sqlite_master: %v", err)
		}
		if goals != 0 {
			t.Errorf("goals table exists after goal show on a v13 ledger")
		}
	})

	t.Run("no active row", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		l.Close()
		text, err := New(Opts{}).GoalShow(repo)
		if err != nil || text != "no goal is set" {
			t.Fatalf("GoalShow = %q, %v; want %q and no error", text, err, "no goal is set")
		}
	})
}

// TestGoalShowMissingDecision: a set decision deleted from the ledger shows
// the missing decision line and no question, details or answer line.
func TestGoalShowMissingDecision(t *testing.T) {
	repo := goalFixtureRepo(t)
	decision := goalUserDecision(t, repo, "yes")
	a := New(Opts{})
	if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "go test ./...", "<3600 s"); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	raw, err := sql.Open("sqlite", filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open raw ledger: %v", err)
	}
	if _, err := raw.Exec("DELETE FROM decisions WHERE id = ?", decision); err != nil {
		raw.Close()
		t.Fatalf("delete decision: %v", err)
	}
	raw.Close()

	text, err := a.GoalShow(repo)
	if err != nil {
		t.Fatalf("GoalShow: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	goalHeaderTime(t, lines[0], "goal G-1 (active, set ")
	want := []string{
		"target: ship v2.1",
		"decision: D-1 is not in the ledger",
		"evidence: go test ./...",
		"accept: < 3600 s",
		"check: not checked yet",
	}
	if got := lines[1:]; !equalLines(got, want) {
		t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, line := range lines[1:] {
		if strings.HasPrefix(line, "question:") || strings.HasPrefix(line, "details:") || strings.HasPrefix(line, "answer:") {
			t.Errorf("unexpected line %q for a missing decision", line)
		}
	}
}

// TestGoalShowUnreadableLedger: a ledger file that is not a database is an
// error, never "no goal is set", and goal show leaves its bytes unchanged.
func TestGoalShowUnreadableLedger(t *testing.T) {
	repo := goalFixtureRepo(t)
	path := filepath.Join(repo, ledgerPath)
	content := []byte("this is not a sqlite database")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatalf("write ledger: %v", err)
	}
	text, err := New(Opts{}).GoalShow(repo)
	if err == nil {
		t.Fatalf("GoalShow = %q, nil; want an error", text)
	}
	if !strings.HasPrefix(err.Error(), "goal show: ") {
		t.Errorf("error = %q; want prefix %q", err.Error(), "goal show: ")
	}
	if err.Error() == "no goal is set" {
		t.Errorf("error = %q; want an error, never no goal is set", err.Error())
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("ledger bytes changed: %q; want %q", got, content)
	}
}

// TestGoalShowState: the header of goal show prints the computed state, met
// when the latest check says met even beside a ready task, and blocked when a
// stopped task holds the work with no met check.
func TestGoalShowState(t *testing.T) {
	t.Run("met", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		decision := goalUserDecision(t, repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		if _, _, err := l.AddGoalCheck(ledger.GoalCheck{Goal: 1, SHA: "abc123", Result: ledger.GoalNotMet, Value: "99"}); err != nil {
			l.Close()
			t.Fatalf("AddGoalCheck not met: %v", err)
		}
		if _, _, err := l.AddGoalCheck(ledger.GoalCheck{Goal: 1, SHA: "abc123", Result: ledger.GoalMet, Value: "12"}); err != nil {
			l.Close()
			t.Fatalf("AddGoalCheck met: %v", err)
		}
		if _, err := l.NewTask("ready work", "one-shot", "t/ready"); err != nil {
			l.Close()
			t.Fatalf("NewTask: %v", err)
		}
		if err := l.SetStatus("T-1", "ready"); err != nil {
			l.Close()
			t.Fatalf("SetStatus: %v", err)
		}
		l.Close()

		text, err := a.GoalShow(repo)
		if err != nil {
			t.Fatalf("GoalShow: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		at := goalHeaderTime(t, lines[0], "goal G-1 (met, set ")
		if _, err := time.Parse("2006-01-02 15:04", at); err != nil {
			t.Errorf("set time %q does not parse in 2006-01-02 15:04: %v", at, err)
		}
		want := []string{
			"target: ship v2.1",
			"decision: D-1 by user",
			"question: Q?",
			"answer: yes",
			"evidence: go test ./...",
			"accept: < 3600 s",
		}
		if len(lines) < 1+len(want)+1 {
			t.Fatalf("GoalShow output has too few lines:\n%s", text)
		}
		if got := lines[1 : 1+len(want)]; !equalLines(got, want) {
			t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, "check: met: 12 at ") {
			t.Errorf("last line = %q; want a met check line", last)
		}
	})

	t.Run("blocked", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		decision := goalUserDecision(t, repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "go test ./...", "<3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		if _, err := l.NewTask("halted", "one-shot", "t/halted"); err != nil {
			l.Close()
			t.Fatalf("NewTask: %v", err)
		}
		if err := l.SetStatus("T-1", "stopped"); err != nil {
			l.Close()
			t.Fatalf("SetStatus: %v", err)
		}
		l.Close()

		text, err := a.GoalShow(repo)
		if err != nil {
			t.Fatalf("GoalShow: %v", err)
		}
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		at := goalHeaderTime(t, lines[0], "goal G-1 (blocked, set ")
		if _, err := time.Parse("2006-01-02 15:04", at); err != nil {
			t.Errorf("set time %q does not parse in 2006-01-02 15:04: %v", at, err)
		}
		want := []string{
			"target: ship v2.1",
			"decision: D-1 by user",
			"question: Q?",
			"answer: yes",
			"evidence: go test ./...",
			"accept: < 3600 s",
			"check: not checked yet",
		}
		if got := lines[1:]; !equalLines(got, want) {
			t.Errorf("GoalShow below header =\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}
