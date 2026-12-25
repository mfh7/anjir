package ledger

import (
	"fmt"
	"strings"
	"testing"
)

// TestGoalState: the computed state follows the four rules: a met check wins,
// open work is active, a stopped or ready task or an open decision blocks, and
// otherwise the goal is active. Every call leaves the stored state active.
func TestGoalState(t *testing.T) {
	cases := []struct {
		name         string
		evidence     string
		accept       string
		check        string
		tasks        []string
		openDecision bool
		damageTime   bool
		want         string
		wantErr      string
	}{
		{"met with a stopped task", "go test ./...", "< 3600 s", GoalMet, []string{"stopped"}, false, false, GoalMet, ""},
		{"met with a working task", "go test ./...", "< 3600 s", GoalMet, []string{"working"}, false, false, GoalMet, ""},
		{"not met with an open task", "go test ./...", "< 3600 s", GoalNotMet, []string{"open"}, false, false, GoalActive, ""},
		{"not met with a working task", "go test ./...", "< 3600 s", GoalNotMet, []string{"working"}, false, false, GoalActive, ""},
		{"not met with a review task", "go test ./...", "< 3600 s", GoalNotMet, []string{"review"}, false, false, GoalActive, ""},
		{"not met with a stopped task", "go test ./...", "< 3600 s", GoalNotMet, []string{"stopped"}, false, false, GoalBlocked, ""},
		{"not met with a ready task", "go test ./...", "< 3600 s", GoalNotMet, []string{"ready"}, false, false, GoalBlocked, ""},
		{"not met with only an open decision", "go test ./...", "< 3600 s", GoalNotMet, nil, true, false, GoalBlocked, ""},
		{"error check with a stopped task", "go test ./...", "< 3600 s", GoalCheckError, []string{"stopped"}, false, false, GoalBlocked, ""},
		{"damaged check time", "go test ./...", "< 3600 s", GoalMet, nil, false, true, "", "goal state: "},
		{"no check and done and closed tasks", "", "", "", []string{"done", "closed"}, false, false, GoalActive, ""},
		{"no check and nothing at all", "go test ./...", "< 3600 s", "", nil, false, false, GoalActive, ""},
		{"stopped and working tasks", "go test ./...", "< 3600 s", "", []string{"stopped", "working"}, false, false, GoalActive, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := newGoalLedger(t)
			d := addUserDecision(t, l, "yes")
			g, err := l.SetGoal("ship v2.1", d, c.evidence, c.accept)
			if err != nil {
				t.Fatalf("SetGoal: %v", err)
			}
			if c.check != "" {
				check := GoalCheck{Goal: g.ID, SHA: "abc123", Result: c.check, Value: "12"}
				if c.check == GoalCheckError {
					check.Value = ""
					check.Detail = "the command failed"
				}
				if _, _, err := l.AddGoalCheck(check); err != nil {
					t.Fatalf("AddGoalCheck: %v", err)
				}
			}
			for i, status := range c.tasks {
				id, err := l.NewTask(fmt.Sprintf("task %d", i+1), "one-shot", fmt.Sprintf("t/task-%d", i+1))
				if err != nil {
					t.Fatalf("NewTask: %v", err)
				}
				if err := l.SetStatus(id, status); err != nil {
					t.Fatalf("SetStatus %s: %v", status, err)
				}
			}
			if c.openDecision {
				if _, err := l.AddOpenDecision("what now?", ""); err != nil {
					t.Fatalf("AddOpenDecision: %v", err)
				}
			}
			if c.damageTime {
				if _, err := l.db.Exec(`UPDATE goal_checks SET time = 'nope'`); err != nil {
					t.Fatalf("damage check time: %v", err)
				}
			}
			got, err := l.GoalState(g)
			if c.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), c.wantErr) {
					t.Fatalf("GoalState = %q, %v; want an error starting with %q", got, err, c.wantErr)
				}
			} else if err != nil {
				t.Fatalf("GoalState: %v", err)
			} else if got != c.want {
				t.Fatalf("GoalState = %q; want %q", got, c.want)
			}
			after, ok, err := l.ActiveGoal()
			if err != nil || !ok {
				t.Fatalf("ActiveGoal = %+v, %v, %v; want the active goal", after, ok, err)
			}
			if after.State != GoalActive {
				t.Errorf("stored state = %q after GoalState; want %q", after.State, GoalActive)
			}
		})
	}
}
