package app_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// noBriefLane is the line a run prints when no harness of the brief-reviewer
// seat's built-in order is installed and the seat has no lane of its own.
const noBriefLane = "seat \"brief-reviewer\" has no lane of its own and no available lane in its built-in order (pi/openai/gpt-6.2-sol: harness pi is not installed; claude/opus: harness claude is not installed; pi/zai/glm-5.3: harness pi is not installed): ask the user which lane it gets, then set it with \"anjir2 set seat.brief-reviewer.harness <name>\"; the brief round has no reviewer\n"

// rosterLane is one [[roster]] table of the project config.
func rosterLane(harness, model string) string {
	return fmt.Sprintf("\n[[roster]]\nharness = %q\nmodel = %q\n", harness, model)
}

// quotaScript writes a sh quota command whose body prints the remaining
// percent, and returns the quota_cmd value that runs it.
func quotaScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "quota.sh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return "sh " + path
}

// rosterRepo returns a committed repository whose project config has the
// given quota command and roster, plus an App wired to the fake herdr. Its
// notices go to stderr.
func rosterRepo(t *testing.T, quotaCmd, roster string, stderr io.Writer) (*app.App, *fakeHerdr, string) {
	t.Helper()
	isolateSessions(t)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nquota_cmd = %q\n%s",
		filepath.Join(t.TempDir(), "wt"), quotaCmd, roster)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.New(app.Opts{Stderr: io.Discard}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")
	f := &fakeHerdr{t: t, repo: repo}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true, HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	return a, f, repo
}

func TestRunRosterLaneSkippedByQuota(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `if [ "$ANJIR_LANE_HARNESS" = claude ]; then echo 5; else echo 80; fi`)
	a, f, repo := rosterRepo(t, quota, rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Roster", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if want := "skipped lane: claude/m1: 5 percent, under its ask line 10\n" + noBriefLane; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" || runs[0].Model != "m2" {
		t.Fatalf("runs = %+v, want one run on pi/m2", runs)
	}
}

// TestRunNoRosterLaneQualifiesAsksUser: when no roster lane is at or above its
// ask line, the run records one open decision and starts nothing (D-661 U2 a).
func TestRunNoRosterLaneQualifiesAsksUser(t *testing.T) {
	var stderr bytes.Buffer
	quota := quotaScript(t, `echo 5`)
	a, _, repo := rosterRepo(t, quota, rosterLane("claude", "m1"), &stderr)

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Roster", Prompt: "work"})
	if err == nil || !strings.Contains(err.Error(), "waiting on D-1") {
		t.Fatalf("Run error = %v, want the ask step naming D-1", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	ds, err := openLedger(t, repo).Decisions()
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || !ds[0].Open || !strings.HasPrefix(ds[0].Question, `quota: run "Roster":`) {
		t.Fatalf("decisions = %+v, want one open quota question of this run", ds)
	}
}

func TestRunReviewerFromRosterDiffersFromWorker(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+rosterLane("claude", "m1"), &stderr)
	work := workerCommitsAndReports(t, a, repo)
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks right\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	id, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Reviewed", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, TierReason: "security",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Role != "code-writer" || runs[1].Role != "code-reviewer" || runs[1].Harness != "claude" || runs[1].Model != "m1" {
		t.Fatalf("runs = %+v, want the writer and the reviewer on claude/m1, and no brief round (the brief-reviewer seat has no lane here)", runs)
	}
	events, err := openLedger(t, repo).Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var verdict, tier string
	for _, e := range events {
		switch e.Kind {
		case "verdict":
			verdict = e.Line
		case "tier":
			tier = e.Line
		}
	}
	if verdict != "VERDICT: OK" || tier != "security" {
		t.Fatalf("verdict = %q, tier = %q; want VERDICT: OK and security", verdict, tier)
	}
}

