// Package e2e holds the end-to-end test: the real app, flow, gitx, ledger and
// report packages, the built anjir2 binary as the worker's report channel,
// and a fake herdr runner in place of the herdr CLI. It needs git and sh, not
// herdr and not a model.
package e2e_test

import (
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
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// agentScript is the fake worker. It edits feature.txt in its worktree,
// commits, and files its report through the built anjir2 binary, as a real
// worker does with the command its prompt gives it.
const agentScript = `set -eu
dir=$1; bin=$2; task=$3; content=$4; stray=${5:-}; unstray=${6:-}
cd "$dir"
if [ -n "$unstray" ]; then git rm -q -- "$unstray"; fi
printf '%s\n' "$content" > feature.txt
git add feature.txt
if [ -n "$stray" ]; then mkdir -p "$(dirname "$stray")"; printf 'stray\n' > "$stray"; git add -- "$stray"; fi
git commit -q --allow-empty -m "worker: write feature.txt"
"$bin" report "$task" "done: wrote feature.txt"
`

// taskRef finds the task ID in a launch command's report instruction.
var taskRef = regexp.MustCompile(`report (T-\d+)`)

// catRead matches the client's over-budget-argument read-back.
var catRead = regexp.MustCompile(`\$\(cat '([^']+)'\)`)

// psScriptLine matches the Windows launcher line and names its script file.
var psScriptLine = regexp.MustCompile(`powershell\.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "([^"]+\.ps1)"`)

// expandRunLine returns a pane run line with the moved prompt or the Windows
// launcher script expanded, so the fake sees the bytes the agent gets.
func expandRunLine(cmd string) string {
	if cm := catRead.FindStringSubmatch(cmd); cm != nil {
		if data, err := os.ReadFile(cm[1]); err == nil {
			cmd = strings.Replace(cmd, cm[0], string(data), 1)
		}
	}
	for _, m := range psScriptLine.FindAllStringSubmatch(cmd, -1) {
		if data, err := os.ReadFile(m[1]); err == nil {
			cmd += "\n" + string(data)
		}
	}
	return cmd
}

// fakeHerdr stands in for the herdr CLI behind herdr.Client. The worker's
// behavior is scripted: launch is the content the agent writes when it is
// launched, fix the content it writes after a follow-up prompt. pane split
// fails, as with no live workspace, so the client falls back to tab create.
type fakeHerdr struct {
	t      *testing.T
	bin    string // built anjir2 binary the agent reports through
	launch string
	fix    string
	// review is the report the reviewer files when it is launched (the second
	// pane run of a reviewed task); empty means no reviewer is expected.
	review string
	// stray is a file the worker also writes on launch, outside any scope;
	// restore is a file it removes when re-prompted, as a worker does to
	// undo an out-of-scope change. Empty means none.
	stray   string
	restore string
	// hang makes the launched worker run a foreground sleep that never
	// returns; Escape (agent send-keys) kills it. recovers says whether the
	// worker files its report when it is prompted again after the interrupt.
	// claudeDir, when set, is the Claude Code config directory whose session
	// directory for the worktree the fake creates, so the stall guard reads
	// an empty session directory rather than failing.
	hang       bool
	recovers   bool
	claudeDir  string
	hung       *exec.Cmd
	interrupts int

	repo    string // the repository: pane get reports it as the panes' cwd
	cwd     string // worktree the pane was created in
	task    string // task ID found in the launch command
	runs    int    // pane runs so far: the worker is the first
	prompts []string
	closed  bool
}

func (f *fakeHerdr) Run(_ context.Context, args ...string) (string, error) {
	f.t.Helper()
	at := func(i int) string {
		if i < len(args) {
			return args[i]
		}
		return ""
	}
	switch at(0) + " " + at(1) {
	case "pane split":
		for i, a := range args {
			if a == "--direction" && i+1 < len(args) && args[i+1] != "right" && args[i+1] != "down" {
				return "", fmt.Errorf("invalid split direction: %s", args[i+1])
			}
		}
		return "", errors.New("no workspace to split")
	case "tab create":
		for i, a := range args {
			if a == "--cwd" && i+1 < len(args) {
				f.cwd = args[i+1]
			}
		}
		if f.claudeDir != "" {
			name := ctxmeter.EncodeCwd(f.cwd)
			if err := os.MkdirAll(filepath.Join(f.claudeDir, "projects", name), 0o755); err != nil {
				return "", err
			}
		}
		return `{"result":{"root_pane":{"pane_id":"p1"}}}`, nil
	case "pane layout":
		return `{"result":{"layout":{"panes":[{"pane_id":"p1","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`, nil
	case "pane get":
		return `{"result":{"pane":{"pane_id":"` + at(2) + `","tab_id":"w8:t1","cwd":` + testenv.Quote(f.repo) + `}}}`, nil
	case "pane move":
		// herdr's pane move needs --tab and a right or down split; anything
		// else is its usage error.
		var tab, split string
		for i, a := range args {
			if i+1 >= len(args) {
				break
			}
			switch a {
			case "--tab":
				tab = args[i+1]
			case "--split":
				split = args[i+1]
			}
		}
		if tab == "" || (split != "right" && split != "down") {
			return "", errors.New("herdr: usage: herdr pane move <pane_id> --tab <tab_id> --split right|down [--target-pane ID] [--ratio FLOAT] [--focus|--no-focus]")
		}
		return "", nil
	case "pane run":
		// The client moves an over-budget argument into a file read back as
		// $(cat '<path>') on POSIX, or writes a PowerShell script on Windows:
		// expand both so the guards see the bytes the agent gets; WATCHHOME's
		// injected words can push a launch over the budget on a long scratch
		// path.
		cmd := expandRunLine(at(3))
		m := taskRef.FindStringSubmatch(cmd)
		if m == nil {
			return "", fmt.Errorf("launch command has no report instruction: %s", at(3))
		}
		f.task = m[1]
		f.runs++
		// Every reviewer round, the brief's first, files a reviewer report; the
		// worker writes the files.
		if strings.Contains(cmd, "read-only reviewer") {
			return "", f.runReviewer()
		}
		if f.hang {
			return "", f.startHang()
		}
		return "", f.runAgent(f.launch, f.stray, "")
	case "agent wait":
		return `{"result":{"agent":{"agent_status":"working"}}}`, nil
	case "agent send-keys":
		f.interrupts++
		if f.hung != nil {
			_ = f.hung.Process.Kill() // the process this fake started itself
		}
		return "", nil
	case "agent prompt":
		f.prompts = append(f.prompts, at(3))
		if f.hang && !f.recovers {
			return "", nil
		}
		return "", f.runAgent(f.fix, "", f.restore)
	case "pane close":
		f.closed = true
		return "", nil
	case "pane rename":
		// A pane label is cosmetic; herdr accepts it and the run goes on.
		return "", nil
	}
	return "", fmt.Errorf("fake herdr: unexpected call %v", args)
}

// runAgent runs the fake worker script synchronously, as a pane would run
// the launched agent, and fails the test if the script fails.
func (f *fakeHerdr) runAgent(content, stray, restore string) error {
	f.t.Helper()
	script := filepath.Join(f.t.TempDir(), "agent.sh")
	if err := os.WriteFile(script, []byte(agentScript), 0o644); err != nil {
		return err
	}
	cmd := testenv.Command(f.t, "sh", f.cwd, script, f.cwd, f.bin, f.task, content, stray, restore)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Errorf("fake agent: %v\n%s", err, out)
		return err
	}
	return nil
}

