package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// scoped is a one-shot request limited to the given scope.
func scoped(scope ...string) Request {
	return Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", Scope: scope}
}

// changedSeq answers ChangedFiles with the given lists, one per call; the
// last list repeats.
func changedSeq(lists ...[]string) func(n int) []string {
	return func(n int) []string {
		if n > len(lists) {
			return lists[len(lists)-1]
		}
		return lists[n-1]
	}
}

func TestScopeViolationFixedLandsWithOneFixPrompt(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"frontend/src/a.ts", "tally/db.py"}, []string{"frontend/src/a.ts"})
	e.herdr.onPrompt = e.workerReportsAgain("restored tally/db.py")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "test", "merge")
	if got := eventLines(t, e.led, id, "test"); len(got) != 2 || got[0] != "scope: fail: tally/db.py" || got[1] != "pass: true" {
		t.Fatalf("test events = %q", got)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	if p := e.herdr.prompts[0]; !strings.Contains(p, "tally/db.py") || !strings.Contains(p, "git checkout main --") {
		t.Fatalf("fix prompt does not name the file and the restore command: %q", p)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
}

func TestScopeViolationPersistingAfterFixStops(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"tally/db.py"})
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") || !strings.Contains(err.Error(), "tally/db.py") {
		t.Fatalf("Run error = %v, want out of scope naming tally/db.py", err)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "report", "test", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "tally/db.py") {
		t.Fatalf("escalate = %q, want one line naming tally/db.py", esc)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
	if _, err := os.Stat(e.herdr.dir); err != nil {
		t.Fatalf("worktree gone: %v", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
}

func TestScopeAndTestFailureShareOneFixPrompt(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"frontend/src/a.ts", "tally/db.py"}, []string{"frontend/src/a.ts"})
	calls := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom, the test broke", errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed both")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one carrying both problems", len(e.herdr.prompts))
	}
	p := e.herdr.prompts[0]
	for _, want := range []string{"boom, the test broke", "tally/db.py", `report T-1`} {
		if !strings.Contains(p, want) {
			t.Fatalf("fix prompt lacks %q: %q", want, p)
		}
	}
	got := eventLines(t, e.led, id, "test")
	if len(got) != 3 || !isTestFailLine(got[0]) || got[1] != "scope: fail: tally/db.py" || got[2] != "pass: true" {
		t.Fatalf("test events = %q", got)
	}
	wantStatus(t, e.led, id, "done")
}

func TestEmptyScopeIgnoresChangedFiles(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"anything/at/all.txt", "tally/db.py"})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.prompts) != 0 {
		t.Fatalf("fix prompts = %d, want none without a scope", len(e.herdr.prompts))
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "merge")
	wantStatus(t, e.led, id, "done")
}

func TestReviewedScopeViolationStopsBeforeReviewer(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)
	e.git.changed = changedSeq([]string{"tally/db.py"})
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	req := reviewedReq()
	req.Scope = []string{"frontend/"}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "tally/db.py") {
		t.Fatalf("Run error = %v, want out of scope naming tally/db.py", err)
	}
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand calls = %d, want 1: the reviewer must not launch", e.herdr.runs)
	}
	for _, k := range kinds(t, e.led, id) {
		if k == "verdict" {
			t.Fatal("a verdict was recorded; the reviewer ran")
		}
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

func TestReviewerLaunchCarriesScopeDiffstatAndRunInstruction(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.git.stat = " frontend/src/a.ts | 2 +-\n 1 file changed\n"
	var reviewerArgv []string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerArgv = argv
		}
		route(dir, argv)
	}

	req := reviewedReq()
	req.Scope = []string{"frontend/"}
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if reviewerArgv == nil {
		t.Fatal("reviewer was not launched")
	}
	p := reviewerArgv[len(reviewerArgv)-1]
	for _, want := range []string{"frontend/", "frontend/src/a.ts | 2 +-", "exercise", "blocking finding", "temporary directory outside it", "PYTHONDONTWRITEBYTECODE=1"} {
		if !strings.Contains(p, want) {
			t.Errorf("reviewer prompt lacks %q:\n%s", want, p)
		}
	}
}

