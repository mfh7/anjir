package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// passBrief stores a brief pass for prompt with no scope, so a reviewed run
// with no brief-reviewer lane still starts.
func passBrief(t *testing.T, repo, prompt string) {
	t.Helper()
	if err := openLedger(t, repo).SetSetting(flow.BriefPassedKey(prompt, nil), "T-1"); err != nil {
		t.Fatalf("SetSetting brief pass: %v", err)
	}
}

// briefRequiredApp is an App with every harness installed and the given quota
// reader, for the launch line's brief-lane tests.
func briefRequiredApp(t *testing.T, f *fakeHerdr, stderr io.Writer, q quota.Reader, quotaOK string) *app.App {
	t.Helper()
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), Quota: q, QuotaOK: quotaOK,
		LookPath: func(string) (string, error) { return "/bin/true", nil },
	})
}

// briefRequiredRefusalText is the refusal of a reviewed run with no brief lane.
func briefRequiredRefusalText(reason string) string {
	return "run: the reviewed tier needs a brief round and it has no reviewer: " + reason + "; give the brief-reviewer seat a lane on another model, or wait for quota"
}

// assertBriefRefused checks a reviewed run refused for a missing brief lane:
// the exact refusal, no task row, no agent, and no old no-reviewer line.
func assertBriefRefused(t *testing.T, a *app.App, f *fakeHerdr, repo, id string, err error, stderr *bytes.Buffer, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("Run = %q, %v; want the refusal %q", id, err, want)
	}
	if id != "" {
		t.Errorf("refused run returned id %q, want none", id)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	if f.runCmd != "" {
		t.Errorf("refused run launched an agent: %q", f.runCmd)
	}
	if strings.Contains(stderr.String(), "; the brief round has no reviewer") {
		t.Errorf("stderr = %q, want no old no-reviewer line", stderr.String())
	}
}

const noBriefOrderReason = `seat "brief-reviewer" has no lane of its own and no available lane in its lane order (no lanes in its [seats.brief-reviewer] table of .anjir2/project.toml): ask the user which lane it gets, then set it with "anjir2 set seat.brief-reviewer.harness <name>"`

func TestReviewedRunNeedsBriefLane(t *testing.T) {
	testenv.TempDir(t)
	baseRoster := rosterLane("pi", "m2") + rosterLane("claude", "m1")
	baseQuota := map[string]int{"pi/m2": 80, "claude/m1": 80}
	t.Run("no lane in the order", func(t *testing.T) {
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", baseRoster, &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(baseQuota, nil), "")
		req := flow.Request{Title: "No lane", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, TierReason: "security"}
		id, err := a.Run(context.Background(), repo, req)
		assertBriefRefused(t, a, f, repo, id, err, &stderr, briefRequiredRefusalText(noBriefOrderReason))
	})

	t.Run("only the brief author's model", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := baseRoster + "\n[seats.brief-reviewer]\nlanes = [{ harness = \"pi\", model = \"m2\" }]\n"
		_, f, repo := rosterRepo(t, "", cfg, &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(baseQuota, nil), "")
		req := flow.Request{Title: "Author model", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, TierReason: "security"}
		id, err := a.Run(context.Background(), repo, req)
		reason := `seat "brief-reviewer" has no lane of its own and no available lane in its lane order (pi/m2: the writer's model): ask the user which lane it gets, then set it with "anjir2 set seat.brief-reviewer.harness <name>"`
		assertBriefRefused(t, a, f, repo, id, err, &stderr, briefRequiredRefusalText(reason))
	})

	t.Run("every brief lane at 0 percent", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := baseRoster + "\n[seats.brief-reviewer]\nlanes = [{ harness = \"pi\", model = \"b1\" }, { harness = \"claude\", model = \"b2\" }]\n"
		_, f, repo := rosterRepo(t, "", cfg, &stderr)
		percent := map[string]int{"pi/m2": 80, "claude/m1": 80, "pi/b1": 0, "claude/b2": 0}
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(percent, nil), "")
		req := flow.Request{Title: "No quota", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, TierReason: "security"}
		id, err := a.Run(context.Background(), repo, req)
		reason := "quota: no lane at or above its ask line: pi/b1: 0 percent left; claude/b2: 0 percent left"
		assertBriefRefused(t, a, f, repo, id, err, &stderr, briefRequiredRefusalText(reason))
		if ds := decisionsOf(t, repo); len(ds) != 0 {
			t.Fatalf("decisions = %+v, want none when every lane is at 0 percent", ds)
		}
	})

	t.Run("seat raises the tier to reviewed", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := baseRoster + "\n[seats.code-writer]\ntier = \"reviewed\"\n"
		_, f, repo := rosterRepo(t, "", cfg, &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(baseQuota, nil), "")
		req := flow.Request{Title: "Raised", Prompt: "work", Harness: "pi", Model: "m2"}
		id, err := a.Run(context.Background(), repo, req)
		assertBriefRefused(t, a, f, repo, id, err, &stderr, briefRequiredRefusalText(noBriefOrderReason))
	})

	t.Run("brief-only ignores a stored pass", func(t *testing.T) {
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", baseRoster, &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(baseQuota, nil), "")
		req := flow.Request{Title: "Brief only", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security", BriefOnly: true}
		passBrief(t, repo, req.Prompt)
		id, err := a.Run(context.Background(), repo, req)
		assertBriefRefused(t, a, f, repo, id, err, &stderr, briefRequiredRefusalText(noBriefOrderReason))
	})
}

