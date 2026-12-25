package ledger

import (
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestEndGoalStoresTheEnd(t *testing.T) {
	for _, state := range []string{GoalDone, GoalCleared} {
		t.Run(state, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ledger.db")
			l, err := Open(path)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			d1 := addUserDecision(t, l, "yes")
			g, err := l.SetGoal("ship v2.1", d1, "go test ./...", "< 3600 s")
			if err != nil {
				t.Fatalf("SetGoal: %v", err)
			}
			var setAtBefore, targetBefore, evidenceBefore, acceptBefore string
			var setDecisionBefore int64
			if err := l.db.QueryRow(
				`SELECT set_at, target, set_decision, evidence, accept FROM goals WHERE id = ?`, g.ID,
			).Scan(&setAtBefore, &targetBefore, &setDecisionBefore, &evidenceBefore, &acceptBefore); err != nil {
				t.Fatal(err)
			}

			d2 := addUserDecision(t, l, "yes")
			before := time.Now().UTC()
			if err := l.EndGoal(g.ID, d2, state); err != nil {
				t.Fatalf("EndGoal: %v", err)
			}

			checkEnded := func(t *testing.T, l *Ledger) {
				t.Helper()
				var storedState, endedText, setAt, target, evidence, accept string
				var endDecision, setDecision int64
				if err := l.db.QueryRow(
					`SELECT state, ended_at, end_decision, set_at, target, set_decision, evidence, accept FROM goals WHERE id = ?`, g.ID,
				).Scan(&storedState, &endedText, &endDecision, &setAt, &target, &setDecision, &evidence, &accept); err != nil {
					t.Fatal(err)
				}
				if storedState != state || endDecision != d2 {
					t.Fatalf("stored state %q end_decision %d; want %q %d", storedState, endDecision, state, d2)
				}
				endedAt, err := time.Parse(time.RFC3339Nano, endedText)
				if err != nil {
					t.Fatalf("ended_at %q: %v", endedText, err)
				}
				if endedAt.Before(before.Add(-time.Minute)) || time.Since(endedAt) > time.Minute {
					t.Fatalf("ended_at = %v; want a recent time", endedAt)
				}
				if setAt != setAtBefore || target != targetBefore || setDecision != setDecisionBefore ||
					evidence != evidenceBefore || accept != acceptBefore {
					t.Fatalf("unchanged fields changed: set_at %q target %q set_decision %d evidence %q accept %q", setAt, target, setDecision, evidence, accept)
				}
				if active, ok, err := l.ActiveGoal(); err != nil || ok {
					t.Fatalf("ActiveGoal after EndGoal = %+v, %v, %v; want none", active, ok, err)
				}
			}
			checkEnded(t, l)

			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(path)
			if err != nil {
				t.Fatalf("Open again: %v", err)
			}
			defer reopened.Close()
			checkEnded(t, reopened)

			d3 := addUserDecision(t, reopened, "yes")
			next, err := reopened.SetGoal("ship v2.2", d3, "", "")
			if err != nil {
				t.Fatalf("SetGoal after EndGoal: %v", err)
			}
			if next.ID <= g.ID {
				t.Fatalf("new goal id = %d; want higher than ended goal id %d", next.ID, g.ID)
			}
		})
	}
}