// startHang starts the hung worker: a foreground sleep in the worktree that
// the test kills on Escape or at cleanup. The pane run returns at once, as a
// pane does while its agent is busy.
func (f *fakeHerdr) startHang() error {
	cmd := exec.Command("sleep", "600")
	cmd.Dir = f.cwd
	if err := cmd.Start(); err != nil {
		return err
	}
	f.hung = cmd
	f.t.Cleanup(func() { _ = cmd.Process.Kill() })
	go func() { _ = cmd.Wait() }()
	return nil
}

// runReviewer plays the read-only reviewer: it files its review report and
// writes nothing to the worktree.
func (f *fakeHerdr) runReviewer() error {
	f.t.Helper()
	cmd := testenv.Command(f.t, f.bin, f.cwd, "report", f.task, "--role", "reviewer", f.review)
	out, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Errorf("fake reviewer: %v\n%s", err, out)
	}
	return err
}

// skipUnlessTools skips when git or sh is missing, since the fixture and the
// fake worker need both.
func skipUnlessTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"git", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH: %v", tool, err)
		}
	}
}

// isolateGitConfig keeps the machine's git config out of the fixture, so a
// global ignore cannot hide the ledger and a signing policy cannot break
// commits.
func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
}

// git runs a git command in dir and returns its trimmed output.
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

