package flow

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/report"
)

// f3UserRulesHeader is the exact header the *WithRules prompts add.
const f3UserRulesHeader = "\n\nUser rules (the user's words; they win over this prompt where they apply):\n"

// f3ReviewTestsPrefix is the literal prefix of reviewTestsLine.
const f3ReviewTestsPrefix = "scope: tests for the reviewer: "

// f3HeadErrGit answers Head with a fixed error and counts the calls.
type f3HeadErrGit struct {
	*fakeGit
	err   error
	calls int
}

func (g *f3HeadErrGit) Head(_, _ string) (string, error) {
	g.calls++
	return "", g.err
}

// f3BaseGit records the base-branch lookups a continue makes.
type f3BaseGit struct {
	*fakeGit
	currentBranchCalls int
	mergeBaseArgs      [][2]string
}

func (g *f3BaseGit) CurrentBranch(repo string) (string, error) {
	g.currentBranchCalls++
	return g.fakeGit.CurrentBranch(repo)
}

func (g *f3BaseGit) MergeBase(repo, a, b string) (string, error) {
	g.mergeBaseArgs = append(g.mergeBaseArgs, [2]string{a, b})
	return g.fakeGit.MergeBase(repo, a, b)
}

// f3GateFixRig is a task whose first gate fails and whose fix report answers
// the fix prompt, so gateWork reaches its post-fix checkpoint.
func f3GateFixRig(t *testing.T) (env, string, work) {
	t.Helper()
	e := newEnv(t)
	id, err := e.led.NewTask("F3 gate fix", TierOneShot, "t/1-f3-gate-fix")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "FAIL: boom", errors.New("exit status 1")
		}
		return "ok", nil
	}
	e.herdr.onPrompt = func(string) {
		if err := report.Write(e.reportDir, id, "", "fixed it"); err != nil {
			t.Errorf("write fix report: %v", err)
		}
	}
	w := work{
		id: id, repo: e.repo, dir: t.TempDir(), base: "main", branch: "t/1-f3-gate-fix",
		pane: "worker", harness: "fake", seat: "code-writer", testCmd: "fake-test",
		runs: newRunBook(e.led),
		note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
	}
	return e, id, w
}

// f3HasStage reports whether the task has a checkpoint of the given stage.
func f3HasStage(t *testing.T, e env, id, stage string) bool {
	t.Helper()
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage == stage {
			return true
		}
	}
	return false
}

// f3ContinueDispatch returns the one continue dispatch line of a task.
func f3ContinueDispatch(t *testing.T, e env, id string) string {
	t.Helper()
	var got []string
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if strings.HasPrefix(line, "continue:") {
			got = append(got, line)
		}
	}
	if len(got) != 1 {
		t.Fatalf("continue dispatch lines = %q, want exactly one", got)
	}
	return got[0]
}

// TestF3ScopeNoteError pins the scope note of noteGate: the exact line, the
// test kind, and the callback error returned as it is.
func TestF3ScopeNoteError(t *testing.T) {
	sentinel := errors.New("note failed")
	var calls []struct{ kind, line string }
	note := func(kind, line string) error {
		calls = append(calls, struct{ kind, line string }{kind, line})
		return sentinel
	}
	err := noteGate(gate{off: []string{"outside.go"}}, t.TempDir(), "T-1", note)
	if !errors.Is(err, sentinel) {
		t.Fatalf("noteGate error = %v, want the note sentinel", err)
	}
	if len(calls) != 1 || calls[0].kind != "test" || calls[0].line != "scope: fail: outside.go" {
		t.Fatalf("note calls = %+v, want one test line naming the scope", calls)
	}
	// A nil callback error is a passing note.
	if err := noteGate(gate{off: []string{"outside.go"}}, t.TempDir(), "T-1", func(string, string) error { return nil }); err != nil {
		t.Fatalf("noteGate with a nil note error = %v, want nil", err)
	}
}

