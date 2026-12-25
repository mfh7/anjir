package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// goalCheckCount reads the number of goal check rows directly from the
// repository's ledger file.
func goalCheckCount(t *testing.T, repo string) int {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open raw ledger: %v", err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM goal_checks`).Scan(&n); err != nil {
		t.Fatalf("count goal_checks: %v", err)
	}
	return n
}

// goalLatestCheck returns the newest stored check of goal.
func goalLatestCheck(t *testing.T, repo string, goal int64) ledger.GoalCheck {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	c, ok, err := l.LatestGoalCheck(goal)
	if err != nil {
		t.Fatalf("LatestGoalCheck: %v", err)
	}
	if !ok {
		t.Fatalf("no goal check is stored for goal %d", goal)
	}
	return c
}

// goalAddCheck stores one check row through ledgerFor.
func goalAddCheck(t *testing.T, repo string, c ledger.GoalCheck) {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	if _, _, err := l.AddGoalCheck(c); err != nil {
		t.Fatalf("AddGoalCheck: %v", err)
	}
}

// goalWantCheck compares a stored check with its expected fields.
func goalWantCheck(t *testing.T, c ledger.GoalCheck, result, value, detail, sha, task string) {
	t.Helper()
	if c.Result != result || c.Value != value || c.Detail != detail || c.SHA != sha || c.Task != task {
		t.Errorf("stored check = result %q value %q detail %q sha %q task %q; want result %q value %q detail %q sha %q task %q",
			c.Result, c.Value, c.Detail, c.SHA, c.Task, result, value, detail, sha, task)
	}
}

