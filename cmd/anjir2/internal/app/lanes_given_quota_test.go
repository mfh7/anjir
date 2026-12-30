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
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// quotaRead is a fake quota reader keyed by "harness/model": the percent a lane
// has, the lanes whose read fails, and how often each lane was read.
type quotaRead struct {
	percent map[string]int
	fails   map[string]error
	reads   map[string]int
}

func newQuotaRead(percent map[string]int, fails map[string]error) *quotaRead {
	return &quotaRead{percent: percent, fails: fails, reads: map[string]int{}}
}

func (q *quotaRead) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	key := lane.Harness + "/" + lane.Model
	q.reads[key]++
	if err, ok := q.fails[key]; ok {
		return quota.Reading{}, true, err
	}
	p, ok := q.percent[key]
	if !ok {
		return quota.Reading{}, false, nil
	}
	return quota.Reading{Percent: p}, true, nil
}

// quotaApp is rosterRepo's App with q as Opts.Quota, in place of the project's
// quota_cmd.
func quotaApp(t *testing.T, f *fakeHerdr, stderr io.Writer, q quota.Reader) *app.App {
	t.Helper()
	return app.New(app.Opts{
		Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), Quota: q,
	})
}

// TestRunFlagWriterAtZeroFallsBack: a writer lane given by a flag with no quota
// left is replaced by the first roster lane that has quota, with one notice.
func TestRunFlagWriterAtZeroFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 80}, nil))
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Zero", Prompt: "work", Harness: "claude", Model: "m1"})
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
	if want := "quota: claude/m1 has 0 percent left; falling back in roster order to pi/m2\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunSettingWriterAtZeroFallsBack: a writer lane from a ledger setting with
// no quota left falls back the same way.
func TestRunSettingWriterAtZeroFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 80}, nil))
	f.onRun = workerCommitsAndReports(t, a, repo)

	l := openLedger(t, repo)
	if err := l.SetSetting("seat.code-writer.harness", "claude"); err != nil {
		t.Fatalf("SetSetting harness: %v", err)
	}
	if err := l.SetSetting("seat.code-writer.model", "m1"); err != nil {
		t.Fatalf("SetSetting model: %v", err)
	}
	l.Close()

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Setting", Prompt: "work"})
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
	if want := "quota: claude/m1 has 0 percent left; falling back in roster order to pi/m2\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunFlagWriterAtZeroNoFallbackRefuses: a given lane with no quota left and
// no roster lane left refuses the launch before a task is recorded.
func TestRunFlagWriterAtZeroNoFallbackRefuses(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0}, nil))

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Zero", Prompt: "work", Harness: "claude", Model: "m1"})
	if err == nil || !strings.Contains(err.Error(), "quota: claude/m1 has 0 percent left and no roster lane to fall back to") {
		t.Fatalf("Run error = %v, want the no-fallback refusal", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}

// TestRunFlagWriterUnderAskLineFallsBack: a given lane above zero but under
// its ask line falls back to the roster lane at or above its line (D-405 b).
func TestRunFlagWriterUnderAskLineFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 5, "pi/m2": 80}, nil))
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Low", Prompt: "work", Harness: "claude", Model: "m1"})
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
	if want := "quota: claude/m1 has 5 percent left, under its ask line 10; falling back in roster order to pi/m2\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunFlagWriterUnreadableWarns: a given lane whose read fails launches with
// one warning line (D-395 a).
func TestRunFlagWriterUnreadableWarns(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(nil, map[string]error{"claude/m1": errors.New("boom")}))
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Blind", Prompt: "work", Harness: "claude", Model: "m1"})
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
	if want := "warning: claude/m1: quota unreadable, launching anyway: boom\n" + noBriefLane; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunReviewerAtZeroFallsBack: a reviewer lane given by flags with no quota
// left falls back to a roster lane with quota.
func TestRunReviewerAtZeroFallsBack(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1")+rosterLane("pi", "m2")+rosterLane("codex", "m3"), &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 80, "pi/m2": 0, "codex/m3": 80}, nil))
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

	passBrief(t, repo, "work")
	id, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Reviewer", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
		Reviewer: flow.Lane{Harness: "pi", Model: "m2"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	led := openLedger(t, repo)
	runs, err := led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, run := range runs {
		if run.Role != "code-reviewer" {
			continue
		}
		found = true
		if run.Harness != "codex" || run.Model != "m3" {
			t.Fatalf("reviewer run = %s/%s, want codex/m3", run.Harness, run.Model)
		}
	}
	if !found {
		t.Fatalf("runs = %+v, want a code-reviewer run", runs)
	}
	if want := "quota: pi/m2 has 0 percent left; falling back in roster order to codex/m3\n"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestRunPickedLaneReadOnce: the lane the roster pick takes is read once, not
// again as a given lane.
func TestRunPickedLaneReadOnce(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	_, f, repo := rosterRepo(t, "", rosterLane("claude", "m1"), &stderr)
	q := newQuotaRead(map[string]int{"claude/m1": 80}, nil)
	a := quotaApp(t, f, &stderr, q)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Once", Prompt: "work"})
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
	if got := q.reads["claude/m1"]; got != 1 {
		t.Errorf("claude/m1 read %d times, want once", got)
	}
}