// TestF3ReviewerTestsLineCount pins the count of the "... and N more" tail and
// the 200-rune cut of reviewTestsLine on three lists that each stop at exactly
// maxGateLine runes: one that keeps five paths and names the two it drops, one
// that keeps only the first path of nine, and one that keeps its first path of
// two. The count is over all paths, not over the loop step that stopped.
func TestF3ReviewerTestsLineCount(t *testing.T) {
	long, mid, tiny := strings.Repeat("a", 105), strings.Repeat("b", 10), strings.Repeat("c", 1)
	wide := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = tiny
		}
		return out
	}
	// Case 2 and 3 keep a 153-rune path: 31 + 153 + 16 = 200 runes.
	far := strings.Repeat("d", 153)
	cases := []struct {
		name  string
		paths []string
		want  string
	}{
		{
			name:  "five kept of seven",
			paths: []string{long, mid, mid, mid, mid, mid, mid},
			want:  f3ReviewTestsPrefix + strings.Join([]string{long, mid, mid, mid, mid}, ", ") + ", ... and 2 more",
		},
		{
			name:  "one kept of nine",
			paths: append([]string{far}, wide(8)...),
			want:  f3ReviewTestsPrefix + far + ", ... and 8 more",
		},
		{
			name:  "one kept of two",
			paths: []string{far, strings.Repeat("e", 40)},
			want:  f3ReviewTestsPrefix + far + ", ... and 1 more",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Each want lands on the cut, so a case that drifted off it is
			// caught here instead of passing on a shorter list.
			if n := utf8.RuneCountInString(c.want); n != maxGateLine {
				t.Fatalf("want is %d runes, want the %d-rune cut", n, maxGateLine)
			}
			if got := reviewTestsLine(c.paths); got != c.want {
				t.Fatalf("reviewTestsLine = %q, want %q", got, c.want)
			}
		})
	}
}

// TestF3ReviewerTestsLineLimit pins the 200-rune boundary of reviewTestsLine:
// exactly 200 runes stay whole, and a longer list names whole paths and the
// exact remaining count.
func TestF3ReviewerTestsLineLimit(t *testing.T) {
	pad := maxGateLine - len([]rune(f3ReviewTestsPrefix))
	if pad <= 0 {
		t.Fatalf("prefix %q leaves no room", f3ReviewTestsPrefix)
	}
	ascii := func(n int) string { return strings.Repeat("a", n) }
	multi := func(n int) string { return strings.Repeat("é", n) }
	cases := []struct {
		name  string
		paths []string
		want  string
	}{
		{"199 ascii", []string{ascii(pad - 1)}, f3ReviewTestsPrefix + ascii(pad-1)},
		{"200 ascii", []string{ascii(pad)}, f3ReviewTestsPrefix + ascii(pad)},
		{"201 ascii", []string{ascii(pad + 1)}, f3ReviewTestsPrefix + "... and 1 more"},
		{"199 multibyte", []string{multi(pad - 1)}, f3ReviewTestsPrefix + multi(pad-1)},
		{"200 multibyte", []string{multi(pad)}, f3ReviewTestsPrefix + multi(pad)},
		{"201 multibyte", []string{multi(pad + 1)}, f3ReviewTestsPrefix + "... and 1 more"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := reviewTestsLine(c.paths); got != c.want {
				t.Fatalf("reviewTestsLine = %q, want %q", got, c.want)
			}
		})
	}
	// A list over the limit names whole paths and the exact remaining count.
	paths := []string{ascii(100), strings.Repeat("b", 100), strings.Repeat("c", 100)}
	want := f3ReviewTestsPrefix + paths[0] + ", ... and 2 more"
	if got := reviewTestsLine(paths); got != want {
		t.Fatalf("reviewTestsLine over the limit = %q, want %q", got, want)
	}
}

// TestF3ScopeHeldDetails pins the ownership suffix of scopeErr: no held path
// adds no suffix, and a held path names its owner.
func TestF3ScopeHeldDetails(t *testing.T) {
	got := scopeErr("after the fix", gate{off: []string{"outside.go"}}).Error()
	want := "after the fix: outside the scope: outside.go"
	if got != want {
		t.Fatalf("scopeErr without held = %q, want %q", got, want)
	}
	got = scopeErr("after the fix", gate{off: []string{"outside.go"}, held: []string{"docs/x.md"}, owners: []string{"doc-writer"}}).Error()
	want = "after the fix: outside the scope: outside.go; docs/x.md belong to the doc-writer seat"
	if got != want {
		t.Fatalf("scopeErr with held = %q, want %q", got, want)
	}
}