func TestRunReviewerFlagsNeedReviewedTier(t *testing.T) {
	a, _, repo := readyRepo(t)
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "One", Prompt: "work", Harness: "pi",
		Reviewer: flow.Lane{Harness: "claude"},
	})
	if err == nil || !strings.Contains(err.Error(), "need the reviewed or spec tier") {
		t.Fatalf("Run error = %v, want reviewer flags need the reviewed or spec tier", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

func TestRunSameWorkerAndReviewerRefused(t *testing.T) {
	a, _, repo := readyRepo(t)
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Same", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, TierReason: "security",
		Reviewer: flow.Lane{Harness: "pi", Model: "m2"},
	})
	// The same model is refused before the flow starts, by resolveRequest.
	if err == nil || !strings.Contains(err.Error(), "reviewed needs a reviewer on a different model than the writer (pi/m2)") {
		t.Fatalf("Run error = %v, want the reviewer on a different model message", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

func TestRunReviewedWithoutReviewerLaneRefused(t *testing.T) {
	a, _, repo := readyRepo(t)
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "No reviewer", Prompt: "work", Harness: "pi",
		Tier: flow.TierReviewed, TierReason: "security",
	})
	if err == nil || !strings.Contains(err.Error(), "reviewed tier needs a reviewer") {
		t.Fatalf("Run error = %v, want reviewed tier needs a reviewer", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

func TestRunRosterLaneSuppliesEffortAndDiffersByModel(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+"effort = \"zz-roster-effort\"\n"+rosterLane("pi", "m3"), &stderr)
	// The roster's worker lane is pi/m2 and supplies its effort; the reviewer
	// must be pi/m3, the first lane that differs by model alone.
	work := workerCommitsAndReports(t, a, repo)
	var workerCmd string
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			workerCmd = cmd
			work(cwd, cmd)
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
		if !strings.Contains(cmd, "m3") {
			t.Errorf("reviewer command lacks its model m3: %s", cmd)
		}
	}
	id, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Effort", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(workerCmd, "zz-roster-effort") {
		t.Errorf("worker command lacks the roster effort: %s", workerCmd)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Model != "m2" || runs[1].Model != "m3" {
		t.Fatalf("runs = %+v, want the writer m2 and the reviewer m3, and no brief round (no brief-reviewer lane here)", runs)
	}
}

func TestRunReviewedNamesWorkerWithModel(t *testing.T) {
	a, _, repo := readyRepo(t)
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "No reviewer", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, TierReason: "security",
	})
	if err == nil || !strings.Contains(err.Error(), "differs from pi/m2") {
		t.Fatalf("Run error = %v, want it to name the worker pi/m2", err)
	}
}

// TestRunActorSettingWinsOverFile tests that the ledger setting seat.code-writer.actor
// wins over the [seats.code-writer] actor from the file.
func TestRunActorSettingWinsOverFile(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `echo 80`)
	// File says Opick, but setting says Sule
	a, f, repo := rosterRepo(t, quota, rosterLane("pi", "m2")+
		"\n[[actors]]\nname = \"Opick\"\nmodel = \"m1\"\nworkstations = [\"pi\"]\n"+
		"\n[[actors]]\nname = \"Sule\"\nmodel = \"m2\"\nworkstations = [\"pi\"]\n"+
		"\n[seats.code-writer]\nactor = \"Opick\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	// Set the ledger setting to override the file
	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-writer.actor", "Sule"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	l.Close()

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Actor", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	// The actor should be Sule (from setting), not Opick (from file)
	// And the model should be m2 (Sule's model)
	if runs[0].Actor.Valid && runs[0].Actor.String != "Sule" {
		t.Errorf("run actor = %q, want Sule (setting wins over file)", runs[0].Actor.String)
	}
	if !runs[0].Actor.Valid {
		t.Errorf("run actor is null, want Sule (setting wins over file)")
	}
	if runs[0].Model != "m2" {
		t.Errorf("run model = %q, want m2 (Sule's model)", runs[0].Model)
	}
}