// newFixture creates a git repository on main with one commit, a
// project.toml whose test command is testCmd, and the anjir2 ignore lines
// from app.Init, committed so the repository is clean for Run. The worktrees
// directory lives inside the test's temp space.
func newFixture(t *testing.T, testCmd string) string {
	t.Helper()
	isolateGitConfig(t)
	// These tests do not run inside herdr: an ambient HERDR_PANE_ID would make
	// app.Run open a board pane and notify a manager pane through the fake.
	t.Setenv("HERDR_PANE_ID", "")
	repo := t.TempDir()
	// Every child this fixture starts (the built binary, the fake worker
	// script) runs with a fake herdr, a temp home and ANJIR_UNDER_TEST=1, so
	// it cannot reach the real herdr or a ledger outside the temp directory.
	testenv.Env(t, repo)
	git(t, repo, "init", "-b", "main")
	git(t, repo, "config", "user.name", "Test")
	git(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "base.txt")
	git(t, repo, "commit", "-m", "base")

	// The config exists before Init, so Init keeps it and never asks, and
	// never writes a worktrees directory under the user's home.
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("test_cmd = %q\nworktrees_dir = %q\n", testCmd, filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	// Stage the config before Init: a tracked project.toml gets no exclude
	// line from init, and the commit below carries it into the task
	// worktrees.
	git(t, repo, "add", ".anjir2/project.toml")
	if _, err := app.New(app.Opts{}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-m", "anjir2 config")
	return repo
}

// buildBinary builds the anjir2 command into the test's temp space. The
// fake worker reports through this binary, as the real worker does.
func buildBinary(t *testing.T) string {
	t.Helper()
	return testenv.Bin(t)
}

// openLedger opens the fixture's ledger for inspection after Run.
func openLedger(t *testing.T, repo string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// hasBranch reports whether the branch exists in repo.
func hasBranch(t *testing.T, repo, branch string) bool {
	t.Helper()
	return git(t, repo, "branch", "--list", branch) != ""
}

// noHarness finds no harness command: every [seats.<name>] lanes entry counts
// as not installed, so an e2e run's brief round has no lane unless the test
// sets the brief-reviewer seat's lane, whatever the machine has installed.
func noHarness(string) (string, error) { return "", exec.ErrNotFound }

// newApp returns an app wired to the fake herdr, with the harness table kept
// at its defaults: the override path does not exist, and no harness of a
// seat's lanes entry is found.
func newApp(t *testing.T, f *fakeHerdr) *app.App {
	t.Helper()
	return app.New(app.Opts{
		LookPath:          noHarness,
		SkipOverrideGuard: true,
		Herdr:             f,
		HerdrBin:          "/nonexistent/anjir2-tests-must-not-run-herdr",
		HarnessOverrides:  filepath.Join(t.TempDir(), "no-overrides.toml"),
	})
}

func TestRunLandsOneShotChange(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done"}

	id, err := newApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !regexp.MustCompile(`^T-\d+$`).MatchString(id) {
		t.Fatalf("task ID = %q, want T-n", id)
	}

	// The change landed on main as one squash commit whose message carries
	// the task ID, and the worker's file is there.
	if subject := git(t, repo, "log", "-1", "--format=%s", "main"); subject != fmt.Sprintf("add feature.txt (%s)", id) {
		t.Errorf("main subject = %q, want the title with %s", subject, id)
	}
	if got := git(t, repo, "show", "main:feature.txt"); got != "done" {
		t.Errorf("feature.txt on main = %q, want done", got)
	}
	if hasBranch(t, repo, "t/"+strings.TrimPrefix(id, "T-")+"-add-feature-txt") {
		t.Error("task branch still exists after landing")
	}

	// The test command ran and passed, and the ledger shows the whole run.
	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Errorf("task status = %q, want done", task.Status)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string][]string{}
	for _, e := range events {
		kinds[e.Kind] = append(kinds[e.Kind], e.Line)
	}
	if !contains(kinds["test"], "pass: grep -qx done feature.txt") {
		t.Errorf("test events = %q, want a pass line", kinds["test"])
	}
	// One worker report is one ledger event (flow writes it, app.Report does not).
	if len(kinds["report"]) != 1 || !contains(kinds["report"], "done: wrote feature.txt") {
		t.Errorf("report events = %q, want the worker's report", kinds["report"])
	}
	if len(kinds["merge"]) != 1 {
		t.Errorf("merge events = %q, want one", kinds["merge"])
	}
	if len(f.prompts) != 0 {
		t.Errorf("fix prompts = %d, want none when the test passes at once", len(f.prompts))
	}

	// The built binary prints the summary and the task list from the repo.
	show := runBinary(t, bin, repo, "show", id)
	for _, want := range []string{"Status: done", "Test result: pass: grep -qx done feature.txt", "Diffstat:"} {
		if !strings.Contains(show, want) {
			t.Errorf("show output lacks %q:\n%s", want, show)
		}
	}
	if ls := runBinary(t, bin, repo, "ls"); !strings.Contains(ls, id) || !strings.Contains(ls, "done") {
		t.Errorf("ls output lacks %s done:\n%s", id, ls)
	}
}

func TestRunStopsWhenTestFailsTwice(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	before := git(t, repo, "rev-parse", "main")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "broken", fix: "still broken"}

	id, err := newApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
	})
	if err == nil || !strings.Contains(err.Error(), "test failed twice") {
		t.Fatalf("Run error = %v, want test failed twice", err)
	}
	if id == "" {
		t.Fatal("Run returned no task ID on a handled failure")
	}

	// Nothing landed: main is where it was and has no feature.txt.
	if after := git(t, repo, "rev-parse", "main"); after != before {
		t.Errorf("main moved from %s to %s; nothing should land", before, after)
	}
	if _, err := os.Stat(filepath.Join(repo, "feature.txt")); !os.IsNotExist(err) {
		t.Errorf("feature.txt exists on main after a failed task: %v", err)
	}

	// The one fix round ran once, then the task stopped with its evidence.
	if len(f.prompts) != 1 {
		t.Errorf("fix prompts = %d, want exactly 1", len(f.prompts))
	}
	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "stopped" {
		t.Errorf("task status = %q, want stopped", task.Status)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var fails, escalates int
	for _, e := range events {
		switch {
		case e.Kind == "test" && isTestFailLine(e.Line):
			fails++
		case e.Kind == "escalate":
			escalates++
		}
	}
	if fails != 2 || escalates != 1 {
		t.Errorf("events: %d test failures and %d escalations, want 2 and 1\n%+v", fails, escalates, events)
	}
}