// TestF3FixedCheckpointError pins the post-fix checkpoint write: a Head failure
// is returned as an outside cause and writes no fixed checkpoint.
func TestF3FixedCheckpointError(t *testing.T) {
	sentinel := errors.New("head failed")
	e, id, w := f3GateFixRig(t)
	git := &f3HeadErrGit{fakeGit: e.git, err: sentinel}
	e.deps.Git = git
	fixed, err := e.deps.gateWork(context.Background(), w)
	if !fixed {
		t.Fatal("gateWork fixed = false, want the fix round used")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("gateWork error = %v, want the Head sentinel", err)
	}
	if !isOutside(err) {
		t.Fatalf("gateWork error = %v, want an outside cause", err)
	}
	if git.calls != 1 {
		t.Fatalf("Head calls = %d, want 1 (the checkpoint only)", git.calls)
	}
	if f3HasStage(t, e, id, "fixed") {
		t.Fatal("a fixed checkpoint was written after the Head failure")
	}
	// A normal Head writes the fixed checkpoint.
	e2, id2, w2 := f3GateFixRig(t)
	fixed, err = e2.deps.gateWork(context.Background(), w2)
	if !fixed || err != nil {
		t.Fatalf("gateWork with a normal Head = (%v, %v), want (true, nil)", fixed, err)
	}
	if !f3HasStage(t, e2, id2, "fixed") {
		t.Fatal("no fixed checkpoint after a passing post-fix gate")
	}
}

// TestF3FixCommitError pins the fix commit: a commit failure is returned as an
// outside cause and writes no fixed checkpoint.
func TestF3FixCommitError(t *testing.T) {
	sentinel := errors.New("commit failed")
	e, id, w := f3GateFixRig(t)
	e.git.commitErr = sentinel
	fixed, err := e.deps.gateWork(context.Background(), w)
	if !fixed {
		t.Fatal("gateWork fixed = false, want the fix round used")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("gateWork error = %v, want the commit sentinel", err)
	}
	if !isOutside(err) {
		t.Fatalf("gateWork error = %v, want an outside cause", err)
	}
	if f3HasStage(t, e, id, "fixed") {
		t.Fatal("a fixed checkpoint was written after the commit failure")
	}
	// A normal commit writes the fixed checkpoint.
	e2, id2, w2 := f3GateFixRig(t)
	fixed, err = e2.deps.gateWork(context.Background(), w2)
	if !fixed || err != nil {
		t.Fatalf("gateWork with a normal commit = (%v, %v), want (true, nil)", fixed, err)
	}
	if !f3HasStage(t, e2, id2, "fixed") {
		t.Fatal("no fixed checkpoint after a passing post-fix gate")
	}
}

// TestF3ReviewCapBoundaries pins the cap comparisons of pickReviewLane: a zero
// cap is no cap, changed == cap fits, cap+1 is over, and an alternative fits at
// exactly its cap.
func TestF3ReviewCapBoundaries(t *testing.T) {
	// A zero cap with a waiver and a positive changed count keeps the primary
	// and records no waiver line.
	lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, map[string]int{"glm": 0}, 512, "D-9", nil, time.Time{})
	if !ok || lane != glmLane || line != "" {
		t.Fatalf("zero cap with waiver: lane = %+v, line = %q, ok = %v; want the primary and no line", lane, line, ok)
	}
	// changed == cap with a waiver keeps the primary and records no over-cap line.
	lane, line, ok = pickReviewLane(glmLane, []Lane{solLane}, glmCaps, 300, "D-9", nil, time.Time{})
	if !ok || lane != glmLane || line != "" {
		t.Fatalf("changed == cap with waiver: lane = %+v, line = %q, ok = %v; want the primary and no line", lane, line, ok)
	}
	// cap+1 with a waiver records the waiver line.
	lane, line, ok = pickReviewLane(glmLane, []Lane{solLane}, glmCaps, 301, "D-9", nil, time.Time{})
	want := "lane review other/glm kept over cap 300 (301 lines) by D-9"
	if !ok || lane != glmLane || line != want {
		t.Fatalf("cap+1 with waiver: lane = %+v, line = %q, ok = %v; want %q", lane, line, ok, want)
	}
	// An alternative whose cap equals the changed count is selected.
	caps := map[string]int{"glm": 300, "sol-model": 512}
	lane, line, ok = pickReviewLane(glmLane, []Lane{solLane}, caps, 512, "", nil, time.Time{})
	want = "lane review other/glm -> sol/sol-model: 512 changed lines over cap 300"
	if !ok || lane != solLane || line != want {
		t.Fatalf("alt cap == changed: lane = %+v, line = %q, ok = %v; want %q", lane, line, ok, want)
	}
	// An alternative whose cap is one line short is refused.
	caps = map[string]int{"glm": 300, "sol-model": 511}
	if lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, caps, 512, "", nil, time.Time{}); ok {
		t.Fatalf("alt cap changed-1: lane = %+v, line = %q, ok = true; want no lane", lane, line)
	}
}