// TestRunReviewerActorSettingWinsOverFile tests that the ledger setting
// seat.code-reviewer.actor wins over the [seats.code-reviewer] actor of the
// file, and that the chosen reviewer lane is the setting actor's lane.
func TestRunReviewerActorSettingWinsOverFile(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `echo 80`)
	a, f, repo := rosterRepo(t, quota, rosterLane("pi", "m2")+
		"\n[[actors]]\nname = \"Opick\"\nmodel = \"rev-opick\"\nworkstations = [\"claude\"]\n"+
		"\n[[actors]]\nname = \"Sule\"\nmodel = \"rev-sule\"\nworkstations = [\"codex\"]\n"+
		"\n[seats.code-reviewer]\nactor = \"Opick\"\n", &stderr)
	work := workerCommitsAndReports(t, a, repo)
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks right\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-reviewer.actor", "Sule"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	l.Close()

	id, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Reviewer actor", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, TierReason: "security",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Role != "code-writer" {
		t.Fatalf("runs = %+v, want the worker and the reviewer, and no brief round (no brief-reviewer lane here)", runs)
	}
	rev := runs[1]
	if rev.Role != "code-reviewer" || rev.Harness != "codex" || rev.Model != "rev-sule" {
		t.Errorf("reviewer lane = %s/%s, want codex/rev-sule (the setting actor's lane)", rev.Harness, rev.Model)
	}
	if !rev.Actor.Valid || rev.Actor.String != "Sule" {
		t.Errorf("reviewer actor = %v, want Sule (setting wins over file)", rev.Actor)
	}
}

// TestRunActorModelAndWorkstationSelection tests that the actor's model is used
// and the first qualifying workstation is chosen, falling back to the second when
// the first is over threshold.
func TestRunActorModelAndWorkstationSelection(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	// First workstation over threshold, second qualifies
	quota := quotaScript(t, `if [ "$ANJIR_LANE_HARNESS" = codex ]; then echo 5; else echo 80; fi`)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\neffort = \"high\"\nworkstations = [\"codex\", \"pi\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Actor", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	// Should pick pi (second workstation) because codex is under threshold
	if runs[0].Harness != "pi" {
		t.Errorf("harness = %q, want pi (first workstation codex was under quota)", runs[0].Harness)
	}
	if runs[0].Model != "gpt-6.1-sol" {
		t.Errorf("model = %q, want gpt-6.1-sol (actor's model)", runs[0].Model)
	}
	if !runs[0].Actor.Valid || runs[0].Actor.String != "Sule" {
		t.Errorf("actor = %v, want Sule", runs[0].Actor)
	}
}

