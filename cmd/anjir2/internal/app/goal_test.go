package app

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"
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
