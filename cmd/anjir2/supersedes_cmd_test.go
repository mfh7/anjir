package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestRunSupersedesReachesApp: --supersedes reaches app.Run as the request's
// link, also with --brief-fixed naming the same task.
func TestRunSupersedesReachesApp(t *testing.T) {
	f := withRunApp(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)

	if err := cmdRun(context.Background(), []string{"build it", "--supersedes", "T-3"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if f.req.Supersedes != "T-3" {
		t.Fatalf("Supersedes = %q, want T-3", f.req.Supersedes)
	}
	if err := cmdRun(context.Background(), []string{"build it", "--supersedes", "T-3", "--brief-fixed", "T-3"}); err != nil {
		t.Fatalf("cmdRun with the same task twice: %v", err)
	}
	if f.req.Supersedes != "T-3" || f.req.BriefFixed != "T-3" {
		t.Fatalf("Supersedes = %q, BriefFixed = %q; want T-3 for both", f.req.Supersedes, f.req.BriefFixed)
	}
}

// TestSupersedesWithOtherBriefFixedRefused: run refuses --supersedes and
// --brief-fixed that name different tasks before any App runs.
func TestSupersedesWithOtherBriefFixedRefused(t *testing.T) {
	f := withRunApp(t)
	briefRepo(t)
	if got := runErrText(t, "work", "--supersedes", "T-1", "--brief-fixed", "T-2"); got != supersedesWithFixed {
		t.Fatalf("run error = %q, want %q", got, supersedesWithFixed)
	}
	if f.req.Prompt != "" {
		t.Fatalf("the App ran with %+v", f.req)
	}
}

// TestBriefCheckReportsSupersedesWithFixed: a brief check reports the same
// refusal as a finding.
func TestBriefCheckReportsSupersedesWithFixed(t *testing.T) {
	briefRepo(t)
	line := "```\n" + `anjir2 run "$(cat ` + filepath.Join(t.TempDir(), "t.md") + `)" --scope a.go --supersedes T-1 --brief-fixed T-2` + "\n```\n"
	path := writeBrief(t, briefQuestions+line)
	code, out, _ := executeBoth(t, "brief", "check", path)
	if code != 1 || !slices.Contains(findingLines(out), supersedesWithFixed) {
		t.Fatalf("exit %d, findings %q, want %q", code, findingLines(out), supersedesWithFixed)
	}
}

// TestBriefReviewArgsDropSupersedes: the review's brief-only run leaves out
// --supersedes; the link belongs to the real launch.
func TestBriefReviewArgsDropSupersedes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "brief.md")
	got, err := briefReviewArgs([]string{"$(cat " + filepath.ToSlash(path) + ")", "--scope", "a.go", "--supersedes", "T-2"}, path, "the brief")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--scope=a.go", "--brief-only", "--no-board", "--no-watchdog", "--no-notify", "--", "the brief"}
	if !slices.Equal(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestUsageNamesSupersedes(t *testing.T) {
	for _, want := range []string{
		"                             --supersedes T-n  the stopped task this run replaces (anjir2 show prints\n",
		"                             Supersedes: T-n); --brief-fixed T-n sets the same link\n",
	} {
		if strings.Count(usage, want) != 1 {
			t.Errorf("usage has %d of %q, want 1", strings.Count(usage, want), want)
		}
	}
	if !strings.Contains(runUsageLine, "[--brief-fixed T-n] [--supersedes T-n] [--brief-only]") {
		t.Errorf("run usage line = %q, want [--supersedes T-n] after [--brief-fixed T-n]", runUsageLine)
	}
}