// TestRunActorWorkstationQuotaCheckUsesTheRunModel tests that the quota check
// of the actor's workstations is done for the model the run will really use: a
// seat.model override beats the actor's model, so the first workstation is
// rejected for the override model, not for the actor's own model. With no
// override the check keeps using the actor's model.
func TestRunActorWorkstationQuotaCheckUsesTheRunModel(t *testing.T) {
	testenv.TempDir(t)
	const (
		actorModel    = "gpt-6.1-sol"
		overrideModel = "override-model"
	)
	cases := []struct {
		name      string
		setting   string
		quota     string
		wantModel string
		wantActor string
	}{
		{
			name:    "a seat.model override decides the quota check model",
			setting: overrideModel,
			// The first workstation is over threshold for the override model
			// only; with the actor's model it would qualify.
			quota:     fmt.Sprintf(`if [ "$ANJIR_LANE_HARNESS" = codex ] && [ "$ANJIR_LANE_MODEL" = %q ]; then echo 5; else echo 80; fi`, overrideModel),
			wantModel: overrideModel,
			wantActor: "",
		},
		{
			name:      "no override checks the actor's model",
			quota:     fmt.Sprintf(`if [ "$ANJIR_LANE_HARNESS" = codex ] && [ "$ANJIR_LANE_MODEL" = %q ]; then echo 5; else echo 80; fi`, actorModel),
			wantModel: actorModel,
			wantActor: "Sule",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isolateSessions(t)
			var stderr bytes.Buffer
			a, f, repo := rosterRepo(t, quotaScript(t, c.quota),
				rosterLane("pi", "m2")+
					"\n[[actors]]\nname = \"Sule\"\nmodel = \""+actorModel+"\"\nworkstations = [\"codex\", \"pi\"]\n"+
					"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)
			f.onRun = workerCommitsAndReports(t, a, repo)
			if c.setting != "" {
				l := openLedger(t, repo)
				if err := l.SetSetting("seat.code-writer.model", c.setting); err != nil {
					t.Fatalf("SetSetting: %v", err)
				}
				l.Close()
			}

			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Model", Prompt: "work"})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			runs, err := openLedger(t, repo).Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 1 {
				t.Fatalf("runs = %+v, want one run", runs)
			}
			if runs[0].Harness != "pi" {
				t.Errorf("harness = %q, want pi (codex was over threshold for %s)", runs[0].Harness, c.wantModel)
			}
			if runs[0].Model != c.wantModel {
				t.Errorf("model = %q, want %q", runs[0].Model, c.wantModel)
			}
			gotActor := ""
			if runs[0].Actor.Valid {
				gotActor = runs[0].Actor.String
			}
			if gotActor != c.wantActor {
				t.Errorf("actor = %q, want %q", gotActor, c.wantActor)
			}
		})
	}
}

// TestRunActorNoWorkstationQualifies tests that an error is returned when no
// workstation of the actor passes the quota check.
func TestRunActorNoWorkstationQualifies(t *testing.T) {
	isolateSessions(t)
	quota := quotaScript(t, `echo 5`)
	var stderr bytes.Buffer
	a, _, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\nworkstations = [\"codex\", \"pi\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Actor", Prompt: "work"})
	if err == nil || !strings.Contains(err.Error(), `actor "Sule"`) {
		t.Fatalf("Run error = %v, want actor Sule error", err)
	}
}

// TestRunSeatSettingHarnessWinsOverActor tests that explicit seat.* settings
// win over the actor's values.
func TestRunSeatSettingHarnessWinsOverActor(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `echo 80`)
	a, f, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\neffort = \"high\"\nworkstations = [\"codex\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	// Set ledger settings to override actor
	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-writer.harness", "pi"); err != nil {
		t.Fatalf("SetSetting harness: %v", err)
	}
	if err := l.SetSetting("seat.code-writer.model", "m2"); err != nil {
		t.Fatalf("SetSetting model: %v", err)
	}
	if err := l.SetSetting("seat.code-writer.effort", "low"); err != nil {
		t.Fatalf("SetSetting effort: %v", err)
	}
	l.Close()

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Seat", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	// Settings win over actor
	if runs[0].Harness != "pi" {
		t.Errorf("harness = %q, want pi (seat setting)", runs[0].Harness)
	}
	if runs[0].Model != "m2" {
		t.Errorf("model = %q, want m2 (seat setting, not actor's gpt-6.1-sol)", runs[0].Model)
	}
	// Actor is not recorded because model differs from actor's model
	if runs[0].Actor.Valid && runs[0].Actor.String != "" {
		t.Errorf("actor = %q, want empty (model differs from actor's)", runs[0].Actor.String)
	}
}

