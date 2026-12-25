package ledger

import (
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// newGoalLedger opens a fresh ledger, migrated to the latest schema.
func newGoalLedger(t *testing.T) *Ledger {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// addUserDecision records a decision answered by the user and returns its id.
func addUserDecision(t *testing.T, l *Ledger, answer string) int64 {
	t.Helper()
	id, err := l.AddDecision("Q?", answer, "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	return id
}

// goalCount returns the number of goal rows in the ledger.
func goalCount(t *testing.T, l *Ledger) int {
	t.Helper()
	var n int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM goals`).Scan(&n); err != nil {
		t.Fatalf("count goals: %v", err)
	}
	return n
}

func TestSetGoalStoresAndReadsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	d1 := addUserDecision(t, l, "yes")

	got, err := l.SetGoal("ship v2.1", d1, "go test ./...", " < 3600 s ")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	if got.ID < 1 || got.State != GoalActive || got.Target != "ship v2.1" || got.SetDecision != d1 ||
		got.Evidence != "go test ./..." || got.Accept != "< 3600 s" || !got.EndedAt.IsZero() || got.EndDecision != 0 {
		t.Fatalf("SetGoal returned %+v", got)
	}
	if got.SetAt.IsZero() || time.Since(got.SetAt) > time.Minute {
		t.Fatalf("SetAt = %v; want a recent time", got.SetAt)
	}

	active, ok, err := l.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want a row", active, ok, err)
	}
	if active.ID != got.ID || active.State != got.State || active.Target != got.Target ||
		active.SetDecision != got.SetDecision || active.Evidence != got.Evidence ||
		active.Accept != got.Accept || !active.SetAt.Equal(got.SetAt) {
		t.Fatalf("ActiveGoal = %+v; SetGoal returned %+v", active, got)
	}

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	defer reopened.Close()
	again, ok, err := reopened.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal after reopen = %+v, %v, %v", again, ok, err)
	}
	if again.ID != got.ID || again.Target != got.Target || again.Accept != got.Accept || !again.SetAt.Equal(got.SetAt) {
		t.Fatalf("ActiveGoal after reopen = %+v; want %+v", again, got)
	}
}

func TestSetGoalRefusals(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer l.Close()
	architectDecision, err := l.AddDecision("Q?", "yes", "architect", "")
	if err != nil {
		t.Fatal(err)
	}
	delegateDecision, err := l.AddDecision("Q?", "yes", "delegate", "")
	if err != nil {
		t.Fatal(err)
	}
	openDecision, err := l.AddOpenDecisionOption("Q?", "", "")
	if err != nil {
		t.Fatal(err)
	}
	firstDecision := addUserDecision(t, l, "yes")
	first, err := l.SetGoal("first goal", firstDecision, "", "")
	if err != nil {
		t.Fatalf("first SetGoal: %v", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	// The done and cleared rows use end decisions of their own, so probing
	// set, done and cleared hits a separate role each time.
	doneDecision := addUserDecision(t, l, "yes")
	if _, err := l.db.Exec(
		`INSERT INTO goals (set_at, target, set_decision, state, ended_at, end_decision) VALUES (?, 'old done', 0, 'done', ?, ?)`,
		now, now, doneDecision,
	); err != nil {
		t.Fatal(err)
	}
	clearedDecision := addUserDecision(t, l, "yes")
	if _, err := l.db.Exec(
		`INSERT INTO goals (set_at, target, set_decision, state, ended_at, end_decision) VALUES (?, 'old cleared', 0, 'cleared', ?, ?)`,
		now, now, clearedDecision,
	); err != nil {
		t.Fatal(err)
	}
	freshDecision := addUserDecision(t, l, "yes")
	badAcceptDecision := addUserDecision(t, l, "yes")

	var doneGoalID, clearedGoalID int64
	if err := l.db.QueryRow(`SELECT id FROM goals WHERE state = 'done'`).Scan(&doneGoalID); err != nil {
		t.Fatal(err)
	}
	if err := l.db.QueryRow(`SELECT id FROM goals WHERE state = 'cleared'`).Scan(&clearedGoalID); err != nil {
		t.Fatal(err)
	}
	before := goalCount(t, l)

	activeText := `goal ` + GoalName(first.ID) + ` is already active: "first goal"`
	cases := []struct {
		name   string
		target string
		dec    int64
		ev     string
		accept string
		want   string
	}{
		{"blank target", "   ", freshDecision, "", "", "goal target is empty"},
		{"target line break LF", "one\ntwo", freshDecision, "", "", "goal target must be a single line"},
		{"target line break CR", "one\rtwo", freshDecision, "", "", "goal target must be a single line"},
		{"target over limit", strings.Repeat("x", 501), freshDecision, "", "", "goal target is 501 characters; the limit is 500"},
		{"evidence over limit", "new goal", freshDecision, strings.Repeat("x", 1001), "< 1", "goal evidence is 1001 characters; the limit is 1000"},
		{"evidence without accept", "new goal", freshDecision, "go test", "", "goal evidence needs an acceptance"},
		{"accept without evidence", "new goal", freshDecision, "", "< 3600 s", "goal acceptance needs an evidence command"},
		{"bad accept", "new goal", badAcceptDecision, "go test", "3600 s", `accept "3600 s": an operator is needed (< <= > >= =), for example "< 3600 s"`},
		{"decision does not exist", "new goal", 999, "", "", "decision D-999 does not exist"},
		{"decision open", "new goal", openDecision, "", "", "decision D-" + strconv.FormatInt(int64(openDecision), 10) + " is not answered yet"},
		{"decision by architect", "new goal", architectDecision, "", "", "decision D-" + strconv.FormatInt(int64(architectDecision), 10) + " was answered by architect; a goal must come from the user"},
		{"decision by delegate", "new goal", delegateDecision, "", "", "decision D-" + strconv.FormatInt(int64(delegateDecision), 10) + " was answered by delegate; a goal must come from the user"},
		{"decision already set", "new goal", firstDecision, "", "", "decision D-" + strconv.FormatInt(int64(firstDecision), 10) + " already backs goal " + GoalName(first.ID) + " (set)"},
		{"decision already done", "new goal", doneDecision, "", "", "decision D-" + strconv.FormatInt(int64(doneDecision), 10) + " already backs goal " + GoalName(doneGoalID) + " (done)"},
		{"decision already cleared", "new goal", clearedDecision, "", "", "decision D-" + strconv.FormatInt(int64(clearedDecision), 10) + " already backs goal " + GoalName(clearedGoalID) + " (cleared)"},
		{"goal already active", "new goal", freshDecision, "", "", activeText},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := l.SetGoal(c.target, c.dec, c.ev, c.accept)
			if err == nil || err.Error() != c.want {
				t.Fatalf("SetGoal error = %v; want %q", err, c.want)
			}
			if got := goalCount(t, l); got != before {
				t.Fatalf("goal rows = %d after refusal; want %d", got, before)
			}
			active, ok, err := l.ActiveGoal()
			if err != nil || !ok || active.ID != first.ID {
				t.Fatalf("ActiveGoal = %+v, %v, %v; want the first goal", active, ok, err)
			}
		})
	}
}

func TestGoalTextLimits(t *testing.T) {
	cases := []struct {
		name   string
		target string
		ev     string
		accept string
		want   string
	}{
		{"target at 500", strings.Repeat("é", 500), "", "", ""},
		{"target at 501", strings.Repeat("é", 501), "", "", "goal target is 501 characters; the limit is 500"},
		{"evidence at 1000", "goal", strings.Repeat("é", 1000), "< 1 s", ""},
		{"evidence at 1001", "goal", strings.Repeat("é", 1001), "< 1 s", "goal evidence is 1001 characters; the limit is 1000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newGoalLedger(t)
			d := addUserDecision(t, l, "yes")
			g, err := l.SetGoal(c.target, d, c.ev, c.accept)
			if c.want == "" {
				if err != nil {
					t.Fatalf("SetGoal at the limit: %v", err)
				}
				if len([]rune(g.Target)) != len([]rune(c.target)) {
					t.Fatalf("stored target has %d runes; want %d", len([]rune(g.Target)), len([]rune(c.target)))
				}
				return
			}
			if err == nil || err.Error() != c.want {
				t.Fatalf("SetGoal error = %v; want %q", err, c.want)
			}
			if got := goalCount(t, l); got != 0 {
				t.Fatalf("goal rows = %d after refusal; want 0", got)
			}
		})
	}
}

func TestSetGoalConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer first.Close()
	d1 := addUserDecision(t, first, "yes")
	d2 := addUserDecision(t, first, "yes")
	second, err := Open(path)
	if err != nil {
		t.Fatalf("Open second: %v", err)
	}
	defer second.Close()

	start := make(chan struct{})
	results := make([]Goal, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, h := range []*Ledger{first, second} {
		wg.Add(1)
		go func(i int, l *Ledger, d int64, target string) {
			defer wg.Done()
			<-start
			results[i], errs[i] = l.SetGoal(target, d, "", "")
		}(i, h, []int64{d1, d2}[i], []string{"goal one", "goal two"}[i])
	}
	close(start)
	wg.Wait()

	winners := 0
	winnerID := int64(0)
	var refused error
	for i := range results {
		if errs[i] == nil {
			winners++
			winnerID = results[i].ID
			continue
		}
		refused = errs[i]
	}
	if winners != 1 {
		t.Fatalf("successes = %d; want 1", winners)
	}
	if refused == nil || !strings.Contains(refused.Error(), "is already active") {
		t.Fatalf("refusal = %v; want the already active text", refused)
	}
	active, ok, err := first.ActiveGoal()
	if err != nil || !ok || active.ID != winnerID {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want the winner %d", active, ok, err, winnerID)
	}
	if got := goalCount(t, first); got != 1 {
		t.Fatalf("goal rows = %d; want 1", got)
	}
}

func TestSetGoalAfterEndedGoal(t *testing.T) {
	l := newGoalLedger(t)
	d1 := addUserDecision(t, l, "yes")
	first, err := l.SetGoal("first goal", d1, "", "")
	if err != nil {
		t.Fatalf("first SetGoal: %v", err)
	}
	endedAt := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := l.db.Exec(
		`UPDATE goals SET state = 'done', ended_at = ?, end_decision = ? WHERE id = ?`,
		endedAt, d1, first.ID,
	); err != nil {
		t.Fatal(err)
	}
	var state, storedEnded string
	var endDecision int64
	if err := l.db.QueryRow(
		`SELECT state, ended_at, end_decision FROM goals WHERE id = ?`, first.ID,
	).Scan(&state, &storedEnded, &endDecision); err != nil {
		t.Fatal(err)
	}

	d3 := addUserDecision(t, l, "yes")
	got, err := l.SetGoal("second goal", d3, "", "")
	if err != nil {
		t.Fatalf("SetGoal after ended goal: %v", err)
	}
	if got.ID <= first.ID {
		t.Fatalf("new goal id = %d; want higher than %d", got.ID, first.ID)
	}
	if got.Accept != "" {
		t.Fatalf("new goal Accept = %q; want empty", got.Accept)
	}
	active, ok, err := l.ActiveGoal()
	if err != nil || !ok || active.ID != got.ID || active.Target != "second goal" {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want the new goal", active, ok, err)
	}
	var afterState, afterEnded string
	var afterEndDecision int64
	if err := l.db.QueryRow(
		`SELECT state, ended_at, end_decision FROM goals WHERE id = ?`, first.ID,
	).Scan(&afterState, &afterEnded, &afterEndDecision); err != nil {
		t.Fatal(err)
	}
	if afterState != state || afterEnded != storedEnded || afterEndDecision != endDecision {
		t.Fatalf("ended row changed: state %q ended_at %q end_decision %d; want %q %q %d",
			afterState, afterEnded, afterEndDecision, state, storedEnded, endDecision)
	}
}

func TestSetGoalFailsReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	writable, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	d1 := addUserDecision(t, writable, "yes")
	if err := writable.Close(); err != nil {
		t.Fatal(err)
	}

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	if _, err := ro.SetGoal("ship", d1, "", ""); err == nil {
		t.Fatal("SetGoal through a read-only ledger: no error")
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	defer again.Close()
	if g, ok, err := again.ActiveGoal(); err != nil || ok {
		t.Fatalf("ActiveGoal after read-only write = %+v, %v, %v; want none", g, ok, err)
	}
}
