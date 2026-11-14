package flow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

// fakeGit records the git calls and answers from fields.
type fakeGit struct {
	branch  string // answer for CurrentBranch; empty means "main"
	clean   bool   // answer for Clean
	landErr error  // error for Land
	// landErrOnBranch makes Land fail for the named branch only.
	landErrOnBranch map[string]error
	worktrees       []string
	removed         []string
	landed          [][3]string     // branch, base, message
	commits         int             // CommitAll calls
	dirty           map[string]bool // directories Clean reports as dirty
	commitErr       error           // error for CommitAll
	stat            string          // answer for DiffStat
	statErr         error           // error for DiffStat
	diffstats       int             // DiffStat calls
	// changed answers ChangedFiles on its n-th call (1-based); nil means no
	// changed files. changes counts the calls.
	changed    func(n int) []string
	changes    int
	changedErr error
	// onLand runs at the start of Land, so a test can see what the ledger
	// holds at that moment.
	onLand func()
	// dirtyFiles answers DirtyFiles on its n-th call (1-based); nil means the
	// main checkout is clean. dirtyCalls counts the calls.
	dirtyFiles func(n int) []string
	dirtyCalls int
	dirtyErr   error
}

func (g *fakeGit) CurrentBranch(string) (string, error) {
	if g.branch == "" {
		return "main", nil
	}
	return g.branch, nil
}

func (g *fakeGit) Clean(dir string) (bool, error) {
	if g.dirty[dir] {
		return false, nil
	}
	return g.clean, nil
}

// DirtyFiles answers the main-checkout guard; the first call is n = 1.
func (g *fakeGit) DirtyFiles(string) ([]string, error) {
	g.dirtyCalls++
	if g.dirtyErr != nil {
		return nil, g.dirtyErr
	}
	if g.dirtyFiles == nil {
		return nil, nil
	}
	return g.dirtyFiles(g.dirtyCalls), nil
}

func (g *fakeGit) AddWorktree(_ string, dir, _, _ string) error {
	g.worktrees = append(g.worktrees, dir)
	return os.MkdirAll(dir, 0o755) // real enough for the shell test runner
}

func (g *fakeGit) DiffStat(string, string, string) (string, error) {
	g.diffstats++
	return g.stat, g.statErr
}

func (g *fakeGit) Land(_, branch, base, message string) error {
	if g.onLand != nil {
		g.onLand()
	}
	if g.landErr != nil {
		return g.landErr
	}
	if err := g.landErrOnBranch[branch]; err != nil {
		return err
	}
	g.landed = append(g.landed, [3]string{branch, base, message})
	return nil
}

func (g *fakeGit) ChangedFiles(string, string) ([]string, error) {
	g.changes++
	if g.changedErr != nil {
		return nil, g.changedErr
	}
	if g.changed == nil {
		return nil, nil
	}
	return g.changed(g.changes), nil
}

func (g *fakeGit) CommitAll(string, string) (bool, error) {
	g.commits++
	return g.commitErr == nil, g.commitErr
}

func (g *fakeGit) RemoveWorktree(_ string, dir, _ string) error {
	g.removed = append(g.removed, dir)
	return os.RemoveAll(dir)
}

// fakeHerdr records the pane calls. onRun and onPrompt simulate the worker:
// they run synchronously inside RunCommand and Prompt. newPaneErr and runErr
// inject launch failures, waitFails the start confirmation; waits records
// every start check with its pane, states and timeout.
type fakeHerdr struct {
	newPaneErr  error
	runErr      error
	waitFails   func(n int) error // the error for the n-th Wait, 1-based; nil return means the agent showed up
	panes       int               // issued pane IDs, pane-1, pane-2, ...
	runs        int               // RunCommand calls
	dir         string
	argv        []string
	argvs       [][]string // every RunCommand argv, in order
	prompts     []string
	closed      []string
	waits       []waitCall
	interrupts  []string // panes Interrupt was sent to
	intErr      error    // the error Interrupt returns, if set
	onInterrupt func()   // runs inside Interrupt, to simulate a report that lands meanwhile
	onRun       func(dir string, argv []string)
	onPrompt    func(text string)
	// paneGone makes PaneState report that herdr no longer knows a pane;
	// noAgent reports the empty shell herdr restores after a restart or crash;
	// paneErr is the herdr failure PaneState returns instead of a state.
	paneGone bool
	noAgent  bool
	paneErr  error
	// status is the agent status PaneState reports; empty means idle.
	status string
	// closeErr is the error ClosePane returns instead of closing; a cancelled
	// context fails the close too, as the real client's CommandContext does.
	closeErr error
	// renames records every Rename call; renameErr is the error Rename returns
	// (the pane is labeled anyway, as the call never reaches herdr).
	renames   []renameCall
	renameErr error
	// renameFails, when set, decides the error of the n-th Rename (1-based)
	// and takes precedence over renameErr.
	renameFails func(n int) error
	// order logs the pane calls in the order they were made: "new <pane>",
	// "rename <pane> <label>", "run <pane>".
	order []string
}

