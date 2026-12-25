package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// goalEndFixtureRepo builds a repository with the active goal G-1 whose target
// is "ship v2.1", backed by the user's decision D-1, and returns it with the
// app and the goal row as it was set.
func goalEndFixtureRepo(t *testing.T) (string, *App, ledger.Goal) {
	t.Helper()
	repo := goalFixtureRepo(t)
	a := New(Opts{})
	decision := goalUserDecision(t, repo, "yes")
	if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(decision), "", ""); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	g, ok, err := l.ActiveGoal()
	if err != nil || !ok {
		t.Fatalf("ActiveGoal = %+v, %v, %v; want goal G-1", g, ok, err)
	}
	return repo, a, g
}

// goalRecordLetter records a lettered question with yes option a and returns
// its id.
func goalRecordLetter(t *testing.T, a *App, repo, question string) int64 {
	t.Helper()
	id, err := a.AddOpenDecisionWithOption(repo, question, "", "a")
	if err != nil {
		t.Fatalf("AddOpenDecisionWithOption: %v", err)
	}
	return id
}

// goalAnswerLetter answers a lettered question with the chosen option letter.
func goalAnswerLetter(t *testing.T, a *App, repo string, id int64, answer, by, option string) {
	t.Helper()
	if err := a.AnswerDecisionWithOption(repo, id, answer, by, option); err != nil {
		t.Fatalf("AnswerDecisionWithOption: %v", err)
	}
}

// goalDoneQuestion is the lettered question of `goal done` for G-1.
const goalDoneQuestion = "goal: done G-1: ship v2.1? (a) yes, (b) no"

// TestGoalEndDoneAndClear: a goal ends as done or cleared on the user's
// lettered yes, the show then says no goal is set, and the ended goal does not
// hold the lock for the next set.
func TestGoalEndDoneAndClear(t *testing.T) {
	repo := goalFixtureRepo(t)
	a := New(Opts{})
	firstDecision := goalUserDecision(t, repo, "yes")
	if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(firstDecision), "", ""); err != nil {
		t.Fatalf("first GoalSet: %v", err)
	}
	doneID := goalRecordLetter(t, a, repo, goalDoneQuestion)
	goalAnswerLetter(t, a, repo, doneID, "a", "user", "a")

	line, err := a.GoalEnd(repo, "done", goalDecisionArg(doneID))
	if err != nil {
		t.Fatalf("GoalEnd done: %v", err)
	}
	if want := "goal G-1 is done: ship v2.1"; line != want {
		t.Fatalf("GoalEnd done line = %q; want %q", line, want)
	}
	text, err := a.GoalShow(repo)
	if err != nil || text != "no goal is set" {
		t.Fatalf("GoalShow after done = %q, %v; want %q and no error", text, err, "no goal is set")
	}

	secondDecision := goalUserDecision(t, repo, "yes")
	setLine, err := a.GoalSet(repo, "ship v2.2", goalDecisionArg(secondDecision), "", "")
	if err != nil {
		t.Fatalf("GoalSet after done: %v", err)
	}
	if want := "goal G-2 is set: ship v2.2"; setLine != want {
		t.Fatalf("second GoalSet line = %q; want %q", setLine, want)
	}
	clearID := goalRecordLetter(t, a, repo, "goal: clear G-2: ship v2.2? (a) yes, (b) no")
	goalAnswerLetter(t, a, repo, clearID, "a", "user", "a")
	line, err = a.GoalEnd(repo, "clear", goalDecisionArg(clearID))
	if err != nil {
		t.Fatalf("GoalEnd clear: %v", err)
	}
	if want := "goal G-2 is cleared: ship v2.2"; line != want {
		t.Fatalf("GoalEnd clear line = %q; want %q", line, want)
	}
	text, err = a.GoalShow(repo)
	if err != nil || text != "no goal is set" {
		t.Fatalf("GoalShow after clear = %q, %v; want %q and no error", text, err, "no goal is set")
	}
}

