package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// Tests run against real git repositories, so they must not see the
// machine's global or system git config: a global ignore could hide the
// untracked ledger, and a signing policy could break commits.
// noRealHerdr is a herdr binary that does not exist. Tests hand App a fake Runner; if a bug (or a mutation
// run) ever bypassed it, the real herdr would open panes on the developer machine, so the fallback binary
// must fail instead.
const noRealHerdr = "/nonexistent/anjir2-tests-must-not-run-herdr"

func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
}

// git runs a git command in dir and fails the test on error.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitFails reports whether the git command fails, without fataling.
func gitFails(t *testing.T, dir string, args ...string) bool {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd.Run() != nil
}

// initRepo creates a real git repo with one commit on main, hermetic against
// the machine's git config.
func initRepo(t *testing.T) string {
	t.Helper()
	isolateGitConfig(t)
	// Tests do not run inside herdr. An ambient HERDR_PANE_ID (this machine's
	// herdr exports one) would make Run open a board pane and notify a manager
	// pane through the fake; board and notify tests set it on purpose.
	t.Setenv("HERDR_PANE_ID", "")
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "base.txt")
	git(t, dir, "commit", "-m", "base")
	return dir
}

// writeProject writes .anjir2/project.toml with a fixed test command and a
// worktrees directory inside the test's temp space (never the user's home).
func writeProject(t *testing.T, repo, testCmd, worktreesDir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("test_cmd = %q\nworktrees_dir = %q\n", testCmd, worktreesDir)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// commitAll commits everything not ignored, as a user does after init. Init
// leaves the repository clean, so the commit may have nothing to carry;
// --allow-empty keeps this step from failing on that.
func commitAll(t *testing.T, repo, message string) {
	t.Helper()
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "--allow-empty", "-m", message)
}

// readLines reads a file as trimmed lines.
func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// count returns how many lines equal want.
func count(lines []string, want string) int {
	n := 0
	for _, line := range lines {
		if line == want {
			n++
		}
	}
	return n
}

// reportRef finds the task ID in a launch command's report instruction.
var reportRef = regexp.MustCompile(`report (T-\d+)`)

// fakeHerdr stands in for the herdr CLI behind herdr.Client. pane split always
// fails (no live workspace), so the client falls back to tab create; the replies
// satisfy the layout reads that Rebalance and ClosePane make. onRun simulates the
// worker agent inside pane run, with the pane's cwd and the quoted command line;
// onPrompt simulates the worker's reaction to a follow-up prompt.
type fakeHerdr struct {
	t      *testing.T
	cwd    string
	runCmd string
	prompt string
	closed bool
	onRun  func(cwd, cmd string)
	// repo is the repository the fake's panes belong to: `pane get` reports it as
	// the cwd, so the owner check sees a pane of this repository.
	repo string
}