// waitCall is one recorded start-confirmation Wait.
type waitCall struct {
	pane    string
	states  []string
	timeout time.Duration
}

// renameCall is one recorded Rename.
type renameCall struct {
	pane, label string
}

func (f *fakeHerdr) NewPane(_ context.Context, dir string) (string, error) {
	if f.newPaneErr != nil {
		return "", f.newPaneErr
	}
	f.panes++
	f.dir = dir
	pane := fmt.Sprintf("pane-%d", f.panes)
	f.order = append(f.order, "new "+pane)
	return pane, nil
}

// Rename records the label and fails with renameFails or renameErr when set.
func (f *fakeHerdr) Rename(_ context.Context, pane, label string) error {
	f.renames = append(f.renames, renameCall{pane: pane, label: label})
	f.order = append(f.order, "rename "+pane+" "+label)
	if f.renameFails != nil {
		return f.renameFails(len(f.renames))
	}
	return f.renameErr
}

func (f *fakeHerdr) RunCommand(_ context.Context, pane string, argv []string) error {
	f.order = append(f.order, "run "+pane)
	if f.runErr != nil {
		return f.runErr
	}
	f.runs++
	f.argv = argv
	f.argvs = append(f.argvs, append([]string(nil), argv...))
	if f.onRun != nil {
		f.onRun(f.dir, argv)
	}
	return nil
}

// Wait answers like the real client would: a cancelled context fails the
// call, then a configured waitFails (no agent detected in the pane), then
// the agent is alive and working.
func (f *fakeHerdr) Wait(ctx context.Context, pane string, states []string, timeout time.Duration) (string, error) {
	f.waits = append(f.waits, waitCall{pane: pane, states: append([]string(nil), states...), timeout: timeout})
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if f.waitFails != nil {
		if err := f.waitFails(len(f.waits)); err != nil {
			return "", err
		}
	}
	return "working", nil
}

func (f *fakeHerdr) Prompt(_ context.Context, _ string, text string) error {
	f.prompts = append(f.prompts, text)
	if f.onPrompt != nil {
		f.onPrompt(text)
	}
	return nil
}

func (f *fakeHerdr) Interrupt(_ context.Context, pane string) error {
	f.interrupts = append(f.interrupts, pane)
	if f.onInterrupt != nil {
		f.onInterrupt()
	}
	return f.intErr
}

// PaneState answers a pane this fake issued: it exists and holds an agent
// unless paneGone or noAgent is set, and paneErr makes it fail as a herdr
// failure would. It never launches anything.
func (f *fakeHerdr) PaneState(_ context.Context, pane string) (herdr.PaneState, error) {
	if f.paneErr != nil {
		return herdr.PaneState{}, f.paneErr
	}
	if f.paneGone || pane == "" {
		return herdr.PaneState{}, nil
	}
	return herdr.PaneState{Exists: true, HasAgent: !f.noAgent, Status: cmp.Or(f.status, "idle")}, nil
}

func (f *fakeHerdr) ClosePane(ctx context.Context, pane string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.closeErr != nil {
		return f.closeErr
	}
	f.closed = append(f.closed, pane)
	return nil
}

// env is the test setup: fakes plus a real ledger in a temp directory.
type env struct {
	deps      Deps
	git       *fakeGit
	herdr     *fakeHerdr
	led       *ledger.Ledger
	repo      string
	project   config.Project
	reportDir string
}

func newEnv(t *testing.T) env {
	t.Helper()
	// TMPDIR is the test's own temp root, the parent of every t.TempDir of the
	// test: scratch folders land under it, never the real TMPDIR, and the ledger
	// guard (which checks os.TempDir) still accepts every temp dir of the test.
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	tmp := t.TempDir()
	led, err := ledger.Open(filepath.Join(tmp, "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { led.Close() })
	g := &fakeGit{clean: true}
	h := &fakeHerdr{}
	e := env{
		git:       g,
		herdr:     h,
		led:       led,
		repo:      filepath.Join(tmp, "repo"),
		reportDir: t.TempDir(),
		project: config.Project{
			TestCmd:      "true",
			WorktreesDir: t.TempDir(),
			BaseBranch:   "main",
		},
	}
	e.deps = Deps{
		Ledger:    led,
		Git:       g,
		Herdr:     h,
		Harnesses: map[string]harness.Harness{"fake": {Name: "fake", Cmd: "fake-agent", PromptArgs: []string{"--prompt", "{prompt}"}}},
		ReportDir: e.reportDir,
		Exe:       "/usr/local/bin/anjir2",
		Poll:      time.Millisecond,
	}
	return e
}

var reportID = regexp.MustCompile(`report (T-\d+)`)

// workerReports returns an onRun that simulates a worker: it files the given
// report for the task named in the launch prompt. A write failure only makes
// the test fail later on its expected outcome.
func (e env) workerReports(text string) func(dir string, argv []string) {
	return func(_ string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		_ = report.Write(e.reportDir, m[1], "", text)
	}
}

// workerReportsAgain writes another report inside onPrompt, as a worker does
// after being re-prompted.
func (e env) workerReportsAgain(text string) func(text string) {
	return func(string) {
		_ = report.Write(e.reportDir, "T-1", "", text)
	}
}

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

// initRepo creates a real git repo with one commit on main.
func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "file.txt")
	git(t, dir, "commit", "-m", "base")
	return dir
}

