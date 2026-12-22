package app

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// briefRoundsRequest is a request that runs a brief round with a reviewer
// lane: the counting tests call checkBriefRounds and briefLane with it.
func briefRoundsRequest(title string) flow.Request {
	return flow.Request{Title: title, Prompt: "work", BriefOnly: true, BriefReviewer: flow.Lane{Harness: "claude", Model: "m1"}}
}

// blockingBrief records a task titled title, stopped with the given blocking
// reason.
func blockingBrief(t *testing.T, l *ledger.Ledger, title, reason string) string {
	t.Helper()
	id, err := l.NewTask(title, flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "verdict", "brief: blocking: "+reason); err != nil {
		t.Fatal(err)
	}
	return id
}

// roundsRefusal is the exact refusal of a new brief round for title with the
// listed blocked tasks, oldest first, and the total count.
func roundsRefusal(title string, count int, ids ...string) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, id+": no timeout named")
	}
	q := briefRoundsQuestion(title)
	return fmt.Sprintf(`run: %d blocked brief rounds on this goal: %s; another round needs a yes: record it with anjir2 decision add "<question>" --open --yes-option a, where the question is: %s; then run again with --rounds-ok D-n`, count, strings.Join(parts, "; "), q)
}

// TestBriefRoundsRefused: one block passes; two refuse with the exact text;
// closed tasks count; T-9 and T-10 come in number order; six blocks give the
// count 6 and list the last 5; the refusal reaches through briefLane too.
func TestBriefRoundsRefused(t *testing.T) {
	ctx := context.Background()

	t.Run("one block passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		blockingBrief(t, e.l, "Goal", "no timeout named")
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err != nil {
			t.Fatalf("checkBriefRounds: %v", err)
		}
	})

	t.Run("two blocks refuse with the exact text", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		first := stoppedBrief(t, e.l, "Goal")
		second := stoppedBrief(t, e.l, "Goal")
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err == nil || err.Error() != roundsRefusal("Goal", 2, first, second) {
			t.Fatalf("checkBriefRounds = %v, want %q", err, roundsRefusal("Goal", 2, first, second))
		}
	})

	t.Run("briefLane refuses with the exact text", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		first := stoppedBrief(t, e.l, "Goal")
		second := stoppedBrief(t, e.l, "Goal")
		for _, id := range []string{first, second} {
			if err := e.l.SetStatus(id, "closed"); err != nil {
				t.Fatal(err)
			}
		}
		req := briefRoundsRequest("Goal")
		if _, err := e.a.briefLane(ctx, e.l, e.p, req); err == nil || err.Error() != roundsRefusal("Goal", 2, first, second) {
			t.Fatalf("briefLane = %v, want %q", err, roundsRefusal("Goal", 2, first, second))
		}
	})

	t.Run("T-9 and T-10 come in number order", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		// Create the tasks so that their ids are T-9 and T-10: the text
		// order puts T-10 first, the number order T-9 first.
		var ids []string
		for i := 1; i <= 10; i++ {
			id, err := e.l.NewTask("filler", flow.TierOneShot, "")
			if err != nil {
				t.Fatal(err)
			}
			if i >= 9 {
				if err := e.l.SetStatus(id, "stopped"); err != nil {
					t.Fatal(err)
				}
				if err := e.l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
					t.Fatal(err)
				}
				if err := e.l.AddEvent(id, "supersedes", "T-9"); err != nil && id == "T-10" {
					t.Fatal(err)
				}
				ids = append(ids, id)
			}
		}
		if len(ids) != 2 || ids[0] != "T-9" || ids[1] != "T-10" {
			t.Fatalf("ids = %v, want T-9 and T-10", ids)
		}
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("")); err != nil {
			t.Fatalf("checkBriefRounds with no title: %v", err)
		}
		req := briefRoundsRequest("Goal")
		req.Supersedes = "T-10"
		if err := e.a.checkBriefRounds(e.l, req); err == nil || err.Error() != roundsRefusal("Goal", 2, "T-9", "T-10") {
			t.Fatalf("checkBriefRounds = %v, want %q", err, roundsRefusal("Goal", 2, "T-9", "T-10"))
		}
	})

	t.Run("six blocks give the count 6 and list the last 5", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		var ids []string
		for i := 0; i < 6; i++ {
			ids = append(ids, stoppedBrief(t, e.l, "Goal"))
		}
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err == nil || err.Error() != roundsRefusal("Goal", 6, ids[1:]...) {
			t.Fatalf("checkBriefRounds = %v, want %q", err, roundsRefusal("Goal", 6, ids[1:]...))
		}
	})

	t.Run("two blocked tasks with the newer one claimed are refused", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		first := stoppedBrief(t, e.l, "Goal")
		second := stoppedBrief(t, e.l, "Goal")
		// The first block is answered, the second claimed by a live
		// --brief-fixed run, so checkBriefRepeat passes and the count refuses.
		if err := e.l.AddEvent(second, "verdict", "brief: gaps of "+first+" answered"); err != nil {
			t.Fatal(err)
		}
		if won, err := e.l.Claim(flow.BriefFixedKey(second), "T-99", time.Hour); err != nil || !won {
			t.Fatalf("Claim = %v, %v", won, err)
		}
		req := briefRoundsRequest("Goal")
		if _, err := e.a.briefLane(ctx, e.l, e.p, req); err == nil || err.Error() != roundsRefusal("Goal", 2, first, second) {
			t.Fatalf("briefLane = %v, want %q", err, roundsRefusal("Goal", 2, first, second))
		}
	})
}