func (f *fakeHerdr) Run(_ context.Context, args ...string) (string, error) {
	f.t.Helper()
	switch {
	case len(args) >= 2 && args[0] == "pane" && args[1] == "split":
		return "", errors.New("no workspace to split")
	case len(args) >= 2 && args[0] == "tab" && args[1] == "create":
		for i, a := range args {
			if a == "--cwd" && i+1 < len(args) {
				f.cwd = args[i+1]
			}
		}
		return `{"result":{"root_pane":{"pane_id":"p1"}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "layout":
		return `{"result":{"layout":{"panes":[{"pane_id":"p1","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`, nil
	case len(args) >= 4 && args[0] == "pane" && args[1] == "run":
		f.runCmd = app.ExpandPromptFiles(args[3])
		if f.onRun != nil {
			f.onRun(f.cwd, f.runCmd)
		}
		return "", nil
	case len(args) >= 4 && args[0] == "agent" && args[1] == "prompt":
		f.prompt = args[3]
		return "", nil
	case len(args) >= 3 && args[0] == "agent" && args[1] == "wait":
		// The simulated worker is always alive, so the start confirmation succeeds.
		return `{"result":{"agent":{"agent_status":"working"}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "close":
		f.closed = true
		return "", nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","cwd":` + testenv.Quote(f.repo) + `}}}`, nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "read":
		// An empty Claude Code input line: the input guard lets a send through.
		return "❯ ", nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "read":
		return "❯ ", nil // an empty input line: the input guard lets a send through
	}
	return "", nil
}

// workerCommitsAndReports returns an onRun that acts like a real agent: it
// commits marker.txt in the worktree and files the task's report through the
// App, as the prompt instructs.
func workerCommitsAndReports(t *testing.T, a *app.App, repo string) func(cwd, cmd string) {
	return func(cwd, cmd string) {
		t.Helper()
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := os.WriteFile(filepath.Join(cwd, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, cwd, "add", "marker.txt")
		git(t, cwd, "commit", "-m", "worker: marker")
		if err := a.Report(repo, m[1], "done: added marker\nverify: project test"); err != nil {
			t.Fatalf("worker report: %v", err)
		}
	}
}

// readyRepo returns a ready repo (init done, watchdog off) and the App on the
// fake herdr.
func readyRepo(t *testing.T) (*app.App, *fakeHerdr, string) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	// A run starts a watchdog by itself; the flow tests turn it off, the watchdog tests on.
	if err := a.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")
	f := &fakeHerdr{t: t, repo: repo}
	return app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, SkipOverrideGuard: true}), f, repo
}

func openLedger(t *testing.T, repo string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// excludeFile returns the repository's shared exclude file, the one init
// writes.
func excludeFile(t *testing.T, repo string) string {
	t.Helper()
	common := git(t, repo, "rev-parse", "--git-common-dir")
	if !filepath.IsAbs(common) {
		common = filepath.Join(repo, common)
	}
	return filepath.Join(common, "info", "exclude")
}

func TestInitCreatesConfigAndIgnoresIdempotently(t *testing.T) {
	repo := initRepo(t)

	// Nothing is detectable and nothing exists: Init must ask exactly once.
	asks := 0
	a := app.New(app.Opts{})
	p, err := a.Init(repo, func(string) (string, error) {
		asks++
		return "make test", nil
	})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if asks != 1 {
		t.Fatalf("ask called %d times, want 1", asks)
	}
	if p.TestCmd != "make test" {
		t.Fatalf("test_cmd = %q, want make test", p.TestCmd)
	}
	// The ledger, the inbox, the gates and the untracked config land in the
	// shared exclude file; no .gitignore is created.
	exclude := excludeFile(t, repo)
	for _, line := range []string{".anjir2/ledger.db", ".anjir2/ledger.db-*", ".anjir2/inbox/", ".anjir2/gates/", ".anjir2/project.toml"} {
		if got := count(readLines(t, exclude), line); got != 1 {
			t.Fatalf("exclude has %q %d times, want 1", line, got)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf("Init created a .gitignore (stat err = %v)", err)
	}

	// A pre-existing .gitignore survives byte for byte.
	repo2 := initRepo(t)
	ignore := []byte("node_modules")
	if err := os.WriteFile(filepath.Join(repo2, ".gitignore"), ignore, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Init(repo2, func(string) (string, error) { return "make test", nil }); err != nil {
		t.Fatalf("Init: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(repo2, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, ignore) {
		t.Fatalf(".gitignore = %q after init, want %q", got, ignore)
	}

	// Init again: nothing changes, and the existing config is not rewritten.
	before, err := os.ReadFile(filepath.Join(repo, ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	excludeBefore, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Init(repo, func(string) (string, error) {
		t.Fatal("ask called on an initialized repo")
		return "", nil
	}); err != nil {
		t.Fatalf("second Init: %v", err)
	}
	after, _ := os.ReadFile(filepath.Join(repo, ".anjir2", "project.toml"))
	excludeAfter, _ := os.ReadFile(exclude)
	if string(before) != string(after) || !bytes.Equal(excludeBefore, excludeAfter) {
		t.Fatal("second Init changed files")
	}
}

// TestInitLeavesRepoClean: init in a repository with no .gitignore that has
// no other change leaves git status empty and prints no hint.
func TestInitLeavesRepoClean(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	var stderr bytes.Buffer
	if _, err := app.New(app.Opts{Stderr: &stderr}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if status := git(t, repo, "status", "--porcelain", "--untracked-files=all"); status != "" {
		t.Fatalf("status after init = %q, want clean", status)
	}
	if stderr.Len() != 0 {
		t.Fatalf("Init on a clean repo printed %q", stderr.String())
	}
}

// TestInitWritesExcludeOnce: a second init adds no duplicate line.
func TestInitWritesExcludeOnce(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{Stderr: &bytes.Buffer{}})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	exclude := excludeFile(t, repo)
	first, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("second Init: %v", err)
	}
	second, err := os.ReadFile(exclude)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("second Init changed the exclude file: %q, want %q", second, first)
	}
	for _, line := range []string{".anjir2/ledger.db", ".anjir2/project.toml"} {
		if got := count(readLines(t, exclude), line); got != 1 {
			t.Fatalf("exclude has %q %d times, want 1", line, got)
		}
	}
}

// TestInitKeepsTrackedProjectOutOfExclude: a tracked project.toml gets no
// exclude line, so the config stays shared with the worktrees.
func TestInitKeepsTrackedProjectOutOfExclude(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	git(t, repo, "add", ".anjir2/project.toml")
	if _, err := app.New(app.Opts{Stderr: &bytes.Buffer{}}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	lines := readLines(t, excludeFile(t, repo))
	if got := count(lines, ".anjir2/project.toml"); got != 0 {
		t.Fatalf("exclude has .anjir2/project.toml %d times for a tracked config, want 0: %v", got, lines)
	}
	for _, line := range []string{".anjir2/ledger.db", ".anjir2/ledger.db-*", ".anjir2/inbox/", ".anjir2/gates/"} {
		if got := count(lines, line); got != 1 {
			t.Fatalf("exclude has %q %d times, want 1", line, got)
		}
	}
}

// TestInitUsesCommonDirOfLinkedWorktree: init in a linked worktree writes the
// exclude file of the main checkout, which git shares with both trees.
func TestInitUsesCommonDirOfLinkedWorktree(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, repo, "worktree", "add", "-b", "linked", linked)
	if _, err := app.New(app.Opts{Stderr: &bytes.Buffer{}}).Init(linked, func(string) (string, error) { return "make test", nil }); err != nil {
		t.Fatalf("Init in a linked worktree: %v", err)
	}
	for _, line := range []string{".anjir2/ledger.db", ".anjir2/project.toml"} {
		if got := count(readLines(t, filepath.Join(repo, ".git", "info", "exclude")), line); got != 1 {
			t.Fatalf("the shared exclude has %q %d times, want 1", line, got)
		}
	}
	// The linked worktree's .git is a file pointing at the main checkout, so
	// only the shared exclude can keep it clean.
	if fi, err := os.Stat(filepath.Join(linked, ".git")); err != nil || fi.IsDir() {
		t.Fatalf("the linked worktree's .git is not the expected file: %v", err)
	}
	if status := git(t, linked, "status", "--porcelain", "--untracked-files=all"); status != "" {
		t.Fatalf("status in the linked worktree after init = %q, want clean", status)
	}
}

func TestReportThenShow(t *testing.T) {
	a, _, repo := readyRepo(t)
	wtDir := filepath.Join(t.TempDir(), "manual-wt")

	// A task exists and its run started, as flow leaves it mid-flight.
	l := openLedger(t, repo)
	id, err := l.NewTask("Add marker", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetBranch(id, "t/1-add-marker"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "worker", "pi", "test/model", "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "test", "pass: go test ./..."); err != nil {
		t.Fatal(err)
	}

	// The branch carries a commit, as a working worker's branch does.
	if err := gitx.AddWorktree(repo, wtDir, "t/1-add-marker", "main"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = gitx.RemoveWorktree(repo, wtDir, "t/1-add-marker") })
	if err := os.WriteFile(filepath.Join(wtDir, "marker.txt"), []byte("work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wtDir, "add", "marker.txt")
	git(t, wtDir, "commit", "-m", "worker: marker")

	if err := a.Report(repo, id, "done: added marker\nverify: project test"); err != nil {
		t.Fatalf("Report: %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range events {
		if ev.Kind == "report" {
			t.Fatalf("app.Report must not write a report event (flow does): %+v", ev)
		}
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2", "inbox", id))
	if err != nil || len(entries) == 0 {
		t.Fatalf("inbox report files: %v, %v", entries, err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	for _, want := range []string{
		"Task: T-1 — Add marker", "Status: working", "- worker pi / test/model",
		"Test result: pass", "Diffstat:", "1 file changed", "marker.txt",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Show output lacks %q:\n%s", want, out.String())
		}
	}

	// Errors: unknown task, empty report text.
	if err := a.Report(repo, "T-99", "done: nothing"); err == nil {
		t.Error("Report for unknown task succeeded")
	}
	if err := a.Report(repo, id, "   \n  "); err == nil {
		t.Error("Report with empty text succeeded")
	}
	const wantPlaceholder = `report: the text is the placeholder "<short summary>"; write what you did`
	for _, text := range []string{"<short summary>", "  <short summary>\n", "\t<short summary>"} {
		if err := a.Report(repo, id, text); err == nil || err.Error() != wantPlaceholder {
			t.Errorf("Report(%q) error = %v, want %q", text, err, wantPlaceholder)
		}
		if err := a.ReportWithRole(repo, id, "reviewer", text); err == nil || err.Error() != wantPlaceholder {
			t.Errorf("ReportWithRole(%q) error = %v, want %q", text, err, wantPlaceholder)
		}
	}
	if err := a.Report(repo, id, "done: <short summary> was a template"); err != nil {
		t.Errorf("Report with real text containing the placeholder: %v", err)
	}
}

func TestRunWithFakesLandsChange(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	a, f, repo := readyRepo(t)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.effort", "low"); err != nil {
		t.Fatal(err)
	}
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Fake change", Prompt: "add marker"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id != "T-1" {
		t.Fatalf("task id = %q, want T-1", id)
	}
	if got := git(t, repo, "log", "-1", "--pretty=%s"); got != "Fake change (T-1)" {
		t.Fatalf("land commit subject = %q", got)
	}
	data, err := os.ReadFile(filepath.Join(repo, "marker.txt"))
	if err != nil || string(data) != "worker work\n" {
		t.Fatalf("marker.txt on main: %q, %v", data, err)
	}
	if !gitFails(t, repo, "rev-parse", "--verify", "--quiet", "refs/heads/t/1-fake-change") {
		t.Error("task branch still exists after landing")
	}
	wantDir := filepath.Join(t.TempDir(), "wt", "T-1")
	if _, err := os.Stat(wantDir); !os.IsNotExist(err) {
		t.Errorf("worktree still present: %v", err)
	}
	if !f.closed {
		t.Error("pane not closed")
	}

	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Errorf("status = %q, want done", task.Status)
	}
	if task.Branch != "t/1-fake-change" {
		t.Errorf("branch = %q, want t/1-fake-change", task.Branch)
	}
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "done" || runs[0].Harness != "pi" || runs[0].Model != "test/model" {
		t.Fatalf("runs = %+v", runs)
	}

	// The settings reached the launch: the model shows up in the command.
	if !strings.Contains(f.runCmd, "test/model") {
		t.Errorf("launch command lacks the model: %s", f.runCmd)
	}

	// Show on a landed task: the branch is gone, and the diffstat stored
	// before landing is what the summary prints.
	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "Diffstat:\nmarker.txt | 1 +\n 1 file changed, 1 insertion(+)") {
		t.Errorf("Show lacks the stored diffstat after landing:\n%s", out.String())
	}
}

func TestRunWithoutHarnessSettingAsksToSetOne(t *testing.T) {
	a, _, repo := readyRepo(t)

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Title", Prompt: "prompt"})
	if err == nil {
		t.Fatal("Run without a harness succeeded")
	}
	for _, want := range []string{"worker.harness", "anjir2 set"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err.Error(), want)
		}
	}
	tasks, err := a.List(repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks = %+v, want none", tasks)
	}
}

func TestRunRequestOverridesSettings(t *testing.T) {
	testenv.TempDir(t)
	a, f, repo := readyRepo(t)
	if err := a.Set(repo, "worker.harness", "claude"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatal(err)
	}
	f.onRun = workerCommitsAndReports(t, a, repo)

	// The request's harness wins over the setting; the model and effort
	// defaults still come from the settings.
	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Pinned", Prompt: "work", Harness: "pi"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id != "T-1" {
		t.Fatalf("task id = %q, want T-1", id)
	}
	// pi's model_args are ["--model", "{model}"], each word quoted by the
	// herdr client.
	if !strings.Contains(f.runCmd, `'--model' 'test/model'`) {
		t.Errorf("launch command lacks the model args: %s", f.runCmd)
	}
	l := openLedger(t, repo)
	runs, err := l.Runs("T-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "pi" {
		t.Fatalf("runs = %+v, want one run on pi", runs)
	}
}

func TestSetGetRoundTrip(t *testing.T) {
	a, _, repo := readyRepo(t)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	v, ok, err := a.Get(repo, "worker.harness")
	if err != nil || !ok || v != "pi" {
		t.Fatalf("Get = %q, %v, %v", v, ok, err)
	}
	if err := a.Set(repo, "worker.harness", "codex"); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := a.Get(repo, "worker.harness"); !ok || v != "codex" {
		t.Fatalf("overwrite failed: %q, %v", v, ok)
	}
	if _, ok, err := a.Get(repo, "worker.model"); err != nil || ok {
		t.Fatalf("missing key: ok=%v err=%v", ok, err)
	}
	if err := a.Set(repo, "", "x"); err == nil {
		t.Error("empty key accepted")
	}
}