// commitThenReport returns an onRun for a real git worktree: it commits a
// file and files the report, like a real worker would.
func commitThenReport(t *testing.T, e env, file, text string) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte("worker work\n"), 0o644); err != nil {
			t.Fatalf("write in worktree: %v", err)
		}
		git(t, dir, "add", file)
		git(t, dir, "commit", "-m", "worker: "+file)
		if err := report.Write(e.reportDir, m[1], "", text); err != nil {
			t.Fatalf("write report: %v", err)
		}
	}
}

// kinds returns the event kinds recorded for a task, in order.
func kinds(t *testing.T, l *ledger.Ledger, id string) []string {
	t.Helper()
	evs, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(evs))
	for i, ev := range evs {
		out[i] = ev.Kind
	}
	return out
}

func eventLines(t *testing.T, l *ledger.Ledger, id, kind string) []string {
	t.Helper()
	evs, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		if ev.Kind == kind {
			out = append(out, ev.Line)
		}
	}
	return out
}

// wantEvents fails unless the task recorded exactly the given event kinds,
// in order.
func wantEvents(t *testing.T, l *ledger.Ledger, id string, want ...string) {
	t.Helper()
	got := kinds(t, l, id)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("events = [%s], want [%s]", strings.Join(got, ", "), strings.Join(want, ", "))
	}
}

// closedPane asserts the pane with the given ID was closed.
func closedPane(t *testing.T, f *fakeHerdr, pane string) {
	t.Helper()
	for _, p := range f.closed {
		if p == pane {
			return
		}
	}
	t.Fatalf("pane %s not closed; closed = %v", pane, f.closed)
}

func wantStatus(t *testing.T, l *ledger.Ledger, id, status string) {
	t.Helper()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != status {
		t.Fatalf("task status = %q, want %q", task.Status, status)
	}
}

func TestHappyPathLandsDone(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	// Exercise the current-branch fallback for the base.
	e.project.BaseBranch = ""
	e.git.branch = "develop"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id != "T-1" {
		t.Fatalf("task id = %q, want T-1", id)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "merge")

	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Tier != TierOneShot {
		t.Fatalf("tier = %q, want %q", task.Tier, TierOneShot)
	}
	tier := eventLines(t, e.led, id, "tier")
	if len(tier) != 1 || tier[0] != tierReason {
		t.Fatalf("tier event = %v, want [%s]", tier, tierReason)
	}
	test := eventLines(t, e.led, id, "test")
	if len(test) != 1 || test[0] != "pass: true" {
		t.Fatalf("test event = %v, want [pass: true]", test)
	}
	merge := eventLines(t, e.led, id, "merge")
	if len(merge) != 1 || !strings.Contains(merge[0], "landed t/1-fix-x into develop") {
		t.Fatalf("merge event = %v", merge)
	}

	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(runs))
	}
	run := runs[0]
	if run.Role != "code-writer" || run.Harness != "fake" || run.Pane != "pane-1" {
		t.Fatalf("run = %+v", run)
	}
	if run.Status != "done" || !run.EndedAt.Valid {
		t.Fatalf("run not ended as done: %+v", run)
	}

	if len(e.git.landed) != 1 || e.git.landed[0] != [3]string{"t/1-fix-x", "develop", "Fix x (T-1)"} {
		t.Fatalf("landed = %v", e.git.landed)
	}
	wantDir := filepath.Join(e.project.WorktreesDir, "T-1")
	if len(e.git.worktrees) != 1 || e.git.worktrees[0] != wantDir {
		t.Fatalf("worktrees = %v, want [%s]", e.git.worktrees, wantDir)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != wantDir {
		t.Fatalf("removed = %v, want [%s]", e.git.removed, wantDir)
	}
	closedPane(t, e.herdr, "pane-1")
	// The launch prompt carries the report instruction and the guard rails,
	// with the executable quoted for the worker's shell.
	prompt := e.herdr.argv[len(e.herdr.argv)-1]
	for _, part := range []string{"fix x", shellQuote(e.deps.Exe) + " report T-1", "do not push; do not merge"} {
		if !strings.Contains(prompt, part) {
			t.Fatalf("prompt %q lacks %q", prompt, part)
		}
	}
}