// TestBriefRoundsGoal: the goal is the title plus the supersedes chain; a
// done task of the title resets the count; another title does not count.
func TestBriefRoundsGoal(t *testing.T) {
	t.Run("a chain with changed titles counts", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		first := stoppedBrief(t, e.l, "First")
		second := stoppedBrief(t, e.l, "Second")
		if err := e.l.AddEvent(second, "supersedes", first); err != nil {
			t.Fatal(err)
		}
		req := briefRoundsRequest("Third")
		req.Supersedes = second
		if err := e.a.checkBriefRounds(e.l, req); err == nil || err.Error() != roundsRefusal("Third", 2, first, second) {
			t.Fatalf("checkBriefRounds = %v, want %q", err, roundsRefusal("Third", 2, first, second))
		}
	})

	t.Run("a cycle ends", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		first := stoppedBrief(t, e.l, "First")
		second := stoppedBrief(t, e.l, "Second")
		if err := e.l.AddEvent(first, "supersedes", second); err != nil {
			t.Fatal(err)
		}
		if err := e.l.AddEvent(second, "supersedes", first); err != nil {
			t.Fatal(err)
		}
		req := briefRoundsRequest("Third")
		req.Supersedes = first
		if err := e.a.checkBriefRounds(e.l, req); err == nil || err.Error() != roundsRefusal("Third", 2, first, second) {
			t.Fatalf("checkBriefRounds = %v, want %q", err, roundsRefusal("Third", 2, first, second))
		}
	})

	t.Run("a done task of the title resets the count", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Goal")
		stoppedBrief(t, e.l, "Goal")
		done, err := e.l.NewTask("Goal", flow.TierOneShot, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetStatus(done, "done"); err != nil {
			t.Fatal(err)
		}
		stoppedBrief(t, e.l, "Goal")
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err != nil {
			t.Fatalf("checkBriefRounds after the done task: %v", err)
		}
	})

	t.Run("T-9 done and T-10 blocked count nothing", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		var ids []string
		for i := 1; i <= 10; i++ {
			id, err := e.l.NewTask("Goal", flow.TierOneShot, "")
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		if err := e.l.SetStatus(ids[8], "done"); err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetStatus(ids[9], "stopped"); err != nil {
			t.Fatal(err)
		}
		if err := e.l.AddEvent(ids[9], "verdict", "brief: blocking: no timeout named"); err != nil {
			t.Fatal(err)
		}
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err != nil {
			t.Fatalf("checkBriefRounds with T-9 done and T-10 blocked: %v", err)
		}
	})

	t.Run("another title does not count", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Other")
		stoppedBrief(t, e.l, "Other")
		if err := e.a.checkBriefRounds(e.l, briefRoundsRequest("Goal")); err != nil {
			t.Fatalf("checkBriefRounds: %v", err)
		}
	})
}