func TestReviewedRunAsksForBriefLaneUnderLine(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	cfg := rosterLane("pi", "m2") + rosterLane("claude", "m1") +
		"\n[seats.brief-reviewer]\nlanes = [{ harness = \"pi\", model = \"b1\" }]\n"
	_, f, repo := rosterRepo(t, "", cfg, &stderr)
	q := newQuotaRead(map[string]int{"pi/m2": 80, "claude/m1": 80, "pi/b1": 5}, nil)
	a := briefRequiredApp(t, f, &stderr, q, "")
	req := flow.Request{Title: "Low brief", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, TierReason: "security"}
	launched := false
	f.onRun = func(cwd, cmd string) { launched = true }

	_, err := a.Run(context.Background(), repo, req)
	if err == nil {
		t.Fatal("Run succeeded, want the quota question")
	}
	reason := "quota: no lane at or above its ask line: pi/b1: 5 percent, under its ask line 10"
	for _, want := range []string{
		briefRequiredRefusalText(reason),
		"waiting on D-1",
		"run again with --quota-ok D-1",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run error = %q, want %q", err, want)
		}
	}
	var under *quota.UnderError
	if !errors.As(err, &under) {
		t.Errorf("Run error = %v, want the wrapped *quota.UnderError", err)
	}
	if launched {
		t.Error("the first run launched an agent")
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	ds := decisionsOf(t, repo)
	if len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions = %+v, want one open quota question", ds)
	}
	for _, want := range []string{`quota: run "Low brief":`, "pi/b1 5 percent left (ask line 10)", "launch it anyway?"} {
		if !strings.Contains(ds[0].Question, want) {
			t.Errorf("question = %q, want %q", ds[0].Question, want)
		}
	}
	if err := openLedger(t, repo).AnswerDecisionOption(ds[0].ID, "yes", "user", "a"); err != nil {
		t.Fatalf("AnswerDecisionOption: %v", err)
	}

	stderr.Reset()
	a2 := briefRequiredApp(t, f, &stderr, q, "D-1")
	var briefRan bool
	work := workerCommitsAndReports(t, a2, repo)
	f.onRun = func(cwd, cmd string) {
		if strings.Contains(cmd, "BRIEF of a task") {
			briefRan = true
			m := reportRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("brief reviewer command has no report instruction: %s", cmd)
			}
			if err := a2.ReportWithRole(repo, m[1], "reviewer", "looks good\nVERDICT: OK"); err != nil {
				t.Fatalf("brief reviewer report: %v", err)
			}
			return
		}
		if strings.Contains(cmd, "read-only reviewer") {
			m := reportRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("reviewer command has no report instruction: %s", cmd)
			}
			if err := a2.ReportWithRole(repo, m[1], "reviewer", "looks good\nVERDICT: OK"); err != nil {
				t.Fatalf("reviewer report: %v", err)
			}
			return
		}
		work(cwd, cmd)
	}
	id, err := a2.Run(context.Background(), repo, req)
	if err != nil {
		t.Fatalf("Run with --quota-ok: %v", err)
	}
	if id == "" {
		t.Fatal("Run with --quota-ok returned no task id")
	}
	if !briefRan {
		t.Fatal("the brief round did not run after --quota-ok")
	}
	if v, ok := settingOfRepo(t, repo, "quota-ok.D-1"); !ok || v != id {
		t.Errorf("quota-ok.D-1 = %q, %v; want %q", v, ok, id)
	}
}