func TestRunRecordsTaskBranch(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Record branch", Prompt: "work", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Branch == "" {
		t.Fatal("tasks.branch is empty after Run")
	}
	if want := "t/1-record-branch"; task.Branch != want {
		t.Fatalf("branch = %q, want %q", task.Branch, want)
	}
}

func TestHappyPathRealGitAndShell(t *testing.T) {
	e := newEnv(t)
	e.repo = initRepo(t)
	e.deps.Git = Gitx{}
	e.deps.TestRunner = nil // ShellTestRunner is the default
	e.herdr.onRun = commitThenReport(t, e, "hello.txt", "added a greeting")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Say hello!", Prompt: "greet", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := git(t, e.repo, "log", "-1", "--pretty=%s"); got != "Say hello! (T-1)" {
		t.Fatalf("land commit subject = %q", got)
	}
	if clean, err := (Gitx{}).Clean(e.repo); err != nil || !clean {
		t.Fatalf("repo not clean after land: %v, %v", clean, err)
	}
	wantDir := filepath.Join(e.project.WorktreesDir, "T-1")
	if _, err := os.Stat(wantDir); !os.IsNotExist(err) {
		t.Fatalf("worktree still present at %s: %v", wantDir, err)
	}
	if !gitFails(t, e.repo, "rev-parse", "--verify", "--quiet", "refs/heads/t/1-say-hello") {
		t.Fatal("task branch still exists")
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "merge")
}

func TestOneFixThenPass(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	calls := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom, the test broke", errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = func(text string) {
		if !strings.Contains(text, "boom, the test broke") {
			t.Errorf("fix prompt lacks the test output tail: %q", text)
		}
		if !strings.Contains(text, `report T-1`) {
			t.Errorf("fix prompt lacks the report instruction: %q", text)
		}
		e.workerReportsAgain("fixed")(text)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "test", "merge")
	fails := eventLines(t, e.led, id, "test")
	if len(fails) != 2 || !isTestFailLine(fails[0]) || fails[1] != "pass: true" {
		t.Fatalf("test events = %v", fails)
	}
	if p := gateLogFile(t, e.reportDir, fails[0]); !strings.HasPrefix(p, filepath.Join(e.reportDir, id)+string(filepath.Separator)) {
		t.Fatalf("gate log path = %q, want under the task inbox", p)
	}
	if calls != 2 {
		t.Fatalf("test ran %d times, want 2", calls)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("prompts = %d, want 1", len(e.herdr.prompts))
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed %d times, want 1", len(e.git.landed))
	}
}

func TestFailTwiceStopsKeepingWorktree(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("tried")
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		return "nope", errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("tried again")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "test", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "test failed twice: true") {
		t.Fatalf("escalate event = %v", esc)
	}
	if !strings.Contains(esc[0], filepath.Join(e.project.WorktreesDir, "T-1")) {
		t.Fatalf("escalate event lacks the kept worktree: %q", esc[0])
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	// The writer's first run and the fix run each ended when their report was
	// consumed; the failing tests stop the task, not the runs.
	if len(runs) != 2 || runs[0].Status != "done" || runs[1].Status != "done" {
		t.Fatalf("runs = %+v, want the writer run and the fix run done", runs)
	}
	for _, run := range runs {
		if !run.EndedAt.Valid {
			t.Fatalf("run %d has no ended time: %+v", run.ID, run)
		}
	}
	if len(e.git.removed) != 0 || len(e.git.landed) != 0 {
		t.Fatalf("worktree removed or landed on failure: %v %v", e.git.removed, e.git.landed)
	}
	closedPane(t, e.herdr, "pane-1") // the stop closes the pane
}

func TestWorkerTimeoutStops(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 20 * time.Millisecond
	// No onRun: the worker never reports.

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "worker timeout") {
		t.Fatalf("escalate event = %v", esc)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" {
		t.Fatalf("run = %+v, want stopped", runs)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on timeout: %v", e.git.removed)
	}
	closedPane(t, e.herdr, "pane-1") // the timeout closes the pane
}

func TestDirtyRepoRefused(t *testing.T) {
	e := newEnv(t)
	e.git.clean = false

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "not clean") {
		t.Fatalf("Run error = %v, want a clean-repo refusal", err)
	}
	// The refusal is an error exit after the task was created, so the task
	// is finalized: escalated and stopped, with no run and no worktree.
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "escalate")
	if len(e.git.worktrees) != 0 {
		t.Fatalf("worktrees created on a dirty repo: %v", e.git.worktrees)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("runs started on a dirty repo: %v", runs)
	}
}