// TestBriefRoundsExempt: a --brief-fixed run, a run with no reviewer lane, and
// a full run whose brief passed store no count; a brief-only run with a stored
// pass is still counted.
func TestBriefRoundsExempt(t *testing.T) {
	t.Run("--brief-fixed", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Goal")
		stoppedBrief(t, e.l, "Goal")
		req := briefRoundsRequest("Goal")
		req.BriefFixed = "T-1"
		if err := e.a.checkBriefRounds(e.l, req); err != nil {
			t.Fatalf("checkBriefRounds with --brief-fixed: %v", err)
		}
	})

	t.Run("no reviewer lane", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Goal")
		stoppedBrief(t, e.l, "Goal")
		req := briefRoundsRequest("Goal")
		req.BriefReviewer = flow.Lane{}
		if err := e.a.checkBriefRounds(e.l, req); err != nil {
			t.Fatalf("checkBriefRounds with no reviewer: %v", err)
		}
	})

	t.Run("a full run with a stored pass", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Goal")
		stoppedBrief(t, e.l, "Goal")
		req := briefRoundsRequest("Goal")
		req.BriefOnly = false
		if err := e.l.SetSetting(flow.BriefPassedKey(req.Prompt, req.Scope), "T-1"); err != nil {
			t.Fatal(err)
		}
		if err := e.a.checkBriefRounds(e.l, req); err != nil {
			t.Fatalf("checkBriefRounds with a stored pass: %v", err)
		}
	})

	t.Run("a brief-only run with a stored pass is still counted", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "Goal")
		stoppedBrief(t, e.l, "Goal")
		req := briefRoundsRequest("Goal")
		req.BriefOnly = true
		if err := e.l.SetSetting(flow.BriefPassedKey(req.Prompt, req.Scope), "T-1"); err != nil {
			t.Fatal(err)
		}
		if err := e.a.checkBriefRounds(e.l, req); err == nil || !strings.Contains(err.Error(), "2 blocked brief rounds on this goal") {
			t.Fatalf("checkBriefRounds = %v, want the refusal", err)
		}
	})
}

// TestBriefRoundsReadError: a failed ledger read during the count refuses the
// run with that error.
func TestBriefRoundsReadError(t *testing.T) {
	for _, tc := range []struct {
		name      string
		table     string
		seed      bool
		briefOnly bool
		wantIn    string
	}{
		{"settings", "settings", false, false, "get setting"},
		{"tasks", "tasks", false, true, "query tasks"},
		{"events", "events", true, true, "query events"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ledger.db")
			l, err := ledger.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if tc.seed {
				stoppedBrief(t, l, "Goal")
			}
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("DROP TABLE " + tc.table); err != nil {
				db.Close()
				t.Fatalf("DROP TABLE %s: %v", tc.table, err)
			}
			db.Close()
			a := New(Opts{})
			req := briefRoundsRequest("Goal")
			req.BriefOnly = tc.briefOnly
			err = a.checkBriefRounds(l, req)
			if err == nil || !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("checkBriefRounds = %v, want an error with %q", err, tc.wantIn)
			}
		})
	}
}