// TestF3ReviewCapStage pins the cap pick at the review stage: a capped primary
// with a fitting alternative switches the reviewer run, and a task with no cap,
// no waiver and no window reads no changed lines.
func TestF3ReviewCapStage(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.project.Models = map[string]config.ModelOverride{"glm": {MaxChangedLines: 300}}
	e.git.changedLines = 512
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "code-reviewer" || runs[1].Harness != solLane.Harness || runs[1].Model != solLane.Model || !runs[1].Actor.Valid || runs[1].Actor.String != "act-sol" {
		t.Fatalf("runs = %+v, want the reviewer on sol/sol-model with act-sol", runs)
	}
	lines := eventLines(t, e.led, id, "lane")
	want := "lane review other/glm -> sol/sol-model: 512 changed lines over cap 300"
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("lane events = %q, want %q", lines, want)
	}
	if e.git.changedLinesCalls != 1 {
		t.Fatalf("ChangedLines calls = %d, want 1", e.git.changedLinesCalls)
	}
	// No caps, no waiver and no window: the cap pick reads no changed lines.
	e2 := newEnv(t)
	withOther(&e2)
	e2.herdr.onRun = routeRuns(e2, e2.workerReports("did the thing"), okVerdict)
	if _, err := Run(context.Background(), e2.deps, e2.repo, e2.project, reviewedReq()); err != nil {
		t.Fatalf("Run without caps: %v", err)
	}
	if e2.git.changedLinesCalls != 0 {
		t.Fatalf("ChangedLines calls without caps = %d, want 0", e2.git.changedLinesCalls)
	}
}

// TestF3ContinueBaseBranch pins the base-branch resolution of a continue: an
// empty project base reads the main checkout's branch, a configured base skips
// the lookup, and a dry run writes nothing.
func TestF3ContinueBaseBranch(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, reviewedReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.git.branch = "develop"
	git := &f3BaseGit{fakeGit: e.git}
	e.deps.Git = git
	e.project.BaseBranch = ""
	before := len(kinds(t, e.led, id))
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, true); err != nil {
		t.Fatalf("Continue dry run: %v", err)
	}
	if git.currentBranchCalls != 1 {
		t.Fatalf("CurrentBranch calls = %d, want 1", git.currentBranchCalls)
	}
	if len(git.mergeBaseArgs) != 1 || git.mergeBaseArgs[0][0] != "develop" {
		t.Fatalf("MergeBase args = %v, want the resolved base develop", git.mergeBaseArgs)
	}
	if after := len(kinds(t, e.led, id)); after != before {
		t.Fatalf("events = %d, want the %d before the dry run", after, before)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || e.herdr.panes != 0 || e.herdr.runs != 0 || e.git.commits != 0 {
		t.Fatal("a dry run launched work")
	}
	// A configured base skips the lookup and reaches MergeBase.
	e2 := newEnv(t)
	id2, _ := seedStopped(t, e2, reviewedReq())
	addCheckpoint(t, e2, id2, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e2.git.branch = "develop"
	git2 := &f3BaseGit{fakeGit: e2.git}
	e2.deps.Git = git2
	e2.project.BaseBranch = "release"
	if _, err := Continue(context.Background(), e2.deps, e2.repo, e2.project, id2, true); err != nil {
		t.Fatalf("Continue dry run with a configured base: %v", err)
	}
	if git2.currentBranchCalls != 0 {
		t.Fatalf("CurrentBranch calls with a configured base = %d, want 0", git2.currentBranchCalls)
	}
	if len(git2.mergeBaseArgs) != 1 || git2.mergeBaseArgs[0][0] != "release" {
		t.Fatalf("MergeBase args = %v, want the configured base release", git2.mergeBaseArgs)
	}
}

// TestF3ContinueDispatchCounts pins the three continue dispatch lines and their
// count: a hand writer, an ordinary dead-client crash, and a hand writer that
// crashed.
func TestF3ContinueDispatchCounts(t *testing.T) {
	t.Run("hand writer", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := reviewedReq()
		r.Seat = "code-writer"
		r.Scope = []string{"internal/flow/"}
		id, _ := seedHandWriter(t, e, r)
		e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
		handReport(t, e, id)
		e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue: continued after a hand writer (1 of 3)"
		if got := f3ContinueDispatch(t, e, id); got != want {
			t.Fatalf("continue dispatch = %q, want %q", got, want)
		}
	})
	t.Run("ordinary crash", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedStopped(t, e, handReq())
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
		e.deps.PID = func() int { return 9999 }
		e.deps.ClientAlive = func(int) bool { return false }
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetClientPID(id, 4242); err != nil {
			t.Fatal(err)
		}
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue: at land after a client crash (pid 4242) (1 of 3)"
		if got := f3ContinueDispatch(t, e, id); got != want {
			t.Fatalf("continue dispatch = %q, want %q", got, want)
		}
	})
	t.Run("hand writer crash", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		r := reviewedReq()
		r.Seat = "code-writer"
		id, _ := seedHandWriter(t, e, r)
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetClientPID(id, 4242); err != nil {
			t.Fatal(err)
		}
		if err := e.led.AddEvent(id, "report", "hand work"); err != nil {
			t.Fatal(err)
		}
		if err := e.led.AddEvent(id, "dispatch", "hand commit: from sha-1"); err != nil {
			t.Fatal(err)
		}
		e.git.headFn = func(int) string { return "sha-2" }
		e.deps.PID = func() int { return 9999 }
		e.deps.ClientAlive = func(int) bool { return false }
		e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
			t.Fatalf("Continue: %v", err)
		}
		want := "continue: continued after a hand writer, after a client crash (pid 4242) (1 of 3)"
		if got := f3ContinueDispatch(t, e, id); got != want {
			t.Fatalf("continue dispatch = %q, want %q", got, want)
		}
	})
}