func TestLandFailureStops(t *testing.T) {
	e := newEnv(t)
	e.git.landErr = errors.New("squash conflict")
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "land failed") {
		t.Fatalf("Run error = %v, want land failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "escalate")
	if got := eventLines(t, e.led, id, "test"); len(got) != 1 || got[0] != "pass: true" {
		t.Fatalf("test event = %v", got)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed after a failed land: %v", e.git.removed)
	}
}

func TestValidationRefusesBeforeSideEffects(t *testing.T) {
	ctx := context.Background()

	e := newEnv(t)
	_, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "x", Prompt: "y", Harness: "nope"})
	if err == nil || !strings.Contains(err.Error(), "unknown harness") {
		t.Fatalf("Run error = %v, want unknown harness", err)
	}
	tasks, err := e.led.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks created on an unknown harness: %v", tasks)
	}

	for _, tc := range []struct {
		name string
		bend func(e env) env
		want string
	}{
		{"no ledger", func(e env) env { e.deps.Ledger = nil; return e }, "Deps.Ledger"},
		{"no git", func(e env) env { e.deps.Git = nil; return e }, "Deps.Git"},
		{"no herdr", func(e env) env { e.deps.Herdr = nil; return e }, "Deps.Herdr"},
		{"no report dir", func(e env) env { e.deps.ReportDir = ""; return e }, "ReportDir"},
		{"no exe", func(e env) env { e.deps.Exe = ""; return e }, "Exe"},
		{"no test cmd", func(e env) env { e.project.TestCmd = ""; return e }, "test_cmd"},
		{"no title", func(e env) env { return e }, "Title"},
		{"no prompt", func(e env) env { return e }, "Prompt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.bend(newEnv(t))
			r := Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "x", Prompt: "y", Harness: "fake"}
			switch tc.name {
			case "no title":
				r.Title = ""
			case "no prompt":
				r.Prompt = ""
			}
			if _, err := Run(ctx, e.deps, e.repo, e.project, r); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want it to mention %s", err, tc.want)
			}
		})
	}
}

