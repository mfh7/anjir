package app_test

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// askApp is quotaApp with the run's --quota-ok answer.
func askApp(t *testing.T, f *fakeHerdr, stderr io.Writer, q quota.Reader, quotaOK string) *app.App {
	t.Helper()
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), Quota: q, QuotaOK: quotaOK,
	})
}

// askQuestion is the question a run titled title asks, with one lane under its
// ask line.
func askQuestion(title string) string {
	return `quota: run "` + title + `": claude/m1 5 percent left (ask line 10): launch it anyway?`
}

// decisionsOf returns the repository's decisions, oldest first.
func decisionsOf(t *testing.T, repo string) []ledger.Decision {
	t.Helper()
	ds, err := openLedger(t, repo).Decisions()
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

// settingOfRepo reads one ledger setting.
func settingOfRepo(t *testing.T, repo, key string) (string, bool) {
	t.Helper()
	v, ok, err := openLedger(t, repo).Setting(key)
	if err != nil {
		t.Fatal(err)
	}
	return v, ok
}

// TestRunUnderAskLineNoFallbackAsks: a given lane under its ask line with no
// roster lane to fall back to records one open decision and starts nothing
// (D-661 U2 a).
func TestRunUnderAskLineNoFallbackAsks(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "")

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
	if err == nil {
		t.Fatal("Run succeeded, want the ask step")
	}
	for _, want := range []string{"waiting on D-1", "--quota-ok D-1"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run error = %q, want %q", err, want)
		}
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions = %+v, want one open decision", ds)
	}
	for _, want := range []string{`quota: run "Ask":`, "claude/m1 5 percent left (ask line 10)", "launch it anyway?"} {
		if !strings.Contains(ds[0].Question, want) {
			t.Errorf("question = %q, want %q", ds[0].Question, want)
		}
	}
	// The decision is sent to the user once, and its mark says so.
	if v, ok := settingOfRepo(t, repo, "decision.notified.D-1"); !ok || v == "" {
		t.Error("the open decision was not sent to the user")
	}
}

// TestRunAskReusesOpenDecision: a second run with the same question reuses the
// open decision instead of recording another.
func TestRunAskReusesOpenDecision(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "")
	req := flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"}

	for i := 1; i <= 2; i++ {
		_, err := a.Run(context.Background(), repo, req)
		if err == nil || !strings.Contains(err.Error(), "waiting on D-1") {
			t.Fatalf("Run %d error = %v, want the ask step naming D-1", i, err)
		}
	}
	if ds := decisionsOf(t, repo); len(ds) != 1 {
		t.Fatalf("decisions = %+v, want the one open decision reused", ds)
	}
}

// TestRunAllEmptyRefusesWithoutDecision: with every lane at 0 percent the run
// keeps QCHK1's refusal and asks nothing: no answer can run a lane at 0.
func TestRunAllEmptyRefusesWithoutDecision(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0}, nil), "")

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Empty", Prompt: "work"})
	if err == nil || !strings.Contains(err.Error(), "no lane at or above its ask line: claude/m1: 0 percent left") {
		t.Fatalf("Run error = %v, want the refusal that names the empty lane", err)
	}
	if strings.Contains(err.Error(), "waiting on D-") {
		t.Errorf("Run error = %q, want no ask step for a lane at 0 percent", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	if ds := decisionsOf(t, repo); len(ds) != 0 {
		t.Fatalf("decisions = %+v, want none", ds)
	}
}

// TestRunQuotaOKLaunchesUnderLine: the user's answer runs the lane under its
// line, and the answer is marked used with the task it started.
func TestRunQuotaOKLaunchesUnderLine(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "D-1")
	f.onRun = workerCommitsAndReports(t, a, repo)
	if _, err := a.AddDecision(repo, askQuestion("Ask"), "yes", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "claude" || runs[0].Model != "m1" {
		t.Fatalf("runs = %+v, want one run on claude/m1", runs)
	}
	if strings.Contains(stderr.String(), "falling back") {
		t.Errorf("stderr = %q, want no fallback line", stderr.String())
	}
	if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != id {
		t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, id)
	}
}