// goalWaitForFile polls for path to appear for up to limit.
func goalWaitForFile(path string, limit time.Duration) bool {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// TestGoalCheckStoresResult: the check prints one line and stores the result
// for a met, a not met and an error check, with the full sha and no task; a
// check with a task reports and stores the previous check.
func TestGoalCheckStoresResult(t *testing.T) {
	f := newGateFixture(t, "")
	answer := filepath.Join(t.TempDir(), "answer")
	if err := os.WriteFile(answer, []byte("12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	decision := goalUserDecision(t, f.repo, "yes")
	accept := "< 3600 s"
	evidence := "if [ -f '" + answer + "' ]; then cat '" + answer + "'; else printf '%0300d\\n' 0 >&2; exit 3; fi"
	a := New(Opts{})
	if _, err := a.GoalSet(f.repo, "ship v2", goalDecisionArg(decision), evidence, accept); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	short := f.head[:7]

	line, err := a.GoalCheck(context.Background(), f.repo)
	if err != nil {
		t.Fatalf("GoalCheck: %v", err)
	}
	wantLine := fmt.Sprintf("goal G-1 check: met: 12 (accept: %s) at %s", accept, short)
	if line != wantLine {
		t.Errorf("GoalCheck line = %q; want %q", line, wantLine)
	}
	goalWantCheck(t, goalLatestCheck(t, f.repo, 1), ledger.GoalMet, "12", "", f.head, "")

	if err := os.WriteFile(answer, []byte("9999\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	line, err = a.GoalCheck(context.Background(), f.repo)
	if err != nil {
		t.Fatalf("GoalCheck after the file changed: %v", err)
	}
	wantLine = fmt.Sprintf("goal G-1 check: not met: 9999 (accept: %s) at %s", accept, short)
	if line != wantLine {
		t.Errorf("GoalCheck line = %q; want %q", line, wantLine)
	}
	goalWantCheck(t, goalLatestCheck(t, f.repo, 1), ledger.GoalNotMet, "9999", "", f.head, "")

	if err := os.Remove(answer); err != nil {
		t.Fatal(err)
	}
	rawFailure := `the command ended with exit status 3; last error line: "` + strings.Repeat("0", 300) + `"`
	wantDetail := string([]rune(rawFailure)[:199]) + "…"
	line, err = a.GoalCheck(context.Background(), f.repo)
	if err != nil {
		t.Fatalf("GoalCheck after the file went away: %v", err)
	}
	wantLine = fmt.Sprintf("goal G-1 check: error: %s (accept: %s) at %s", wantDetail, accept, short)
	if line != wantLine {
		t.Errorf("GoalCheck line = %q; want %q", line, wantLine)
	}
	if strings.ContainsAny(line, "\r\n") {
		t.Errorf("GoalCheck line spans more than one line: %q", line)
	}
	if got := len([]rune(wantDetail)); got != 200 {
		t.Fatalf("wantDetail has %d runes; want 200", got)
	}
	errCheck := goalLatestCheck(t, f.repo, 1)
	goalWantCheck(t, errCheck, ledger.GoalCheckError, "", wantDetail, f.head, "")

	if err := os.WriteFile(answer, []byte("12\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, ok, err := checkGoal(context.Background(), f.repo, "T-12")
	if err != nil || !ok {
		t.Fatalf("checkGoal = ok %v, %v; want ok and no error", ok, err)
	}
	if !out.HasPrev {
		t.Errorf("checkGoal HasPrev = false; want the previous check")
	}
	if out.Prev.ID != errCheck.ID || out.Prev.Goal != errCheck.Goal || !out.Prev.Time.Equal(errCheck.Time) ||
		out.Prev.Task != errCheck.Task || out.Prev.SHA != errCheck.SHA || out.Prev.Result != errCheck.Result ||
		out.Prev.Value != errCheck.Value || out.Prev.Detail != errCheck.Detail {
		t.Errorf("checkGoal Prev = %+v; want the previous row %+v", out.Prev, errCheck)
	}
	if out.Check.Task != "T-12" || out.Check.Result != ledger.GoalMet || out.Check.Value != "12" {
		t.Errorf("checkGoal Check = %+v; want met 12 with task T-12", out.Check)
	}
	goalWantCheck(t, goalLatestCheck(t, f.repo, 1), ledger.GoalMet, "12", "", f.head, "T-12")
}

// TestGoalCheckNothingToRun: with no ledger file, no active goal, or a goal
// without evidence the text is exact, no row is stored, and for the goal
// without evidence git is never asked.
func TestGoalCheckNothingToRun(t *testing.T) {
	t.Run("no ledger file", func(t *testing.T) {
		f := newGateFixture(t, "")
		line, err := New(Opts{}).GoalCheck(context.Background(), f.repo)
		if err != nil || line != "no goal is set" {
			t.Fatalf("GoalCheck = %q, %v; want %q and no error", line, err, "no goal is set")
		}
		if _, err := os.Stat(filepath.Join(f.repo, ledgerPath)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a ledger file was created by goal check: %v", err)
		}
	})

	t.Run("no active goal", func(t *testing.T) {
		f := newGateFixture(t, "")
		l, err := ledgerFor(f.repo)
		if err != nil {
			t.Fatalf("ledgerFor: %v", err)
		}
		l.Close()
		line, err := New(Opts{}).GoalCheck(context.Background(), f.repo)
		if err != nil || line != "no goal is set" {
			t.Fatalf("GoalCheck = %q, %v; want %q and no error", line, err, "no goal is set")
		}
		if n := goalCheckCount(t, f.repo); n != 0 {
			t.Errorf("goal_checks has %d rows; want none", n)
		}
	})

	t.Run("goal without evidence", func(t *testing.T) {
		repo := goalFixtureRepo(t)
		decision := goalUserDecision(t, repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(repo, "ship v2", goalDecisionArg(decision), "", ""); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		line, err := a.GoalCheck(context.Background(), repo)
		want := "goal G-1 check: unmeasurable: the goal names no evidence command, so the manager judges it"
		if err != nil || line != want {
			t.Fatalf("GoalCheck = %q, %v; want %q and no error", line, err, want)
		}
		if n := goalCheckCount(t, repo); n != 0 {
			t.Errorf("goal_checks has %d rows; want none", n)
		}
	})
}

// TestGoalCheckStoresNothing: a goal ended during the run, a context canceled
// before the call, and a detached checkout each give their error and store no
// row; the detached checkout and the canceled call never start the command.
func TestGoalCheckStoresNothing(t *testing.T) {
	t.Run("goal ended while the command runs", func(t *testing.T) {
		f := newGateFixture(t, "")
		dir := t.TempDir()
		started := filepath.Join(dir, "started")
		proceed := filepath.Join(dir, "proceed")
		evidence := fmt.Sprintf("touch '%s'; while [ ! -f '%s' ]; do sleep 0.05; done; echo 12", started, proceed)
		decision := goalUserDecision(t, f.repo, "yes")
		a := New(Opts{})
		if _, err := a.GoalSet(f.repo, "ship v2", goalDecisionArg(decision), evidence, "< 3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		endDecision := goalUserDecision(t, f.repo, "yes")
		type result struct {
			line string
			err  error
		}
		done := make(chan result, 1)
		go func() {
			line, err := a.GoalCheck(context.Background(), f.repo)
			done <- result{line, err}
		}()
		if !goalWaitForFile(started, 15*time.Second) {
			_ = os.WriteFile(proceed, []byte("go\n"), 0o644)
			res := <-done
			t.Fatalf("the evidence command did not start: GoalCheck = %q, %v", res.line, res.err)
		}
		l, err := ledgerFor(f.repo)
		if err != nil {
			_ = os.WriteFile(proceed, []byte("go\n"), 0o644)
			<-done
			t.Fatalf("ledgerFor: %v", err)
		}
		if err := l.EndGoal(1, endDecision, ledger.GoalDone); err != nil {
			l.Close()
			_ = os.WriteFile(proceed, []byte("go\n"), 0o644)
			<-done
			t.Fatalf("EndGoal: %v", err)
		}
		l.Close()
		if err := os.WriteFile(proceed, []byte("go\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res := <-done
		wantErr := "goal check: goal G-1 ended while its check ran; nothing is stored"
		if res.err == nil || res.err.Error() != wantErr {
			t.Fatalf("GoalCheck error = %v; want %q", res.err, wantErr)
		}
		if res.line != "" {
			t.Errorf("GoalCheck line = %q; want empty", res.line)
		}
		if n := goalCheckCount(t, f.repo); n != 0 {
			t.Errorf("goal_checks has %d rows; want none", n)
		}
	})

	t.Run("context canceled before the call", func(t *testing.T) {
		f := newGateFixture(t, "")
		marker := filepath.Join(t.TempDir(), "marker")
		decision := goalUserDecision(t, f.repo, "yes")
		a := New(Opts{})
		evidence := fmt.Sprintf("echo made > '%s'", marker)
		if _, err := a.GoalSet(f.repo, "ship v2", goalDecisionArg(decision), evidence, "< 3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		line, err := a.GoalCheck(ctx, f.repo)
		if line != "" {
			t.Errorf("GoalCheck line = %q; want empty", line)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("GoalCheck error = %v; want context.Canceled", err)
		}
		if want := "goal check: stopped, nothing is stored: context canceled"; err == nil || err.Error() != want {
			t.Errorf("GoalCheck error = %v; want %q", err, want)
		}
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the command created %s though the context was canceled", marker)
		}
		if n := goalCheckCount(t, f.repo); n != 0 {
			t.Errorf("goal_checks has %d rows; want none", n)
		}
	})

	t.Run("detached checkout", func(t *testing.T) {
		f := newGateFixture(t, "")
		marker := filepath.Join(t.TempDir(), "marker")
		decision := goalUserDecision(t, f.repo, "yes")
		a := New(Opts{})
		evidence := fmt.Sprintf("echo made > '%s'", marker)
		if _, err := a.GoalSet(f.repo, "ship v2", goalDecisionArg(decision), evidence, "< 3600 s"); err != nil {
			t.Fatalf("GoalSet: %v", err)
		}
		gateGit(t, f.repo, "checkout", "--detach")
		line, err := a.GoalCheck(context.Background(), f.repo)
		if line != "" {
			t.Errorf("GoalCheck line = %q; want empty", line)
		}
		if err == nil || !strings.HasPrefix(err.Error(), "goal check: ") {
			t.Fatalf("GoalCheck error = %v; want a goal check error wrapping git's", err)
		}
		if !strings.Contains(err.Error(), "symbolic-ref") {
			t.Errorf("GoalCheck error = %q; want git's symbolic-ref error wrapped", err)
		}
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the command created %s on a detached checkout", marker)
		}
		if n := goalCheckCount(t, f.repo); n != 0 {
			t.Errorf("goal_checks has %d rows; want none", n)
		}
	})
}

// TestGoalShowLatestCheck: goal show prints the latest stored check as its
// last line, for a check by hand, one with a task and an error check, with a
// time in the same layout as the set time.
func TestGoalShowLatestCheck(t *testing.T) {
	f := newGateFixture(t, "")
	decision := goalUserDecision(t, f.repo, "yes")
	a := New(Opts{})
	if _, err := a.GoalSet(f.repo, "ship v2", goalDecisionArg(decision), "echo 12", "< 3600 s"); err != nil {
		t.Fatalf("GoalSet: %v", err)
	}
	cases := []struct {
		name  string
		check ledger.GoalCheck
		want  string
	}{
		{
			"by hand",
			ledger.GoalCheck{Goal: 1, SHA: f.head, Result: ledger.GoalMet, Value: "12"},
			"check: met: 12 at %s (%s, by hand)",
		},
		{
			"with a task",
			ledger.GoalCheck{Goal: 1, SHA: f.head, Result: ledger.GoalNotMet, Value: "9999", Task: "T-12"},
			"check: not met: 9999 at %s (%s, after T-12)",
		},
		{
			"error",
			ledger.GoalCheck{Goal: 1, SHA: f.head, Result: ledger.GoalCheckError, Detail: "the command ended with exit status 3"},
			"check: error: the command ended with exit status 3 at %s (%s, by hand)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			goalAddCheck(t, f.repo, tc.check)
			last := goalLatestCheck(t, f.repo, 1)
			shownAt := last.Time.Local().Format("2006-01-02 15:04")
			text, err := a.GoalShow(f.repo)
			if err != nil {
				t.Fatalf("GoalShow: %v", err)
			}
			lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
			got := lines[len(lines)-1]
			want := fmt.Sprintf(tc.want, f.head[:7], shownAt)
			if got != want {
				t.Errorf("last line = %q; want %q", got, want)
			}
			open := strings.Index(got, "(")
			comma := -1
			if open >= 0 {
				comma = strings.Index(got[open:], ",")
			}
			if open < 0 || comma < 0 {
				t.Fatalf("last line %q has no (time, ...) suffix", got)
			}
			timeText := got[open+1 : open+comma]
			if _, err := time.Parse("2006-01-02 15:04", timeText); err != nil {
				t.Errorf("check time %q does not parse in 2006-01-02 15:04: %v", timeText, err)
			}
		})
	}
}