func TestPromptAndSlugHelpers(t *testing.T) {
	p := workerPrompt("", textRule, "please do x", promptAgent("/bin/anjir2", "T-3"), nil)
	for _, part := range []string{"please do x", `'/bin/anjir2' report T-3 - <<'ANJIR_REPORT'`, "do not push; do not merge"} {
		if !strings.Contains(p, part) {
			t.Fatalf("workerPrompt %q lacks %q", p, part)
		}
	}
	long := strings.Repeat("a", 3000) + "boom"
	f := fixPrompt(promptAgent("/bin/anjir2", "T-3"), "main", nil, gate{out: long, testErr: errors.New("boom")})
	if !strings.Contains(f, strings.Repeat("a", 100)+"boom") {
		t.Fatalf("fixPrompt lacks the output tail")
	}
	if strings.Contains(f, strings.Repeat("a", 2500)) {
		t.Fatalf("fixPrompt carries more than the tail")
	}
	for _, tc := range []struct{ in, want string }{
		{"Fix the greeting!", "fix-the-greeting"},
		{"  Multi  Space -- Title  ", "multi-space-title"},
		{"!!!", "task"},
	} {
		if got := slug(tc.in); got != tc.want {
			t.Errorf("slug(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := taskBranch("T-12", "Add b"); got != "t/12-add-b" {
		t.Errorf("taskBranch = %q, want t/12-add-b", got)
	}
}

// A long task title must not make a long branch name (and with it a long
// worktree path): the slug is cut at 50 characters.
func TestSlugIsLimitedTo50(t *testing.T) {
	if got := slug("Fix the greeting"); got != "fix-the-greeting" {
		t.Errorf("short title: slug = %q, want fix-the-greeting", got)
	}
	title := strings.Repeat("long title ", 136) + "long" // 1500 characters
	got := slug(title)
	if len(got) > 50 || len(got) == 0 {
		t.Fatalf("slug of a %d character title = %q (%d bytes), want 1 to 50", len(title), got, len(got))
	}
	if strings.HasSuffix(got, "-") || strings.Contains(got, "--") {
		t.Errorf("slug = %q, want no trailing or doubled hyphen", got)
	}
	if want := strings.Repeat("long-title-", 4) + "long"; got != want {
		t.Errorf("slug = %q, want the cut at the last hyphen inside 50: %q", got, want)
	}
	if got := slug(strings.Repeat("a", 200)); got != strings.Repeat("a", 50) {
		t.Errorf("one long word: slug = %q, want 50 a's", got)
	}
	if got := slug(strings.Repeat("x", 20) + " " + strings.Repeat("y", 100)); got != strings.Repeat("x", 20) {
		t.Errorf("long title with one hyphen: slug = %q, want the 20 x's before it", got)
	}
	for _, in := range []string{"", "!!!", "   "} {
		if got := slug(in); got != "task" {
			t.Errorf("slug(%q) = %q, want task", in, got)
		}
	}
}

// A relative WorktreesDir in the project config must not reach the worker's
// prompt as a relative path: a worker that runs a command from any directory
// only stays in its worktree when the prompt names the worktree absolutely.
func TestWorkerPromptNamesAnAbsoluteWorktree(t *testing.T) {
	e := newEnv(t)
	t.Chdir(t.TempDir())
	e.project.WorktreesDir = filepath.Join("relative", "worktrees")
	var prompt, paneDir string
	e.herdr.onRun = func(dir string, argv []string) {
		paneDir, prompt = dir, argv[len(argv)-1]
		e.workerReports("did it")(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cwd, "relative", "worktrees", id)
	if !filepath.IsAbs(paneDir) || paneDir != want {
		t.Fatalf("pane dir = %q, want the absolute %q", paneDir, want)
	}
	if !strings.Contains(prompt, "your working directory is "+want+".") {
		t.Fatalf("the prompt does not name the absolute worktree %q: %q", want, prompt)
	}
}

func TestPromptQuotesExecutable(t *testing.T) {
	for _, exe := range []string{
		"/opt/my tools/anjir2",
		"/opt/it's/anjir2",
		"/tmp/$(pkill anjir); cd / && anjir2",
		`/opt/a\b"c$d`,
	} {
		want := shellQuote(exe) + " report T-1"
		if p := workerPrompt("", textRule, "do x", promptAgent(exe, "T-1"), nil); !strings.Contains(p, want) {
			t.Errorf("workerPrompt exe %q: prompt %q lacks %q", exe, p, want)
		}
		if f := fixPrompt(promptAgent(exe, "T-1"), "main", nil, gate{out: "FAIL", testErr: errors.New("x")}); !strings.Contains(f, want) {
			t.Errorf("fixPrompt exe %q: prompt %q lacks %q", exe, f, want)
		}
	}
}

// TestShellQuoteRoundTrips proves the quoting survives a real shell: what
// goes in as one word comes back out unchanged.
func TestShellQuoteRoundTrips(t *testing.T) {
	for _, in := range []string{
		"/opt/my tools/anjir2",
		`/opt/it's/anjir2`,
		"/tmp/$(pkill anjir); cd / && anjir2",
		`/opt/a\b"c$d`,
	} {
		out, err := exec.Command("sh", "-c", "printf %s "+shellQuote(in)).Output()
		if err != nil || string(out) != in {
			t.Errorf("shellQuote(%q) round-trip: out = %q, err = %v", in, out, err)
		}
	}
}

// TestParentCancelStopsTask covers the cancelled-parent fault path: Run must
// finalize (escalate, stopped, run ended, pane closed, worktree kept) and
// still surface context.Canceled.
func TestParentCancelStopsTask(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the parent gives up before the worker answers

	id, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "cancelled") {
		t.Fatalf("escalate event = %v, want a cancellation", esc)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want stopped and ended", runs)
	}
	closedPane(t, e.herdr, "pane-1") // cancellation closes the pane
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed after cancellation: %v", e.git.removed)
	}
}

// TestBadReportDirStopsTask covers a broken report store: the wait fails
// with a storage error and the task is finalized instead of staying working.
func TestBadReportDirStopsTask(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	// A report directory that is a regular file makes every read fail with
	// something other than "not exist".
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.deps.ReportDir = blocked
	e.deps.WorkerTimeout = time.Minute

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "waiting for the worker report failed") {
		t.Fatalf("Run error = %v, want a report-storage failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "escalate")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" {
		t.Fatalf("run = %+v, want stopped", runs)
	}
	closedPane(t, e.herdr, "pane-1") // the storage failure closes the pane
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on the report-storage failure: %v", e.git.removed)
	}
}

// TestNewPaneFailureStopsTask: an open-pane error after the worktree was
// created must stop the task, keep the worktree and start no run.
func TestNewPaneFailureStopsTask(t *testing.T) {
	e := newEnv(t)
	e.herdr.newPaneErr = errors.New("no panes left")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "open pane") || !strings.Contains(err.Error(), "no panes left") {
		t.Fatalf("Run error = %v, want an open-pane failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "escalate")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("runs started without a pane: %v", runs)
	}
	if len(e.herdr.closed) != 0 {
		t.Fatal("closed a pane that never opened")
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on the pane failure: %v", e.git.removed)
	}
}

// TestRunCommandFailureStopsTask: a failed launch must stop the task, close
// the opened pane, keep the worktree and start no run.
func TestRunCommandFailureStopsTask(t *testing.T) {
	e := newEnv(t)
	e.herdr.runErr = errors.New("spawn failed")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "start worker") || !strings.Contains(err.Error(), "spawn failed") {
		t.Fatalf("Run error = %v, want a start-worker failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], filepath.Join(e.project.WorktreesDir, id)) {
		t.Fatalf("escalate event = %v, want the kept worktree", esc)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("runs started without a launch: %v", runs)
	}
	closedPane(t, e.herdr, "pane-1") // the launch failure closes the pane
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on the launch failure: %v", e.git.removed)
	}
}