func TestBriefRefusalLeavesOtherRuns(t *testing.T) {
	testenv.TempDir(t)
	t.Run("one-shot with no lane", func(t *testing.T) {
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", rosterLane("pi", "m2"), &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(map[string]int{"pi/m2": 80}, nil), "")
		f.onRun = workerCommitsAndReports(t, a, repo)
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "One", Prompt: "work"})
		if err != nil || id == "" {
			t.Fatalf("Run = %q, %v; want a started task", id, err)
		}
		if !strings.Contains(stderr.String(), noBriefLane) {
			t.Errorf("stderr = %q, want the old no-reviewer line %q", stderr.String(), noBriefLane)
		}
		if strings.Contains(stderr.String(), "the reviewed tier needs a brief round") {
			t.Errorf("stderr = %q, want no reviewed refusal", stderr.String())
		}
	})

	t.Run("spec with no lane", func(t *testing.T) {
		var stderr bytes.Buffer
		cfg := rosterLane("claude", "m1") + rosterLane("codex", "r9") +
			"\n[seats.spec-writer]\nlanes = [{ harness = \"omp\", model = \"m3\" }]\n"
		_, f, repo := rosterRepo(t, "", cfg, &stderr)
		allowSpecTier(t, repo)
		percent := map[string]int{"claude/m1": 80, "codex/r9": 80, "omp/m3": 80}
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(percent, nil), "")
		f.onRun = func(cwd, cmd string) {
			m := reportRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("spec command has no report instruction: %s", cmd)
			}
			if err := a.Report(repo, m[1], "done: probe"); err != nil {
				t.Fatalf("spec report: %v", err)
			}
		}
		req := flow.Request{
			Title: "Spec build", Prompt: "build it", Harness: "claude", Model: "m1",
			Tier: flow.TierSpec, TierReason: "set with --tier",
			Reviewer: flow.Lane{Harness: "codex", Model: "r9"},
		}
		id, err := a.Run(context.Background(), repo, req)
		if id == "" {
			t.Fatalf("Run returned no task id (err %v)", err)
		}
		if strings.Contains(stderr.String(), "the reviewed tier needs a brief round") {
			t.Fatalf("spec run error = %v; want no reviewed refusal", err)
		}
		if !strings.Contains(stderr.String(), noBriefLane) {
			t.Errorf("stderr = %q, want the old no-reviewer line %q", stderr.String(), noBriefLane)
		}
		if tasks, err := a.List(repo); err != nil || len(tasks) != 1 {
			t.Fatalf("tasks = %+v, %v; want the spec task row", tasks, err)
		}
	})

	t.Run("reviewed with a stored pass", func(t *testing.T) {
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+rosterLane("claude", "m1"), &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(map[string]int{"pi/m2": 80, "claude/m1": 80}, nil), "")
		req := flow.Request{Title: "Stored pass", Prompt: "work", Harness: "pi", Model: "m2", Tier: flow.TierReviewed, TierReason: "security"}
		passBrief(t, repo, req.Prompt)
		f.onRun = reviewerAgent(t, a, repo)
		id, err := a.Run(context.Background(), repo, req)
		if err != nil || id == "" {
			t.Fatalf("Run = %q, %v; want a started task", id, err)
		}
		if strings.Contains(stderr.String(), "the reviewed tier needs a brief round") {
			t.Errorf("stderr = %q, want no reviewed refusal", stderr.String())
		}
	})

	t.Run("reviewed with --brief-fixed", func(t *testing.T) {
		var stderr bytes.Buffer
		_, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+rosterLane("claude", "m1"), &stderr)
		a := briefRequiredApp(t, f, &stderr, newQuotaRead(map[string]int{"pi/m2": 80, "claude/m1": 80}, nil), "")
		l := openLedger(t, repo)
		blocked, err := l.NewTask("Blocked", flow.TierReviewed, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(blocked, "stopped"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(blocked, "verdict", "brief: blocking: no timeout named"); err != nil {
			t.Fatal(err)
		}
		req := flow.Request{
			Title: "Fixed", Prompt: "patched", Harness: "pi", Model: "m2",
			Tier: flow.TierReviewed, TierReason: "security", BriefFixed: blocked,
		}
		f.onRun = reviewerAgent(t, a, repo)
		id, err := a.Run(context.Background(), repo, req)
		if err != nil || id == "" {
			t.Fatalf("Run = %q, %v; want a started task", id, err)
		}
		if strings.Contains(stderr.String(), "the reviewed tier needs a brief round") {
			t.Errorf("stderr = %q, want no reviewed refusal", stderr.String())
		}
	})
}
