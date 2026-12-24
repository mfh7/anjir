package app_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

const briefBlock = "the brief is unclear\nVERDICT: blocking: the brief is unclear"

var draftPathRef = regexp.MustCompile(`write the corrected brief to ([^\n]+)\.\n`)

func fixRunRepo(t *testing.T) (*app.App, *fakeHerdr, string) {
	t.Helper()
	isolateSessions(t)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`test_cmd = "true"
worktrees_dir = %q

[[roster]]
harness = "pi"
model = "m-worker"

[seats.brief-reviewer]
harness = "claude"
model = "m-rev"

[seats.brief-writer]
harness = "pi"
model = "m-fix"
`, filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.New(app.Opts{}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := app.New(app.Opts{}).Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")
	f := &fakeHerdr{t: t, repo: repo}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, SkipOverrideGuard: true,
		NoBoard: true, NoWatchdog: true, NoNotify: true, Stderr: io.Discard,
		LookPath: func(string) (string, error) { return "/bin/true", nil }})
	return a, f, repo
}

func TestRunCorrectsBlockedBrief(t *testing.T) {
	a, f, repo := fixRunRepo(t)
	oldText := "fix x without a timeout\n"
	draft := "fix x without a timeout\nadd a timeout test\n"
	reviews := 0
	var draftPath, writerCmd string
	work := workerCommitsAndReports(t, a, repo)
	f.onRun = func(cwd, cmd string) {
		switch {
		case strings.Contains(cmd, "read-only reviewer"):
			verdict := briefBlock
			if reviews > 0 {
				verdict = briefOK
			}
			reviews++
			m := reportRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("brief reviewer command has no report instruction: %s", cmd)
			}
			if err := a.ReportWithRole(repo, m[1], "reviewer", verdict); err != nil {
				t.Fatalf("brief reviewer report: %v", err)
			}
		case strings.Contains(cmd, "the brief review blocked this brief"):
			m := draftPathRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("corrector command names no draft path: %s", cmd)
			}
			draftPath = m[1]
			if err := os.WriteFile(draftPath, []byte(draft), 0o600); err != nil {
				t.Fatalf("write corrected draft: %v", err)
			}
			m = reportRef.FindStringSubmatch(cmd)
			if m == nil {
				t.Fatalf("corrector command has no report instruction: %s", cmd)
			}
			if err := a.ReportWithRole(repo, m[1], "", "wrote the corrected brief"); err != nil {
				t.Fatalf("corrector report: %v", err)
			}
		default:
			writerCmd = cmd
			work(cwd, cmd)
		}
	}

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Fix timeout", Prompt: oldText})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id == "" {
		t.Fatal("Run returned no task id")
	}
	if reviews != 2 {
		t.Fatalf("brief reviews = %d, want the blocking round and the check of the correction", reviews)
	}
	if draftPath == "" || !strings.HasSuffix(draftPath, "brief.md") {
		t.Fatalf("draft path = %q, want the corrector's brief.md", draftPath)
	}
	if !strings.Contains(writerCmd, "add a timeout test") {
		t.Fatalf("writer prompt lacks the corrected brief:\n%s", writerCmd)
	}
	stored := briefStored(t, repo, id)
	if stored.Prompt != strings.TrimRight(draft, "\n") {
		t.Fatalf("stored Prompt = %q, want the corrected brief", stored.Prompt)
	}
	if stored.BriefOriginal != oldText {
		t.Fatalf("stored BriefOriginal = %q, want %q", stored.BriefOriginal, oldText)
	}
}