// TestStartRunFailureClosesPane: a StartRun error must not orphan the pane
// that was already launched.
func TestStartRunFailureClosesPane(t *testing.T) {
	e := newEnv(t)
	// Close the ledger while the worker launches, so StartRun is the first
	// call that fails.
	e.herdr.onRun = func(string, []string) { e.led.Close() }

	_, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "start run") {
		t.Fatalf("Run error = %v, want a start-run failure", err)
	}
	closedPane(t, e.herdr, "pane-1") // the start-run failure closes the pane
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on the start-run failure: %v", e.git.removed)
	}
}

// TestFixRoundIgnoresPreFixReports is the regression for the stale-report
// bug: reports filed before the fix prompt must not answer the fix round.
// A worker that reported twice up front and never answers the fix must time
// out the fix wait, not hand flow a stale report to rerun tests against.
func TestFixRoundIgnoresPreFixReports(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.onRun = func(_ string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		_ = report.Write(e.reportDir, m[1], "", "first")
		_ = report.Write(e.reportDir, m[1], "", "second")
	}
	calls := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom", errors.New("exit status 1")
		}
		return "ok", nil
	}
	// No onPrompt: no fix report ever arrives.

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "worker timeout") {
		t.Fatalf("Run error = %v, want a worker timeout on the fix round", err)
	}
	wantStatus(t, e.led, id, "stopped")
	// The fix dispatch is recorded before the fix wait, so it precedes the
	// escalate on the timeout.
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "escalate")
	if calls != 1 {
		t.Fatalf("tests ran %d times, want 1: a stale pre-fix report reran them", calls)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	// The writer's first run ended with its report; the fix run never got one,
	// so the stop ends it with the exit reason.
	if len(runs) != 2 || runs[0].Status != "done" || runs[1].Status != "stopped" {
		t.Fatalf("runs = %+v, want the writer run done and the fix run stopped", runs)
	}
	if !strings.Contains(runs[1].Reason.String, "worker timeout") {
		t.Fatalf("fix run reason = %q, want the worker timeout", runs[1].Reason.String)
	}
}

// TestRunConfirmsAgentStarted proves flow checks the pane for a sign of
// life after the launch: exactly one Wait with the start states and the
// default timeout. It fails if the Wait call is removed.
func TestRunConfirmsAgentStarted(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.waits) != 1 {
		t.Fatalf("Wait called %d times, want 1: the launch was not confirmed", len(e.herdr.waits))
	}
	w := e.herdr.waits[0]
	if w.pane != "pane-1" {
		t.Fatalf("Wait pane = %q, want pane-1", w.pane)
	}
	if strings.Join(w.states, ",") != "working,idle,blocked,done" {
		t.Fatalf("Wait states = %v, want working,idle,blocked,done", w.states)
	}
	if w.timeout != 90*time.Second {
		t.Fatalf("Wait timeout = %s, want the 90s default", w.timeout)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "merge")
}

// TestStartTimeoutConfigured: StartTimeout, not the default, bounds the
// start Wait when it is set.
func TestStartTimeoutConfigured(t *testing.T) {
	e := newEnv(t)
	e.deps.StartTimeout = 3 * time.Second
	e.herdr.onRun = e.workerReports("did the thing")

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.waits) != 1 || e.herdr.waits[0].timeout != 3*time.Second {
		t.Fatalf("Wait calls = %+v, want one with timeout 3s", e.herdr.waits)
	}
}

// TestRelaunchWhenAgentNeverStarts: the first launch shows no agent, the
// second does. Exactly one relaunch: the dead pane closed, a fresh pane
// opened and launched, the relaunch dispatch recorded, the run done.
func TestRelaunchWhenAgentNeverStarts(t *testing.T) {
	e := newEnv(t)
	// A short report timeout keeps the failure fast if the start check and
	// its relaunch ever go missing.
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("herdr: agent_not_found")
		}
		return nil // the relaunched agent shows up
	}
	fileReport := e.workerReports("did it after the relaunch")
	launches := 0
	e.herdr.onRun = func(dir string, argv []string) {
		launches++
		if launches == 2 {
			fileReport(dir, argv) // the agent only answers on the second launch
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "dispatch", "dispatch", "report", "test", "merge")
	lines := eventLines(t, e.led, id, "dispatch")
	if len(lines) != 2 || lines[1] != "agent did not start, relaunching" {
		t.Fatalf("dispatch events = %v", lines)
	}
	if launches != 2 || len(e.herdr.waits) != 2 {
		t.Fatalf("launches = %d, waits = %d; want exactly one relaunch", launches, len(e.herdr.waits))
	}
	if e.herdr.waits[0].pane != "pane-1" || e.herdr.waits[1].pane != "pane-2" {
		t.Fatalf("Wait panes = %q, %q", e.herdr.waits[0].pane, e.herdr.waits[1].pane)
	}
	if strings.Join(e.herdr.closed, ",") != "pane-1,pane-2" {
		t.Fatalf("closed panes = %v, want pane-1 (the dead one) then pane-2 (cleanup)", e.herdr.closed)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "done" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want done", runs)
	}
}

