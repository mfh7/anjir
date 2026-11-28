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

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeQuota is a quota reader with a fixed percent per "harness/model" lane.
// A lane missing from the table reads 0 percent.
type fakeQuota struct {
	percent map[string]int
}

func (f fakeQuota) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	return quota.Reading{Percent: f.percent[lane.Harness+"/"+lane.Model]}, true, nil
}

// quotaRepo returns a committed repository whose project config sets a roster
// and no quota command, plus an App whose whole lane check is the given reader.
func quotaRepo(t *testing.T, roster string, r quota.Reader, stderr io.Writer) (*app.App, *fakeHerdr, string) {
	t.Helper()
	isolateSessions(t)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\n%s", filepath.Join(t.TempDir(), "wt"), roster)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.New(app.Opts{Stderr: io.Discard}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")
	f := &fakeHerdr{t: t, repo: repo}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: stderr, SkipOverrideGuard: true,
		HarnessOverrides: filepath.Join(t.TempDir(), "none.toml"), Quota: r})
	return a, f, repo
}

// TestRunRosterQuotaUnreadableLaunches: a quota read that fails no longer
// refuses the launch. The lane is taken, with one warning line.
func TestRunRosterQuotaUnreadableLaunches(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	quota := quotaScript(t, `exit 1`)
	a, f, repo := rosterRepo(t, quota, rosterLane("claude", "m1"), &stderr)
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Roster", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := strings.Count(stderr.String(), "quota unreadable, launching anyway"); got != 1 {
		t.Fatalf("stderr = %q, want one unreadable-quota warning", stderr.String())
	}
	if !strings.HasPrefix(stderr.String(), "warning: claude/m1: quota unreadable, launching anyway: ") {
		t.Fatalf("stderr = %q, want the warning to name claude/m1", stderr.String())
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "claude" || runs[0].Model != "m1" {
		t.Fatalf("runs = %+v, want one run on claude/m1", runs)
	}
}

// TestRunOptsQuotaReaderWins: a reader in Opts replaces the project's quota
// command, and the lane it skips is reported with today's text.
func TestRunOptsQuotaReaderWins(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	r := fakeQuota{percent: map[string]int{"claude/m1": 5, "pi/m2": 80}}
	a, f, repo := quotaRepo(t, rosterLane("claude", "m1")+rosterLane("pi", "m2"), r, &stderr)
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