// TestF3ReviewerTestListLimit pins the 20-path boundary of outsideTestsBlock:
// 20 names are all listed, 21 names the first 20 and one more, and an empty
// list adds no block.
func TestF3ReviewerTestListLimit(t *testing.T) {
	paths := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("test/file-%02d_test.go", i)
		}
		return out
	}
	block := outsideTestsBlock(paths(20))
	if !strings.Contains(block, strings.Join(paths(20), ", ")) {
		t.Fatalf("block with 20 names lacks the full list: %q", block)
	}
	if strings.Contains(block, ", ... and") {
		t.Fatalf("block with 20 names carries a more count: %q", block)
	}
	block = outsideTestsBlock(paths(21))
	want := strings.Join(paths(20), ", ") + ", ... and 1 more"
	if !strings.Contains(block, want) {
		t.Fatalf("block with 21 names = %q, want %q", block, want)
	}
	if strings.Contains(block, paths(21)[20]) {
		t.Fatalf("block with 21 names names the 21st path: %q", block)
	}
	if got := outsideTestsBlock(nil); got != "" {
		t.Fatalf("empty block = %q, want empty", got)
	}
}

// TestF3DirtyReportListLimit pins the 5-path boundary of changedAfterReport: 5
// paths are all named, 6 names the first 5 and one more, and no path says so.
func TestF3DirtyReportListLimit(t *testing.T) {
	paths := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf("dirty/file-%02d.go", i)
		}
		return out
	}
	e := newEnv(t)
	e.git.dirtyFiles = func(int) []string { return paths(5) }
	got := e.deps.changedAfterReport(t.TempDir())
	if !strings.Contains(got, strings.Join(paths(5), ", ")) {
		t.Fatalf("changedAfterReport with 5 paths = %q, want the full list", got)
	}
	if strings.Contains(got, ", and 0 more") {
		t.Fatalf("changedAfterReport with 5 paths carries a more count: %q", got)
	}
	e.git.dirtyFiles = func(int) []string { return paths(6) }
	got = e.deps.changedAfterReport(t.TempDir())
	want := strings.Join(paths(5), ", ") + ", and 1 more"
	if !strings.Contains(got, want) {
		t.Fatalf("changedAfterReport with 6 paths = %q, want %q", got, want)
	}
	if strings.Contains(got, paths(6)[5]) {
		t.Fatalf("changedAfterReport with 6 paths names the 6th path: %q", got)
	}
	e.git.dirtyFiles = func(int) []string { return nil }
	got = e.deps.changedAfterReport(t.TempDir())
	if !strings.Contains(got, "no path listed") {
		t.Fatalf("changedAfterReport with no paths = %q, want the no-path line", got)
	}
}