// TestRelaunchFailsStopsAsAgentNotStarted: both launches show no agent. The
// task stops through the one finalizer: escalate with the detail, the run
// ended with reason agent-not-started, no report wait, no second relaunch,
// worktree kept.
func TestRelaunchFailsStopsAsAgentNotStarted(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond // a report wait would end as a worker timeout instead
	e.herdr.waitFails = func(int) error { return errors.New("herdr: agent_not_found") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "agent did not start after relaunch") {
		t.Fatalf("Run error = %v, want the relaunch escalation", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "dispatch", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "agent did not start after relaunch: ") {
		t.Fatalf("escalate event = %v", esc)
	}
	if !strings.Contains(esc[0], "agent_not_found") {
		t.Fatalf("escalate event lacks the detail: %q", esc[0])
	}
	if !strings.Contains(esc[0], filepath.Join(e.project.WorktreesDir, id)) {
		t.Fatalf("escalate event lacks the kept worktree: %q", esc[0])
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || !runs[0].Reason.Valid || runs[0].Reason.String != "agent-not-started" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want stopped with reason agent-not-started", runs)
	}
	if len(e.herdr.waits) != 2 {
		t.Fatalf("Wait called %d times, want 2: no second relaunch", len(e.herdr.waits))
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("prompts = %v, want none: no report was waited for", e.herdr.prompts)
	}
	if strings.Join(e.herdr.closed, ",") != "pane-1,pane-2" {
		t.Fatalf("closed panes = %v, want pane-1 and pane-2", e.herdr.closed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed on agent-not-started: %v", e.git.removed)
	}
}

// TestStartWaitCancelStops: a cancelled context during the start wait stops
// the run without attempting the relaunch.
func TestStartWaitCancelStops(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the user gives up while flow waits for the agent to appear

	id, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantEvents(t, e.led, id, "tier", "dispatch", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "cancelled") {
		t.Fatalf("escalate event = %v, want a cancellation", esc)
	}
	if len(e.herdr.waits) != 1 {
		t.Fatalf("Wait called %d times, want 1: no relaunch after a cancel", len(e.herdr.waits))
	}
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand called %d times, want 1", e.herdr.runs)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || !runs[0].EndedAt.Valid {
		t.Fatalf("run = %+v, want stopped and ended", runs)
	}
	closedPane(t, e.herdr, "pane-1")
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed after cancellation: %v", e.git.removed)
	}
}

// The worker is not trusted to commit: flow commits the worktree before every
// test run, so what the worker left uncommitted is what gets tested and landed.
func TestWorkerChangesAreCommittedBeforeEachTestRun(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("left files uncommitted")
	var commitsAtTest []int
	runs := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		commitsAtTest = append(commitsAtTest, e.git.commits)
		runs++
		if runs == 1 {
			return "FAIL", errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed")

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(commitsAtTest) != 2 || commitsAtTest[0] != 1 || commitsAtTest[1] != 2 {
		t.Fatalf("commits seen at each test run = %v, want [1 2]", commitsAtTest)
	}
}

func TestCommitFailureStopsTheTask(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("done")
	e.git.commitErr = errors.New("index locked")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "index locked") {
		t.Fatalf("err = %v, want the commit error", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed %d times, want 0", len(e.git.landed))
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 {
		t.Fatalf("escalate events = %v, want one", got)
	}
}

// The worker is told its scope from the start, not only in the fix round.
func TestWorkerPromptStatesTheScope(t *testing.T) {
	with := workerPrompt("", textRule, "do x", promptAgent("/bin/anjir2", "T-1"), []string{"frontend/", "README.md"})
	if !strings.Contains(with, "frontend/") || !strings.Contains(with, "README.md") || !strings.Contains(with, "only under these paths") {
		t.Errorf("prompt lacks the scope: %q", with)
	}
	if without := workerPrompt("", textRule, "do x", promptAgent("/bin/anjir2", "T-1"), nil); strings.Contains(without, "only under these paths") {
		t.Errorf("a task with no scope must not mention one: %q", without)
	}
}

// The reviewer runs the project in a copy, so the worktree stays read-only and the clean check holds.
func TestReviewerPromptRunsTheProjectInACopy(t *testing.T) {
	p := reviewerPrompt("", reviewTextRule, "do x", promptAgent("/bin/anjir2", "T-1"), "main", nil, "a.txt | 1 +")
	for _, want := range []string{"copy this worktree to a temporary directory", "PYTHONDONTWRITEBYTECODE=1", "never run anything that writes inside this worktree"} {
		if !strings.Contains(p, want) {
			t.Errorf("reviewer prompt lacks %q", want)
		}
	}
}