// TestGoalEndRefusals: every refusal of GoalEnd gives its whole text, and after
// each refusal the active goal keeps its id, target and set_at. The last row
// uses its own repository, since its set decision backs the active goal.
func TestGoalEndRefusals(t *testing.T) {
	t.Run("no active goal", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		goalUserDecision(t, repo, "yes")
		_, err := New(Opts{}).GoalEnd(repo, "done", "D-1")
		if err == nil || err.Error() != "goal done: no goal is set" {
			t.Fatalf("GoalEnd error = %v; want %q", err, "goal done: no goal is set")
		}
	})

	t.Run("reused set decision", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		a := New(Opts{})
		id := goalRecordLetter(t, a, repo, goalDoneQuestion)
		goalAnswerLetter(t, a, repo, id, "a", "user", "a")
		if _, err := a.GoalSet(repo, "ship v2.1", goalDecisionArg(id), "", ""); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		_, err := a.GoalEnd(repo, "done", goalDecisionArg(id))
		if want := "goal done: decision D-1 already backs goal G-1 (set)"; err == nil || err.Error() != want {
			t.Fatalf("GoalEnd error = %v; want %q", err, want)
		}
	})

	const wrongQuestion = `goal done: --decision D-%d is not the goal question of G-1; record it with anjir2 decision add "goal: done G-1: <question with (a) yes and (b) no>" --open --yes-option a`
	const noYesOption = `goal done: --decision D-%d records no yes option; record it with anjir2 decision add "goal: done G-1: <question with (a) yes and (b) no>" --open --yes-option a`
	const choiceNo = `goal done: --decision D-%d is not a yes: the answer chose option b; option a is the yes option`
	const answeredWords = `goal done: --decision D-%d was answered without an option letter; ask again with anjir2 decision add "goal: done G-1: ship v2.1? (a) yes, (b) no" --open --yes-option a`
	cases := []struct {
		name string
		// prepare records the refused decision and returns its argument and
		// the verb of the GoalEnd call. id is the decision id, 0 when the
		// argument is not a valid id.
		prepare func(t *testing.T, a *App, repo string) (decision, verb string, id int64)
		want    string
	}{
		{
			name: "bad verb",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				return "D-1", "met", 1
			},
			want: "goal met: not a goal verb",
		},
		{
			name: "bad decision id",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				return "x", "done", 0
			},
			want: `goal done: --decision "x" is not a decision id (use D-n)`,
		},
		{
			name: "decision does not exist",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				return "D-99", "done", 99
			},
			want: "goal done: --decision D-99 does not exist",
		},
		{
			name: "decision open",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				return goalDecisionArg(id), "done", id
			},
			want: "goal done: --decision D-%d is not answered yet",
		},
		{
			name: "answered by architect",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				goalAnswerLetter(t, a, repo, id, "a", "architect", "a")
				return goalDecisionArg(id), "done", id
			},
			want: "goal done: --decision D-%d was answered by architect; ending a goal needs the user's own answer",
		},
		{
			name: "answered by delegate",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				goalAnswerLetter(t, a, repo, id, "a", "delegate", "a")
				return goalDecisionArg(id), "done", id
			},
			want: "goal done: --decision D-%d was answered by delegate; ending a goal needs the user's own answer",
		},
		{
			name: "wrong question",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalUserDecision(t, repo, "yes")
				return goalDecisionArg(id), "done", id
			},
			want: wrongQuestion,
		},
		{
			name: "done question used for clear",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				goalAnswerLetter(t, a, repo, id, "a", "user", "a")
				return goalDecisionArg(id), "clear", id
			},
			want: `goal clear: --decision D-%d is not the goal question of G-1; record it with anjir2 decision add "goal: clear G-1: <question with (a) yes and (b) no>" --open --yes-option a`,
		},
		{
			name: "clear question used for done",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, "goal: clear G-1: ship v2.1? (a) yes, (b) no")
				goalAnswerLetter(t, a, repo, id, "a", "user", "a")
				return goalDecisionArg(id), "done", id
			},
			want: wrongQuestion,
		},
		{
			name: "wrong goal name",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, "goal: done G-2: ship v2.1? (a) yes, (b) no")
				goalAnswerLetter(t, a, repo, id, "a", "user", "a")
				return goalDecisionArg(id), "done", id
			},
			want: wrongQuestion,
		},
		{
			name: "goal name prefix G-10",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, "goal: done G-10: ship v2.1? (a) yes, (b) no")
				goalAnswerLetter(t, a, repo, id, "a", "user", "a")
				return goalDecisionArg(id), "done", id
			},
			want: wrongQuestion,
		},
		{
			name: "no stored yes option",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id, err := a.AddDecision(repo, goalDoneQuestion, "yes", "user", "")
				if err != nil {
					t.Fatalf("AddDecision: %v", err)
				}
				return goalDecisionArg(id), "done", id
			},
			want: noYesOption,
		},
		{
			name: "choice is the no option",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				goalAnswerLetter(t, a, repo, id, "b", "user", "b")
				return goalDecisionArg(id), "done", id
			},
			want: choiceNo,
		},
		{
			name: "--no-option answer",
			prepare: func(t *testing.T, a *App, repo string) (string, string, int64) {
				id := goalRecordLetter(t, a, repo, goalDoneQuestion)
				if err := a.AnswerDecisionInWords(repo, id, "not sure", "user"); err != nil {
					t.Fatalf("AnswerDecisionInWords: %v", err)
				}
				return goalDecisionArg(id), "done", id
			},
			want: answeredWords,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, a, original := goalEndFixtureRepo(t)
			decision, verb, id := c.prepare(t, a, repo)
			want := c.want
			if strings.Contains(want, "%d") {
				want = fmt.Sprintf(want, id)
			}
			_, err := a.GoalEnd(repo, verb, decision)
			if err == nil || err.Error() != want {
				t.Fatalf("GoalEnd(%q, %q) error = %v; want %q", verb, decision, err, want)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			defer l.Close()
			active, ok, err := l.ActiveGoal()
			if err != nil || !ok {
				t.Fatalf("ActiveGoal after refusal = %+v, %v, %v; want goal G-1 still active", active, ok, err)
			}
			if active.ID != original.ID || !active.SetAt.Equal(original.SetAt) || active.Target != original.Target {
				t.Errorf("ActiveGoal after refusal = %+v; want the original goal %+v", active, original)
			}
		})
	}
}