// TestRunQuotaOKRefusals: a --quota-ok answer that is not the user's own
// answered quota question of this run refuses the launch, one text each.
func TestRunQuotaOKRefusals(t *testing.T) {
	question := askQuestion("Ask")
	addAnswer := func(t *testing.T, repo, question, answer, by string) {
		t.Helper()
		if _, err := openLedger(t, repo).AddDecision(question, answer, by, ""); err != nil {
			t.Fatal(err)
		}
	}
	add := func(t *testing.T, repo, question, by string) {
		t.Helper()
		addAnswer(t, repo, question, "yes", by)
	}
	cases := []struct {
		name  string
		setup func(t *testing.T, repo string) string
		want  string
	}{
		{
			name:  "missing",
			setup: func(t *testing.T, repo string) string { return "D-9" },
			want:  "run: --quota-ok D-9 does not exist",
		},
		{
			name: "open",
			setup: func(t *testing.T, repo string) string {
				if _, err := openLedger(t, repo).AddOpenDecision(question, ""); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			want: "run: --quota-ok D-1 is not answered yet",
		},
		{
			name: "answered by a delegate",
			setup: func(t *testing.T, repo string) string {
				add(t, repo, question, "delegate")
				return "D-1"
			},
			want: "run: --quota-ok D-1 was answered by delegate; a run under its quota ask line needs the user's own answer (D-391)",
		},
		{
			name: "answered by the architect",
			setup: func(t *testing.T, repo string) string {
				add(t, repo, question, "architect")
				return "D-1"
			},
			want: "run: --quota-ok D-1 was answered by architect; a run under its quota ask line needs the user's own answer (D-391)",
		},
		{
			name: "the question of another run",
			setup: func(t *testing.T, repo string) string {
				add(t, repo, askQuestion("Other"), "user")
				return "D-1"
			},
			want: "run: --quota-ok D-1 is not the quota question of this run",
		},
		{
			name: "not a quota question",
			setup: func(t *testing.T, repo string) string {
				add(t, repo, "unrelated question", "user")
				return "D-1"
			},
			want: "run: --quota-ok D-1 is not the quota question of this run",
		},
		{
			name: "answered no",
			setup: func(t *testing.T, repo string) string {
				addAnswer(t, repo, question, "no", "user")
				return "D-1"
			},
			want: `run: --quota-ok D-1 is not a yes: "no"; the run starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`,
		},
		{
			name: "answered tidak",
			setup: func(t *testing.T, repo string) string {
				addAnswer(t, repo, question, "tidak", "user")
				return "D-1"
			},
			want: `run: --quota-ok D-1 is not a yes: "tidak"; the run starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`,
		},
		{
			name: "already used",
			setup: func(t *testing.T, repo string) string {
				add(t, repo, question, "user")
				if err := openLedger(t, repo).SetSetting("quota-ok.D-1", "T-7"); err != nil {
					t.Fatal(err)
				}
				return "D-1"
			},
			want: "run: --quota-ok D-1 is already used by T-7; every run under its ask line needs the user's own answer",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
			quotaOK := c.setup(t, repo)
			a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), quotaOK)

			_, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Run error = %v, want %q", err, c.want)
			}
			if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
				t.Fatalf("tasks = %+v, %v; want none", tasks, err)
			}
		})
	}
}

// TestRunQuotaOKYesForms: an answer whose first word is a yes launches the
// lane under its line, and the answer is marked used with the task it started.
func TestRunQuotaOKYesForms(t *testing.T) {
	for _, answer := range []string{"ya, lanjut", "Yes."} {
		t.Run(answer, func(t *testing.T) {
			testenv.TempDir(t)
			var stderr bytes.Buffer
			_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
			a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "D-1")
			f.onRun = workerCommitsAndReports(t, a, repo)
			if _, err := a.AddDecision(repo, askQuestion("Ask"), answer, "user", ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}

			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != id {
				t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, id)
			}
		})
	}
}