// TestCheckRoundsOK: the brief rounds question's lettered answer passes only
// with option a as its stored yes option, answered by the user or a delegate,
// of this title, and unused.
func TestCheckRoundsOK(t *testing.T) {
	const title = "Goal"
	question := briefRoundsQuestion(title)
	shared80 := strings.Repeat("a", 80)
	tests := []struct {
		name    string
		title   string
		setup   func(t *testing.T, l *ledger.Ledger) string
		want    int64
		wantErr string
	}{
		{
			name:  "a blank flag is no answer",
			setup: func(*testing.T, *ledger.Ledger) string { return "" },
			want:  0,
		},
		{
			name: "choice a passes",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "a", "user", "a")
				return "D-1"
			},
			want: 1,
		},
		{
			name: "a delegate's a passes",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "a", "delegate", "a")
				return "D-1"
			},
			want: 1,
		},
		{
			name: "choice b is refused",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "b", "user", "b")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not a yes: the answer chose option b; option a is the yes option",
		},
		{
			name: "the word ya with choice b is refused",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "ya", "user", "b")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not a yes: the answer chose option b; option a is the yes option",
		},
		{
			name: "no stored yes option",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddDecision(question, "yes", "user", ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: `run: --rounds-ok D-1 stores no yes option; ask again with anjir2 decision add "<question>" --open --yes-option a`,
		},
		{
			name: "open",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				if _, err := l.AddOpenDecisionOption(question, "", "a"); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not answered yet",
		},
		{
			name: "answered by the architect",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "a", "architect", "a")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 was answered by architect; another brief round needs the user's or a delegate's answer",
		},
		{
			name: "another question",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, briefRoundsQuestion("Other"), "a", "user", "a")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not the brief rounds question of this run",
		},
		{
			name: "unknown id",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "a", "user", "a")
				return "D-9"
			},
			wantErr: "run: --rounds-ok D-9 does not exist",
		},
		{
			name: "used",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, question, "a", "user", "a")
				if err := l.SetSetting(roundsOKKey(1), "T-3"); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is already used by T-3; every brief round needs its own answer",
		},
		{
			name: "yes option b answered b",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				id, err := l.AddOpenDecisionOption(question, "", "b")
				if err != nil {
					t.Fatal(err)
				}
				if err := l.AnswerDecisionOption(id, "b", "user", "b"); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 has yes option b; the question needs option a as its yes option",
		},
		{
			name: "the question's first part with other options",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, `brief: run "Goal": start another brief round? (a) no, (b) yes`, "a", "user", "a")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not the brief rounds question of this run",
		},
		{
			name:  "a title that differs only after rune 80",
			title: shared80 + "b",
			setup: func(t *testing.T, l *ledger.Ledger) string {
				answeredOn(t, l, briefRoundsQuestion(shared80+"c"), "a", "user", "a")
				return "D-1"
			},
			wantErr: "run: --rounds-ok D-1 is not the brief rounds question of this run",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := mustLedger(t, t.TempDir())
			a := New(Opts{RoundsOK: tc.setup(t, l)})
			runTitle := tc.title
			if runTitle == "" {
				runTitle = title
			}
			id, err := a.checkRoundsOK(l, runTitle)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("checkRoundsOK = %d, %v; want the refusal %q", id, err, tc.wantErr)
				}
				if id != 0 {
					t.Errorf("refused answer returned id %d, want 0", id)
				}
				return
			}
			if err != nil {
				t.Fatalf("checkRoundsOK: %v", err)
			}
			if id != tc.want {
				t.Errorf("checkRoundsOK = %d, want %d", id, tc.want)
			}
		})
	}
}

// answeredOn records the lettered question in l, answered by by with choice.
func answeredOn(t *testing.T, l *ledger.Ledger, question, answer, by, choice string) {
	t.Helper()
	id, err := l.AddOpenDecisionOption(question, "", "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecisionOption(id, answer, by, choice); err != nil {
		t.Fatal(err)
	}
}