// TestF3StopReviewCloseError pins the worker-pane close of stopReview: a close
// failure is joined as an outside error and the original cause is kept.
func TestF3StopReviewCloseError(t *testing.T) {
	sentinel := errors.New("close failed")
	e := newEnv(t)
	id, err := e.led.NewTask("F3 stop review", TierOneShot, "t/1-f3-stop-review")
	if err != nil {
		t.Fatal(err)
	}
	s := reviewStep{
		id: id, repo: e.repo, dir: t.TempDir(), base: "main", branch: "t/1-f3-stop-review",
		req: reviewedReq(), workerPane: "worker-pane",
		note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
		runs: newRunBook(e.led),
	}
	cause := errors.New("original cause")
	e.herdr.closeErr = sentinel
	err = e.deps.stopReview(context.Background(), s, seat{}, "reason", "runReason", cause)
	if !errors.Is(err, cause) {
		t.Fatalf("stopReview error = %v, want the original cause", err)
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("stopReview error = %v, want the close sentinel", err)
	}
	if !isOutside(err) {
		t.Fatalf("stopReview error = %v, want the close error marked outside", err)
	}
	if !strings.Contains(err.Error(), "close worker pane") {
		t.Fatalf("stopReview error = %v, want the close worker pane text", err)
	}
	// A successful close adds no close error.
	e2 := newEnv(t)
	id2, err := e2.led.NewTask("F3 stop review ok", TierOneShot, "t/1-f3-stop-review-ok")
	if err != nil {
		t.Fatal(err)
	}
	s2 := reviewStep{
		id: id2, repo: e2.repo, dir: t.TempDir(), base: "main", branch: "t/1-f3-stop-review-ok",
		req: reviewedReq(), workerPane: "worker-pane",
		note: func(kind, line string) error { return e2.led.AddEvent(id2, kind, line) },
		runs: newRunBook(e2.led),
	}
	cause2 := errors.New("original cause")
	err = e2.deps.stopReview(context.Background(), s2, seat{}, "reason", "runReason", cause2)
	if !errors.Is(err, cause2) {
		t.Fatalf("stopReview error = %v, want the original cause", err)
	}
	if strings.Contains(err.Error(), "close worker pane") {
		t.Fatalf("stopReview error = %v, want no close error", err)
	}
}

// TestF3PromptUserRules pins the user-rules block of the fix, review-fix and
// verify prompts: empty rules leave the base prompt byte for byte, and a
// nonempty block is added once with the user text once.
func TestF3PromptUserRules(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/bin/anjir2", "T-7")
	userRules := "U-9 f3-rule\nwords: f3 words\n"
	g := gate{out: "FAIL: boom", testErr: errors.New("exit status 1")}
	base := "main"
	scope := []string{"internal/flow/"}
	findings := "found a bug\nVERDICT: blocking: parse drops the last byte"
	stat := " a.go | 1 +"
	profile := "REVIEWER-PROFILE"
	request := "fix x"

	baseFix := fixPrompt(a, base, scope, g)
	if got := fixPromptWithRules("", a, base, scope, g); got != baseFix {
		t.Fatalf("fixPromptWithRules with empty rules changed the base prompt")
	}
	got := fixPromptWithRules(userRules, a, base, scope, g)
	if want := baseFix + f3UserRulesHeader + userRules; got != want {
		t.Fatalf("fixPromptWithRules = %q, want %q", got, want)
	}
	if n := strings.Count(got, userRules); n != 1 {
		t.Fatalf("fixPromptWithRules carries the user text %d times, want 1", n)
	}

	baseReviewFix := reviewFixPrompt(a, findings)
	if got := reviewFixPromptWithRules("", a, findings); got != baseReviewFix {
		t.Fatalf("reviewFixPromptWithRules with empty rules changed the base prompt")
	}
	got = reviewFixPromptWithRules(userRules, a, findings)
	if want := baseReviewFix + f3UserRulesHeader + userRules; got != want {
		t.Fatalf("reviewFixPromptWithRules = %q, want %q", got, want)
	}
	if n := strings.Count(got, userRules); n != 1 {
		t.Fatalf("reviewFixPromptWithRules carries the user text %d times, want 1", n)
	}

	baseVerify := verifyPrompt(profile, reviewTextRule, request, a, base, scope, stat, findings)
	if got := verifyPromptWithRules(profile, reviewTextRule, "", request, a, base, scope, stat, findings); got != baseVerify {
		t.Fatalf("verifyPromptWithRules with empty rules changed the base prompt")
	}
	got = verifyPromptWithRules(profile, reviewTextRule, userRules, request, a, base, scope, stat, findings)
	if want := baseVerify + f3UserRulesHeader + userRules; got != want {
		t.Fatalf("verifyPromptWithRules = %q, want %q", got, want)
	}
	if n := strings.Count(got, userRules); n != 1 {
		t.Fatalf("verifyPromptWithRules carries the user text %d times, want 1", n)
	}
}