// TestRunQuotaOKPickTakesFirstAboveZero: with the answer a pick still skips a
// lane at 0 percent and takes the next one, however low it is.
func TestRunQuotaOKPickTakesFirstAboveZero(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 5}, nil), "D-1")
	f.onRun = workerCommitsAndReports(t, a, repo)
	question := `quota: run "Pick": claude/m1 0 percent left; pi/m2 5 percent left (ask line 10): launch it anyway?`
	if _, err := a.AddDecision(repo, question, "yes", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Pick", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" || runs[0].Model != "m2" {
		t.Fatalf("runs = %+v, want one run on pi/m2", runs)
	}
	if want := "skipped lane: claude/m1: 0 percent left\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != id {
		t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, id)
	}
}

// TestRunQuotaOKMarkedAnswer: a decision of the user whose words are not a yes
// still launches the lane under its line when it carries the user's yes mark;
// without the mark the same words are refused, and the mark does not pass the
// other refusals of the gate.
func TestRunQuotaOKMarkedAnswer(t *testing.T) {
	const sentence = "itu kuota segitu untuk deepseek masih sangat banyak"

	// seed records D-1 as question answered by by, with the user's yes mark when
	// mark is not empty.
	seed := func(t *testing.T, question, answer, by, mark string) (*app.App, string) {
		t.Helper()
		testenv.TempDir(t)
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
		a := askApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5}, nil), "D-1")
		f.onRun = workerCommitsAndReports(t, a, repo)
		if _, err := openLedger(t, repo).AddDecision(question, answer, by, ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		if mark != "" {
			if err := openLedger(t, repo).SetSetting("quota-yes.D-1", mark); err != nil {
				t.Fatal(err)
			}
		}
		return a, repo
	}

	// launched runs the seeded run and, on success, checks the used mark.
	launched := func(t *testing.T, question, answer, by, mark string) error {
		t.Helper()
		a, repo := seed(t, question, answer, by, mark)
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
		if err != nil {
			return err
		}
		if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != id {
			t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, id)
		}
		return nil
	}

	for _, answer := range []string{"B", sentence} {
		t.Run(answer+" with the mark", func(t *testing.T) {
			if err := launched(t, askQuestion("Ask"), answer, "user", "user"); err != nil {
				t.Fatalf("Run: %v", err)
			}
		})
		t.Run(answer+" without the mark", func(t *testing.T) {
			want := `run: --quota-ok D-1 is not a yes: "` + answer + `"; the run starts only on the user's yes (D-391); if the user's words are a yes, mark them with anjir2 decision answer D-1 --by user --quota-yes`
			if err := launched(t, askQuestion("Ask"), answer, "user", ""); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("Run error = %v, want %q", err, want)
			}
		})
	}

	t.Run("marked but already used", func(t *testing.T) {
		a, repo := seed(t, askQuestion("Ask"), "B", "user", "user")
		if err := openLedger(t, repo).SetSetting("quota-ok.D-1", "T-7"); err != nil {
			t.Fatal(err)
		}
		_, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
		want := "run: --quota-ok D-1 is already used by T-7; every run under its ask line needs the user's own answer"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Run error = %v, want %q", err, want)
		}
	})
	t.Run("marked but the question of another run", func(t *testing.T) {
		want := "run: --quota-ok D-1 is not the quota question of this run"
		if err := launched(t, askQuestion("Other"), "B", "user", "user"); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Run error = %v, want %q", err, want)
		}
	})
	t.Run("marked but answered by delegate", func(t *testing.T) {
		want := "run: --quota-ok D-1 was answered by delegate; a run under its quota ask line needs the user's own answer (D-391)"
		if err := launched(t, askQuestion("Ask"), "yes", "delegate", "user"); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Run error = %v, want %q", err, want)
		}
	})
}