// isTestFailLine reports whether line is the test event of a failing test
// command: it starts with "fail: " and names either the output path or the exit
// status. The product keeps the command text only when the output path leaves
// room for it, and the temp directory length decides that, so the test does not
// match the command text.
func isTestFailLine(line string) bool {
	return strings.HasPrefix(line, "fail: ") && (strings.Contains(line, " (output: ") || strings.Contains(line, ": exit status 1"))
}

func TestRunReviewedLandsWithVerdict(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done", review: "looks right\nVERDICT: OK"}
	// The brief round takes the brief-reviewer seat's lane, not the run's reviewer.
	for _, kv := range [][2]string{{"seat.brief-reviewer.harness", "pi"}, {"seat.brief-reviewer.model", "brief-model"}} {
		if err := app.New(app.Opts{}).Set(repo, kv[0], kv[1]); err != nil {
			t.Fatalf("Set %s: %v", kv[0], err)
		}
	}

	id, err := newApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:      "add feature.txt",
		Prompt:     "write feature.txt containing done",
		Harness:    "claude",
		Tier:       flow.TierReviewed,
		TierReason: "security",
		Reviewer:   flow.Lane{Harness: "pi", Model: "review-model"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := git(t, repo, "show", "main:feature.txt"); got != "done" {
		t.Errorf("feature.txt on main = %q, want done", got)
	}

	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" || task.Tier != "reviewed" {
		t.Errorf("task status = %q, tier = %q; want done, reviewed", task.Status, task.Tier)
	}
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 3 || runs[0].Role != "brief-reviewer" || runs[0].Model != "brief-model" || runs[1].Role != "code-writer" || runs[2].Role != "code-reviewer" || runs[2].Harness != "pi" || runs[2].Model != "review-model" {
		t.Errorf("runs = %+v, want the brief reviewer on pi/brief-model, the worker and then the reviewer on pi/review-model", runs)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string][]string{}
	for _, e := range events {
		kinds[e.Kind] = append(kinds[e.Kind], e.Line)
	}
	if !contains(kinds["tier"], "security") {
		t.Errorf("tier events = %q, want security", kinds["tier"])
	}
	if !contains(kinds["verdict"], "VERDICT: OK") {
		t.Errorf("verdict events = %q, want VERDICT: OK", kinds["verdict"])
	}
	if len(kinds["merge"]) != 1 {
		t.Errorf("merge events = %q, want one", kinds["merge"])
	}
}

// runBinary runs the built anjir2 in dir and returns its standard output,
// failing the test on a non-zero exit.
func runBinary(t *testing.T, bin, dir string, args ...string) string {
	t.Helper()
	cmd := testenv.Command(t, bin, dir, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("anjir2 %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func contains(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}