// TestRunEmptyActorEffortFallsBackToSeatEffort tests that when actor effort is empty,
// the seat effort is used for the quota check. The quota fake records the effort
// and model of every candidate it is asked about.
func TestRunEmptyActorEffortFallsBackToSeatEffort(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	record := filepath.Join(t.TempDir(), "candidates")
	quota := quotaScript(t, fmt.Sprintf(`echo "$ANJIR_LANE_HARNESS $ANJIR_LANE_MODEL $ANJIR_LANE_EFFORT" >> %q; echo 80`, record))
	a, f, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\nworkstations = [\"pi\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\neffort = \"seat-effort\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Effort", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	if runs[0].Harness != "pi" {
		t.Errorf("harness = %q, want pi", runs[0].Harness)
	}
	// The actor effort is empty, so the quota check must see the seat effort.
	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("read quota candidates: %v", err)
	}
	if want := "pi gpt-6.1-sol seat-effort\n"; string(got) != want {
		t.Errorf("quota candidates = %q, want %q", got, want)
	}
}

// TestRunUnknownSeatActorIsError tests that referencing an unknown actor is an error.
// This error happens at config load time (during Init).
func TestRunUnknownSeatActorIsError(t *testing.T) {
	isolateSessions(t)
	quota := quotaScript(t, `echo 80`)
	// rosterRepo will fail at Init when the config has an unknown actor reference
	// We need to test this differently - by checking that Init fails
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nquota_cmd = %q\n%s\n[seats.code-writer]\nactor = \"Unknown\"\n",
		filepath.Join(t.TempDir(), "wt"), quota, rosterLane("pi", "m2"))
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := app.New(app.Opts{Stderr: io.Discard}).Init(repo, nil)
	if err == nil || !strings.Contains(err.Error(), `references unknown actor`) {
		t.Fatalf("Init error = %v, want references unknown actor", err)
	}
}

// TestRunUnknownSeatWithActorIsError tests that an unknown seat name with an actor is an error.
// This error happens at config load time (during Init).
func TestRunUnknownSeatWithActorIsError(t *testing.T) {
	isolateSessions(t)
	quota := quotaScript(t, `echo 80`)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nquota_cmd = %q\n%s\n[[actors]]\nname = \"Sule\"\nmodel = \"m\"\nworkstations = [\"pi\"]\n[seats.not-a-seat]\nactor = \"Sule\"\n",
		filepath.Join(t.TempDir(), "wt"), quota, rosterLane("pi", "m2"))
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := app.New(app.Opts{Stderr: io.Discard}).Init(repo, nil)
	if err == nil || !strings.Contains(err.Error(), `unknown seat`) {
		t.Fatalf("Init error = %v, want unknown seat", err)
	}
}

// TestRunNoActorUsesLaneResolution tests that with no actor configured, the lane
// resolution is unchanged.
func TestRunNoActorUsesLaneResolution(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `if [ "$ANJIR_LANE_HARNESS" = claude ]; then echo 5; else echo 80; fi`)
	a, f, repo := rosterRepo(t, quota, rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "NoActor", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" || runs[0].Model != "m2" {
		t.Fatalf("runs = %+v, want pi/m2 (no actor, roster resolution)", runs)
	}
	if runs[0].Actor.Valid && runs[0].Actor.String != "" {
		t.Errorf("actor = %q, want empty (no actor configured)", runs[0].Actor.String)
	}
}

// TestRunActorPicksFirstQualifyingWorkstation tests that when multiple
// workstations qualify, the first one is picked.
func TestRunActorPicksFirstQualifyingWorkstation(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	// Both workstations qualify
	quota := quotaScript(t, `echo 80`)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\neffort = \"high\"\nworkstations = [\"codex\", \"pi\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Actor", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	// Should pick codex (first workstation) because both qualify
	if runs[0].Harness != "codex" {
		t.Errorf("harness = %q, want codex (first qualifying workstation)", runs[0].Harness)
	}
	if runs[0].Model != "gpt-6.1-sol" {
		t.Errorf("model = %q, want gpt-6.1-sol (actor's model)", runs[0].Model)
	}
	if !runs[0].Actor.Valid || runs[0].Actor.String != "Sule" {
		t.Errorf("actor = %v, want Sule", runs[0].Actor)
	}
}