func TestEndGoalRefusals(t *testing.T) {
	l := newGoalLedger(t)
	openDecision, err := l.AddOpenDecisionOption("Q?", "", "")
	if err != nil {
		t.Fatal(err)
	}
	architectDecision, err := l.AddDecision("Q?", "yes", "architect", "")
	if err != nil {
		t.Fatal(err)
	}
	delegateDecision, err := l.AddDecision("Q?", "yes", "delegate", "")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	doneDecision := addUserDecision(t, l, "yes")
	if _, err := l.db.Exec(
		`INSERT INTO goals (set_at, target, set_decision, state, ended_at, end_decision) VALUES (?, 'old done', 0, 'done', ?, ?)`,
		now, now, doneDecision,
	); err != nil {
		t.Fatal(err)
	}
	activeDecision := addUserDecision(t, l, "yes")
	active, err := l.SetGoal("current goal", activeDecision, "", "")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	clearedDecision := addUserDecision(t, l, "yes")
	if _, err := l.db.Exec(
		`INSERT INTO goals (set_at, target, set_decision, state, ended_at, end_decision) VALUES (?, 'old cleared', 0, 'cleared', ?, ?)`,
		now, now, clearedDecision,
	); err != nil {
		t.Fatal(err)
	}
	freshDecision := addUserDecision(t, l, "yes")

	var doneGoalID, clearedGoalID int64
	if err := l.db.QueryRow(`SELECT id FROM goals WHERE state = 'done'`).Scan(&doneGoalID); err != nil {
		t.Fatal(err)
	}
	if err := l.db.QueryRow(`SELECT id FROM goals WHERE state = 'cleared'`).Scan(&clearedGoalID); err != nil {
		t.Fatal(err)
	}
	before := goalCount(t, l)
	var activeSetAt string
	var activeSetDecision, activeEndDecision int64
	var activeState string
	if err := l.db.QueryRow(
		`SELECT set_at, set_decision, state, end_decision FROM goals WHERE id = ?`, active.ID,
	).Scan(&activeSetAt, &activeSetDecision, &activeState, &activeEndDecision); err != nil {
		t.Fatal(err)
	}
	type endedRow struct {
		state, endedAt string
		endDecision    int64
	}
	readEnded := func(t *testing.T, id int64) endedRow {
		t.Helper()
		var r endedRow
		if err := l.db.QueryRow(
			`SELECT state, ended_at, end_decision FROM goals WHERE id = ?`, id,
		).Scan(&r.state, &r.endedAt, &r.endDecision); err != nil {
			t.Fatal(err)
		}
		return r
	}
	doneBefore := readEnded(t, doneGoalID)
	clearedBefore := readEnded(t, clearedGoalID)

	decText := func(id int64) string { return "D-" + strconv.FormatInt(id, 10) }
	cases := []struct {
		name  string
		id    int64
		dec   int64
		state string
		want  string
	}{
		{"end state empty", active.ID, freshDecision, "", `goal end state "" is not done or cleared`},
		{"end state active", active.ID, freshDecision, GoalActive, `goal end state "active" is not done or cleared`},
		{"end state met", active.ID, freshDecision, "met", `goal end state "met" is not done or cleared`},
		{"goal does not exist", 999, freshDecision, GoalDone, "goal G-999 does not exist"},
		{"goal already done", doneGoalID, freshDecision, GoalDone, "goal " + GoalName(doneGoalID) + " is already done"},
		{"goal already cleared", clearedGoalID, freshDecision, GoalCleared, "goal " + GoalName(clearedGoalID) + " is already cleared"},
		{"decision does not exist", active.ID, 999, GoalDone, "decision D-999 does not exist"},
		{"decision open", active.ID, openDecision, GoalDone, "decision " + decText(openDecision) + " is not answered yet"},
		{"decision by architect", active.ID, architectDecision, GoalDone, "decision " + decText(architectDecision) + " was answered by architect; a goal must come from the user"},
		{"decision by delegate", active.ID, delegateDecision, GoalDone, "decision " + decText(delegateDecision) + " was answered by delegate; a goal must come from the user"},
		{"decision already set", active.ID, activeDecision, GoalDone, "decision " + decText(activeDecision) + " already backs goal " + GoalName(active.ID) + " (set)"},
		{"decision already done", active.ID, doneDecision, GoalDone, "decision " + decText(doneDecision) + " already backs goal " + GoalName(doneGoalID) + " (done)"},
		{"decision already cleared", active.ID, clearedDecision, GoalDone, "decision " + decText(clearedDecision) + " already backs goal " + GoalName(clearedGoalID) + " (cleared)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := l.EndGoal(c.id, c.dec, c.state)
			if err == nil || err.Error() != c.want {
				t.Fatalf("EndGoal error = %v; want %q", err, c.want)
			}
			if got := goalCount(t, l); got != before {
				t.Fatalf("goal rows = %d after refusal; want %d", got, before)
			}
			var setAt, state string
			var setDecision, endDecision int64
			if err := l.db.QueryRow(
				`SELECT set_at, set_decision, state, end_decision FROM goals WHERE id = ?`, active.ID,
			).Scan(&setAt, &setDecision, &state, &endDecision); err != nil {
				t.Fatal(err)
			}
			if setAt != activeSetAt || setDecision != activeSetDecision || state != activeState || endDecision != activeEndDecision {
				t.Fatalf("active goal changed: set_at %q set_decision %d state %q end_decision %d; want %q %d %q %d",
					setAt, setDecision, state, endDecision, activeSetAt, activeSetDecision, activeState, activeEndDecision)
			}
			if got, ok, err := l.ActiveGoal(); err != nil || !ok || got.ID != active.ID {
				t.Fatalf("ActiveGoal = %+v, %v, %v; want goal %d", got, ok, err, active.ID)
			}
			if got := readEnded(t, doneGoalID); got != doneBefore {
				t.Fatalf("done row changed: %+v; want %+v", got, doneBefore)
			}
			if got := readEnded(t, clearedGoalID); got != clearedBefore {
				t.Fatalf("cleared row changed: %+v; want %+v", got, clearedBefore)
			}
		})
	}
}

func TestEndGoalConcurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer first.Close()
	dSet := addUserDecision(t, first, "yes")
	g, err := first.SetGoal("ship v2.1", dSet, "", "")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	d1 := addUserDecision(t, first, "yes")
	d2 := addUserDecision(t, first, "yes")
	second, err := Open(path)
	if err != nil {
		t.Fatalf("Open second: %v", err)
	}
	defer second.Close()

	start := make(chan struct{})
	errs := make([]error, 2)
	states := []string{GoalDone, GoalCleared}
	decs := []int64{d1, d2}
	var wg sync.WaitGroup
	for i, h := range []*Ledger{first, second} {
		wg.Add(1)
		go func(i int, l *Ledger) {
			defer wg.Done()
			<-start
			errs[i] = l.EndGoal(g.ID, decs[i], states[i])
		}(i, h)
	}
	close(start)
	wg.Wait()

	winner := -1
	var refused error
	for i := range errs {
		if errs[i] == nil {
			winner = i
			continue
		}
		refused = errs[i]
	}
	if winner < 0 {
		t.Fatalf("both EndGoal calls failed: %v, %v", errs[0], errs[1])
	}
	for i := range errs {
		if i != winner && errs[i] == nil {
			t.Fatalf("both EndGoal calls succeeded")
		}
	}
	wantRefusal := "goal " + GoalName(g.ID) + " is already " + states[winner]
	if refused == nil || refused.Error() != wantRefusal {
		t.Fatalf("refusal = %v; want %q", refused, wantRefusal)
	}
	var state string
	var endDecision int64
	if err := first.db.QueryRow(
		`SELECT state, end_decision FROM goals WHERE id = ?`, g.ID,
	).Scan(&state, &endDecision); err != nil {
		t.Fatal(err)
	}
	if state != states[winner] || endDecision != decs[winner] {
		t.Fatalf("stored state %q end_decision %d; want %q %d", state, endDecision, states[winner], decs[winner])
	}
	loserDecision := decs[1-winner]
	var used int
	if err := first.db.QueryRow(
		`SELECT COUNT(*) FROM goals WHERE set_decision = ? OR end_decision = ?`, loserDecision, loserDecision,
	).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if used != 0 {
		t.Fatalf("loser decision D-%d backs %d goal rows; want 0", loserDecision, used)
	}
}

func TestEndGoalFailsReadOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	writable, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	d1 := addUserDecision(t, writable, "yes")
	g, err := writable.SetGoal("ship v2.1", d1, "", "")
	if err != nil {
		t.Fatalf("SetGoal: %v", err)
	}
	d2 := addUserDecision(t, writable, "yes")
	if err := writable.Close(); err != nil {
		t.Fatal(err)
	}

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	defer ro.Close()
	if err := ro.EndGoal(g.ID, d2, GoalDone); err == nil {
		t.Fatal("EndGoal through a read-only ledger: no error")
	}

	again, err := Open(path)
	if err != nil {
		t.Fatalf("Open again: %v", err)
	}
	defer again.Close()
	active, ok, err := again.ActiveGoal()
	if err != nil || !ok || active.ID != g.ID || active.State != GoalActive || active.EndDecision != 0 {
		t.Fatalf("ActiveGoal after read-only end = %+v, %v, %v; want goal %d still active", active, ok, err, g.ID)
	}
	var endDecision int64
	if err := again.db.QueryRow(`SELECT end_decision FROM goals WHERE id = ?`, g.ID).Scan(&endDecision); err != nil {
		t.Fatal(err)
	}
	if endDecision != 0 {
		t.Fatalf("end_decision = %d after read-only end; want 0", endDecision)
	}
}