// TestRenameOutOfScopeIsAViolation uses real git: the worker moves a file
// from inside the scope to outside it, and the fix round does not restore it,
// so the task stops naming the new path.
func TestRenameOutOfScopeIsAViolation(t *testing.T) {
	e := newEnv(t)
	e.repo = initRepo(t)
	if err := os.MkdirAll(filepath.Join(e.repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.repo, "src", "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, e.repo, "add", "src/a.txt")
	git(t, e.repo, "commit", "-m", "add src")
	e.deps.Git = Gitx{}
	e.herdr.onRun = func(dir string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		if err := os.MkdirAll(filepath.Join(dir, "out"), 0o755); err != nil {
			t.Errorf("mkdir: %v", err)
		}
		git(t, dir, "mv", "src/a.txt", "out/a.txt")
		git(t, dir, "commit", "-m", "worker: move a.txt out")
		_ = report.Write(e.reportDir, m[1], "", "moved it")
	}
	e.herdr.onPrompt = e.workerReportsAgain("did not restore it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("src/"))
	if err == nil || !strings.Contains(err.Error(), "out/a.txt") {
		t.Fatalf("Run error = %v, want out of scope naming out/a.txt", err)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "out/a.txt") {
		t.Fatalf("escalate = %q, want one line naming out/a.txt", esc)
	}
	if !gitFails(t, e.repo, "cat-file", "-e", "main:out/a.txt") {
		t.Fatal("out/a.txt landed on main")
	}
	wantStatus(t, e.led, id, "stopped")
}

// TestChangedFilesErrorStopsBeforeLanding: when the changed files cannot be
// listed the scope is unknown, so the task stops and nothing lands.
func TestChangedFilesErrorStopsBeforeLanding(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changedErr = errors.New("no diff")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil || !strings.Contains(err.Error(), "list changed files") {
		t.Fatalf("Run error = %v, want the changed-files failure", err)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	wantStatus(t, e.led, id, "stopped")
}

// TestReviewFixOutOfScopeStopsTheTask: the gate passes, the reviewer blocks,
// and the one review fix leaves the scope; the task stops without a second
// review or a land.
func TestReviewFixOutOfScopeStopsTheTask(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it, and touched tally")
	e.git.changed = changedSeq(nil, []string{"tally/db.py"})

	req := reviewedReq()
	req.Scope = []string{"frontend/"}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "out of scope after the review fix") {
		t.Fatalf("Run error = %v, want out of scope after the review fix", err)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	if e.herdr.runs != 2 {
		t.Fatalf("RunCommand calls = %d, want 2 (worker and one reviewer)", e.herdr.runs)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	wantStatus(t, e.led, id, "stopped")
}

// Tests and scope can both still fail after the fix round: the stop must name
// the offending files as well as the test failure.
func TestPersistentTestAndScopeFailuresAreBothReported(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = changedSeq([]string{"tally/db.py"})
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		return "FAIL", errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil || !strings.Contains(err.Error(), "test failed twice") || !strings.Contains(err.Error(), "tally/db.py") {
		t.Fatalf("Run error = %v, want the test failure and tally/db.py", err)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "test failed twice") || !strings.Contains(esc[0], "tally/db.py") {
		t.Fatalf("escalate = %q, want one line with both reasons", esc)
	}
	wantStatus(t, e.led, id, "stopped")
}

// A task can carry its own test command: a frontend task is verified by its
// build, not by the backend unit tests the project test_cmd runs.
func TestRequestTestCmdReplacesTheProjectTestCmd(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	var ran []string
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		ran = append(ran, cmd)
		return "ok", nil
	}
	req := Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", TestCmd: "  pnpm build  "}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(ran) != 1 || ran[0] != "pnpm build" {
		t.Fatalf("test commands run = %q, want [pnpm build]", ran)
	}
	if got := eventLines(t, e.led, id, "test"); len(got) != 1 || got[0] != "pass: pnpm build" {
		t.Fatalf("test events = %q, want [pass: pnpm build]", got)
	}

	e2 := newEnv(t)
	e2.herdr.onRun = e2.workerReports("did it")
	ran = nil
	e2.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		ran = append(ran, cmd)
		return "ok", nil
	}
	if _, err := Run(context.Background(), e2.deps, e2.repo, e2.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(ran) != 1 || ran[0] != e2.project.TestCmd {
		t.Fatalf("without an override the project command runs: got %q, want %q", ran, e2.project.TestCmd)
	}
}

// gateLogPath returns the output path named in a failing test event line.
func gateLogPath(t *testing.T, line string) string {
	t.Helper()
	const marker = "(output: "
	i := strings.Index(line, marker)
	if i < 0 {
		t.Fatalf("event line %q names no output path", line)
	}
	rest := line[i+len(marker):]
	j := strings.LastIndex(rest, ")")
	if j < 0 {
		t.Fatalf("event line %q has no closing paren", line)
	}
	return rest[:j]
}

// gateLogFile returns the file that a failing test event line names, as an
// absolute path. The line keeps the absolute output path when it fits
// maxGateLine, and otherwise the path relative to the report inbox ("inbox/..."),
// so a test must accept both forms.
func gateLogFile(t *testing.T, reportDir, line string) string {
	t.Helper()
	path := gateLogPath(t, line)
	if filepath.IsAbs(path) {
		return path
	}
	rel, ok := strings.CutPrefix(path, "inbox"+string(filepath.Separator))
	if !ok {
		t.Fatalf("gate log path %q is neither absolute nor inbox-relative", path)
	}
	return filepath.Join(reportDir, rel)
}

// isTestFailLine reports whether line is the test event of a failing test
// command. The command text may be cut to fit maxGateLine, so the test matches
// the prefix and the outcome, not the command.
func isTestFailLine(line string) bool {
	return strings.HasPrefix(line, "fail: ") && (strings.Contains(line, " (output: ") || strings.Contains(line, ": exit status 1"))
}

// A very long output path must not push the event line past maxGateLine or
// lose its "fail: " prefix: the line keeps the inbox-relative path when that
// fits, and when even the file name does not fit, it cuts the note and stays
// within the limit.
func TestGateFailLineStaysWithinLimitForAVeryLongPath(t *testing.T) {
	long := "/" + strings.Repeat("a-very-long-temp-folder-name/", 12)
	cases := []struct {
		name  string
		saved string
		want  string
	}{
		{
			name:  "inbox-relative path fits",
			saved: filepath.Join(long, "T-1", "gate-1.log"),
			want:  "(output: " + filepath.Join("inbox", "T-1", "gate-1.log") + ")",
		},
		{
			name:  "file name alone is too long",
			saved: filepath.Join(long, "T-1", strings.Repeat("g", 300)+".log"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := gateFailLine("grep -qx done feature.txt", errors.New("exit status 1"), tc.saved, long, nil)
			if !strings.HasPrefix(line, "fail: ") {
				t.Fatalf("event line = %q, want the fail prefix", line)
			}
			if n := len([]rune(line)); n > maxGateLine {
				t.Fatalf("event line has %d runes, want at most %d: %q", n, maxGateLine, line)
			}
			if !isTestFailLine(line) {
				t.Fatalf("event line = %q, want a test failure naming the output", line)
			}
			if tc.want != "" && !strings.Contains(line, tc.want) {
				t.Fatalf("event line = %q, want it to contain %q", line, tc.want)
			}
		})
	}
}

// gateLogs lists the gate logs of a task in the report inbox.
func gateLogs(t *testing.T, dir, id string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, id, "gate-*.log"))
	if err != nil {
		t.Fatalf("Glob: %v", err)
	}
	return names
}

// A failing test command keeps its full output in the task inbox: the file
// holds exactly the output, is private, and the event line names it while the
// stop reason stays the test failure. The fix round's failure writes a second
// file.
func TestGateFailureKeepsFullOutput(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	out := "line one\nline two\nFAIL\n"
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		return out, errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("still broken")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil || !strings.Contains(err.Error(), "test failed twice: true: test command \"true\": exit status 1") {
		t.Fatalf("Run error = %v, want the unchanged test failure", err)
	}
	lines := eventLines(t, e.led, id, "test")
	if len(lines) != 2 {
		t.Fatalf("test events = %q, want two failures", lines)
	}
	var paths []string
	for _, line := range lines {
		if !isTestFailLine(line) {
			t.Fatalf("event line = %q, want the fail prefix and the exit status", line)
		}
		if n := len([]rune(line)); n > maxGateLine {
			t.Fatalf("event line has %d runes, want at most %d: %q", n, maxGateLine, line)
		}
		path := gateLogFile(t, e.reportDir, line)
		if !strings.HasPrefix(path, filepath.Join(e.reportDir, id)+string(filepath.Separator)) {
			t.Fatalf("gate log path = %q, want under the task inbox", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s): %v", path, err)
		}
		if string(data) != out {
			t.Fatalf("gate log = %q, want the full output %q", data, out)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat(%s): %v", path, err)
		}
		if perm := info.Mode().Perm(); !testenv.HasPerm(info, 0o600) {
			t.Fatalf("gate log mode = %o, want 600", perm)
		}
		paths = append(paths, path)
	}
	if paths[0] == paths[1] {
		t.Fatalf("both failures wrote %q, want two files", paths[0])
	}
	if got := gateLogs(t, e.reportDir, id); len(got) != 2 {
		t.Fatalf("gate logs = %q, want two", got)
	}
	wantStatus(t, e.led, id, "stopped")
}

// A passing gate writes no file.
func TestPassingGateWritesNoLog(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := gateLogs(t, e.reportDir, id); len(got) != 0 {
		t.Fatalf("gate logs = %q, want none", got)
	}

	// The gate after a review fix passes too: still no file.
	e2 := newEnv(t)
	withOther(&e2)
	var n reviewLaunches
	e2.herdr.onRun = verifyRoutes(e2, e2.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e2.herdr.onPrompt = e2.workerReportsAgain("fixed it")
	id2, err := Run(context.Background(), e2.deps, e2.repo, e2.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := gateLogs(t, e2.reportDir, id2); len(got) != 0 {
		t.Fatalf("gate logs after the review fix = %q, want none", got)
	}
}

// The gate log is not a report: report.Wait never returns it and report.Filed
// never counts it, so the flow and the watchdog keep waiting for a real one.
func TestGateLogIsNotAReport(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		return "FAIL", errors.New("exit status 1")
	}
	e.herdr.onPrompt = e.workerReportsAgain("still broken")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err == nil {
		t.Fatal("Run succeeded, want the test failure")
	}
	if got := gateLogs(t, e.reportDir, id); len(got) != 2 {
		t.Fatalf("gate logs = %q, want two", got)
	}
	// A fresh inbox holding only the gate log: the run's own consumed reports
	// would count for Filed by design.
	inbox := t.TempDir()
	if err := os.MkdirAll(filepath.Join(inbox, id), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	for _, path := range gateLogs(t, e.reportDir, id) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if err := os.WriteFile(filepath.Join(inbox, id, filepath.Base(path)), data, 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if text, err := report.Wait(ctx, inbox, id, "", 10*time.Millisecond); err == nil {
		t.Fatalf("report.Wait returned %q, want a timeout", text)
	}
	if report.Filed(inbox, id, "", time.Unix(0, 0)) {
		t.Fatal("report.Filed = true for a gate log")
	}
	if report.Filed(inbox, id, "reviewer", time.Unix(0, 0)) {
		t.Fatal("report.Filed = true for a gate log as a reviewer report")
	}
}

// A failure after the review fix writes its own file, next to the first gate's.
func TestReviewFixFailureWritesSecondLog(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 2 {
			return "ok", nil
		}
		return "FAIL after the review fix", errors.New("exit status 1")
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "test failed after the review fix") {
		t.Fatalf("Run error = %v, want the review-fix test failure", err)
	}
	if got := gateLogs(t, e.reportDir, id); len(got) != 2 {
		t.Fatalf("gate logs = %q, want two", got)
	}
	var fails []string
	for _, line := range eventLines(t, e.led, id, "test") {
		if strings.HasPrefix(line, "fail: ") {
			fails = append(fails, line)
		}
	}
	if len(fails) != 2 {
		t.Fatalf("test failures = %q, want two", fails)
	}
	for _, line := range fails {
		if data, err := os.ReadFile(gateLogFile(t, e.reportDir, line)); err != nil || !strings.Contains(string(data), "FAIL") {
			t.Fatalf("gate log of %q = %q, %v", line, data, err)
		}
	}
	wantStatus(t, e.led, id, "stopped")
}

// An unwritable inbox does not hide the test failure: the task stops with its
// original reason and the event says the output was not saved.
func TestGateLogWriteFailureKeepsTheTestFailure(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	folder := filepath.Join(e.reportDir, "T-1")
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "ok", nil
		}
		// A file where the task folder should be makes the log unwritable.
		if err := os.RemoveAll(folder); err != nil {
			t.Fatalf("RemoveAll: %v", err)
		}
		if err := os.WriteFile(folder, []byte("not a directory"), 0o600); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
		return "FAIL", errors.New("exit status 1")
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "test failed after the review fix: test command \"true\": exit status 1") {
		t.Fatalf("Run error = %v, want the unchanged test failure", err)
	}
	var fails []string
	for _, line := range eventLines(t, e.led, id, "test") {
		if strings.HasPrefix(line, "fail: ") {
			fails = append(fails, line)
		}
	}
	if len(fails) != 1 || !strings.Contains(fails[0], "(output not saved: ") {
		t.Fatalf("test failures = %q, want one line noting the unsaved output", fails)
	}
	if strings.Contains(fails[0], "(output: ") {
		t.Fatalf("test event = %q, want no output path", fails[0])
	}
	if n := len([]rune(fails[0])); n > maxGateLine {
		t.Fatalf("event line has %d runes, want at most %d: %q", n, maxGateLine, fails[0])
	}
	wantStatus(t, e.led, id, "stopped")
}

// A long report inbox must not cost the event its path: the line names the log
// relative to the inbox, whole, and keeps the cause and the command.
func TestGateFailureLongInboxKeepsAUsablePath(t *testing.T) {
	e := newEnv(t)
	long := filepath.Join(t.TempDir(), strings.Repeat("a-very-long-inbox-folder-", 8))
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	e.reportDir = long
	e.deps.ReportDir = long
	e.herdr.onRun = e.workerReports("did it")
	out := "FAIL: boom\nsecond line\n"
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return out, errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("frontend/"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	lines := eventLines(t, e.led, id, "test")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "fail: ") {
		t.Fatalf("test events = %q, want one failure then a pass", lines)
	}
	line := lines[0]
	if n := len([]rune(line)); n > maxGateLine {
		t.Fatalf("event line has %d runes, want at most %d: %q", n, maxGateLine, line)
	}
	if !strings.Contains(line, "exit status 1") {
		t.Fatalf("event line = %q, want the test cause", line)
	}
	path := gateLogPath(t, line)
	rel, ok := strings.CutPrefix(path, "inbox"+string(filepath.Separator))
	if !ok {
		t.Fatalf("gate log path = %q, want the inbox-relative form", path)
	}
	if !strings.HasPrefix(rel, id+string(filepath.Separator)) {
		t.Fatalf("gate log path = %q, want it under the task folder", path)
	}
	data, err := os.ReadFile(filepath.Join(long, rel))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != out {
		t.Fatalf("gate log = %q, want the full output %q", data, out)
	}
}