// TestF3APIStatusBoundary pins the 5xx upper bound of apiTransient: 599 is
// transient, 600 is not.
func TestF3APIStatusBoundary(t *testing.T) {
	for _, c := range []struct {
		status    int
		transient bool
	}{
		{499, false},
		{500, true},
		{598, true},
		{599, true},
		{600, false},
	} {
		r := APIRecord{Status: c.status}
		if got := apiTransient(r); got != c.transient {
			t.Errorf("apiTransient(Status %d) = %v, want %v", c.status, got, c.transient)
		}
	}
}

// TestF3APITextAndGrace pins the 80-rune cut of apiTextLabel and the two-second
// grace of apiGraceStart.
func TestF3APITextAndGrace(t *testing.T) {
	// 79, 80 and 81 runes: the cut is at more than 80.
	for _, n := range []int{79, 80, 81} {
		s := strings.Repeat("a", n)
		want := strconv.Quote(s)
		if n > 80 {
			want = strconv.Quote(string([]rune(s)[:80]))
		}
		if got := apiTextLabel(s); got != want {
			t.Errorf("apiTextLabel(%d runes) = %q, want %q", n, got, want)
		}
	}
	// Newlines and tabs become spaces before the quote.
	if got, want := apiTextLabel("line one\nline two\ttab"), strconv.Quote("line one line two tab"); got != want {
		t.Errorf("apiTextLabel normalization = %q, want %q", got, want)
	}
	// An invalid UTF-8 byte at exactly 80 runes is kept as it is: the cut is
	// at more than 80 runes, and []rune would turn the byte into U+FFFD.
	s := strings.Repeat("a", 79) + string([]byte{0xff})
	if n := utf8.RuneCountInString(s); n != 80 {
		t.Fatalf("test string has %d runes, want 80", n)
	}
	if strconv.Quote(s) == strconv.Quote(string([]rune(s))) {
		t.Fatal("the test string does not distinguish the byte from U+FFFD")
	}
	if got, want := apiTextLabel(s), strconv.Quote(s); got != want {
		t.Errorf("apiTextLabel of 80 runes with an invalid byte = %q, want %q", got, want)
	}

	// apiGraceStart: a record one second ahead is its own time; a zero or
	// far-ahead record starts at now; exactly two seconds ahead is its own time.
	now := time.Date(2026, 11, 18, 5, 0, 0, 0, time.UTC)
	if got := apiGraceStart(APIRecord{At: now.Add(time.Second)}, now); !got.Equal(now.Add(time.Second)) {
		t.Errorf("apiGraceStart(now+1s) = %v, want the record time", got)
	}
	if got := apiGraceStart(APIRecord{}, now); !got.Equal(now) {
		t.Errorf("apiGraceStart(zero) = %v, want now", got)
	}
	if got := apiGraceStart(APIRecord{At: now.Add(3 * time.Second)}, now); !got.Equal(now) {
		t.Errorf("apiGraceStart(now+3s) = %v, want now", got)
	}
	if got := apiGraceStart(APIRecord{At: now.Add(2 * time.Second)}, now); !got.Equal(now.Add(2 * time.Second)) {
		t.Errorf("apiGraceStart(now+2s) = %v, want the record time", got)
	}
}