// TestRunSeatEffortSettingWinsOverActorEffort tests that seat.code-writer.effort
// setting wins over actor's effort for the quota check.
func TestRunSeatEffortSettingWinsOverActorEffort(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	// Quota script checks the effort via ANJIR_LANE_EFFORT
	// Actor has high effort, but setting says low
	quota := quotaScript(t, `if [ "$ANJIR_LANE_EFFORT" = "low" ]; then echo 80; else echo 5; fi`)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, quota,
		rosterLane("pi", "m2")+
			"\n[[actors]]\nname = \"Sule\"\nmodel = \"gpt-6.1-sol\"\neffort = \"high\"\nworkstations = [\"pi\"]\n"+
			"\n[seats.code-writer]\nactor = \"Sule\"\n", &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	// Set seat.effort to low, which should win over actor's high effort
	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-writer.effort", "low"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	l.Close()

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Effort", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v, want one run", runs)
	}
	// Should pass quota because setting effort (low) is used
	if runs[0].Harness != "pi" {
		t.Errorf("harness = %q, want pi", runs[0].Harness)
	}
}

// TestRunUnknownActorViaSettingsIsError tests that an unknown actor
// referenced via ledger settings is an error.
func TestRunUnknownActorViaSettingsIsError(t *testing.T) {
	isolateSessions(t)
	quota := quotaScript(t, `echo 80`)
	var stderr bytes.Buffer
	a, _, repo := rosterRepo(t, quota, rosterLane("pi", "m2"), &stderr)

	// Set seat.actor to unknown actor via settings
	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-writer.actor", "UnknownActor"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	l.Close()

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Unknown", Prompt: "work"})
	if err == nil {
		t.Fatal("Run error = nil, want references unknown actor")
	}
	for _, want := range []string{"code-writer", "UnknownActor"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Run error = %q, want it to name %q", err, want)
		}
	}
}

// allDayWindow returns a not_during window that contains the current time: a
// fixed offset puts now at 12:00 local, inside 00:00-23:59.
func allDayWindow(t *testing.T) string {
	t.Helper()
	now := time.Now().UTC()
	off := 12*time.Hour - time.Duration(now.Hour())*time.Hour - time.Duration(now.Minute())*time.Minute
	for off >= 12*time.Hour {
		off -= 24 * time.Hour
	}
	for off < -12*time.Hour {
		off += 24 * time.Hour
	}
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("Sun-Sat 00:00-23:59 %s%02d:%02d", sign, int(off/time.Hour), int(off%time.Hour/time.Minute))
}

func TestLaunchRefusesWriterModelOff(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	win := allDayWindow(t)
	models := fmt.Sprintf("\n[models.\"m1\"]\nnot_during = [%q]\n", win)
	a, _, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2")+models, &stderr)

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Off", Prompt: "work", Harness: "claude", Model: "m1"})
	if err == nil || !strings.Contains(err.Error(), "model m1 is not used during "+win) {
		t.Fatalf("Run error = %v, want the not_during refusal", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

func TestLaunchRefusesReviewerModelOff(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	win := allDayWindow(t)
	models := fmt.Sprintf("\n[models.\"m1\"]\nnot_during = [%q]\n", win)
	a, _, repo := rosterRepo(t, "", models, &stderr)

	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Off reviewer", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, Reviewer: flow.Lane{Harness: "claude", Model: "m1"},
	})
	if err == nil || !strings.Contains(err.Error(), "model m1 is not used during "+win) {
		t.Fatalf("Run error = %v, want the not_during refusal", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

func TestRosterPickSkipsModelOff(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	win := allDayWindow(t)
	models := fmt.Sprintf("\n[models.\"m1\"]\nnot_during = [%q]\n", win)
	a, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2")+models, &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Roster", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if want := "skipped lane: claude/m1: not during " + win + "\n" + noBriefLane; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" || runs[0].Model != "m2" {
		t.Fatalf("runs = %+v, want one run on pi/m2", runs)
	}
}