// TestRunRoundsOKUsedOnce: through App.Run, a refusal records no task and
// leaves the answer free; an answer starts one run and is marked with its task
// id; a second use is refused; a run refused later leaves it free; a run whose
// flow.Run fails before the task deletes the mark.
func TestRunRoundsOKUsedOnce(t *testing.T) {
	ctx := context.Background()
	const title = "Goal"
	prepare := func(l *ledger.Ledger) {
		if err := l.SetSetting("seat.brief-reviewer.harness", "claude"); err != nil {
			t.Fatal(err)
		}
		if err := l.SetSetting("seat.brief-reviewer.model", "m1"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			id := stoppedBrief(t, l, title)
			if err := l.SetStatus(id, "closed"); err != nil {
				t.Fatal(err)
			}
		}
		answeredOn(t, l, briefRoundsQuestion(title), "a", "user", "a")
	}
	a, repo, _, _ := briefSetup(t, Opts{RoundsOK: "D-1", LookPath: func(string) (string, error) { return "/bin/true", nil }}, "", prepare)
	f := a.opts.Herdr.(*archHerdr)
	f.onRun = func(cwd, cmd string) {
		m := archReportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK\nfine"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}
	req := flow.Request{Title: title, Prompt: "do it", BriefOnly: true}
	if id, err := a.Run(ctx, repo, flow.Request{Title: title, Prompt: "do it", BriefOnly: true, MergeBase: "x"}); err == nil || id != "" {
		t.Fatalf("Run with MergeBase = %q, %v; want an error and no id", id, err)
	}
	if v, ok, err := mustLedger(t, repo).Setting(roundsOKKey(1)); err != nil || ok {
		t.Fatalf("rounds-ok mark = %q, %v, %v after the failed run; want none", v, ok, err)
	}
	before := taskCount(t, repo)
	id, err := a.Run(ctx, repo, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id == "" {
		t.Fatal("Run returned no task id")
	}
	if v, ok, err := mustLedger(t, repo).Setting(roundsOKKey(1)); err != nil || !ok || v != id {
		t.Fatalf("rounds-ok mark = %q, %v, %v; want %s", v, ok, err, id)
	}
	if taskCount(t, repo) != before+1 {
		t.Errorf("tasks after the run = %d, want %d", taskCount(t, repo), before+1)
	}
	if _, err := a.Run(ctx, repo, req); err == nil || !strings.Contains(err.Error(), "is already used by "+id) {
		t.Fatalf("second Run = %v, want the used refusal", err)
	}
	if taskCount(t, repo) != before+1 {
		t.Errorf("tasks after the refused second run = %d, want %d", taskCount(t, repo), before+1)
	}
	a.opts.RoundsOK = ""
	if _, err := a.Run(ctx, repo, req); err == nil || !strings.Contains(err.Error(), "2 blocked brief rounds on this goal") {
		t.Fatalf("Run without the answer = %v, want the count refusal", err)
	}
	if taskCount(t, repo) != before+1 {
		t.Errorf("tasks after the count refusal = %d, want %d", taskCount(t, repo), before+1)
	}
}

// TestRunRoundsOKRefusedLaterLeavesItFree: an answer given to a run that
// checkBriefRepeat refuses before the marks is not marked and starts the next
// run once the repeat is answered.
func TestRunRoundsOKRefusedLaterLeavesItFree(t *testing.T) {
	ctx := context.Background()
	const title = "Late"
	prepare := func(l *ledger.Ledger) {
		if err := l.SetSetting("seat.brief-reviewer.harness", "claude"); err != nil {
			t.Fatal(err)
		}
		if err := l.SetSetting("seat.brief-reviewer.model", "m1"); err != nil {
			t.Fatal(err)
		}
		stoppedBrief(t, l, title)
		answeredOn(t, l, briefRoundsQuestion(title), "a", "user", "a")
	}
	a, repo, _, _ := briefSetup(t, Opts{RoundsOK: "D-1", LookPath: func(string) (string, error) { return "/bin/true", nil }}, "", prepare)
	f := a.opts.Herdr.(*archHerdr)
	f.onRun = func(cwd, cmd string) {
		m := archReportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK\nfine"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}
	req := flow.Request{Title: title, Prompt: "do it", BriefOnly: true}
	before := taskCount(t, repo)
	if _, err := a.Run(ctx, repo, req); err == nil || !strings.Contains(err.Error(), "has the same title") {
		t.Fatalf("Run = %v, want the repeat refusal", err)
	}
	if v, ok, err := mustLedger(t, repo).Setting(roundsOKKey(1)); err != nil || ok {
		t.Fatalf("rounds-ok mark = %q, %v, %v after the repeat refusal; want none", v, ok, err)
	}
	if taskCount(t, repo) != before {
		t.Fatalf("tasks after the repeat refusal = %d, want %d", taskCount(t, repo), before)
	}
	l := mustLedger(t, repo)
	if err := l.AddEvent("T-1", "verdict", "brief: gaps of T-1 answered"); err != nil {
		t.Fatal(err)
	}
	id, err := a.Run(ctx, repo, req)
	if err != nil || id == "" {
		t.Fatalf("Run after the repeat is answered = %q, %v; want a task", id, err)
	}
	if v, ok, err := mustLedger(t, repo).Setting(roundsOKKey(1)); err != nil || !ok || v != id {
		t.Fatalf("rounds-ok mark = %q, %v, %v; want %s", v, ok, err, id)
	}
}
