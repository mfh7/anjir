package flow

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// Tests that pin boundaries and branches of internal/flow outside gate.go
// (survivor ticket S9).

// TestSlugKeepsEdgeCharacters: 'a', 'z', '0' and '9' are kept, and the runes
// just outside both ranges ('`', '{', '/', ':') are separators.
func TestSlugKeepsEdgeCharacters(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, in := range []string{"a", "z", "0", "9", "5", "m"} {
		if got := slug(in); got != in {
			t.Errorf("slug(%q) = %q, want %q", in, got, in)
		}
	}
	if got := slug("az09"); got != "az09" {
		t.Errorf("slug(az09) = %q, want az09", got)
	}
	if got := slug("`{/:"); got != "task" {
		t.Errorf("slug of the runes next to the ranges = %q, want task", got)
	}
	if got := slug("a`b{c/d:e"); got != "a-b-c-d-e" {
		t.Errorf("slug(a`b{c/d:e) = %q, want a-b-c-d-e", got)
	}
}

// TestCutSlugBoundaries: a slug of exactly slugMaxLen runes is kept whole even
// with a hyphen in it, and a cut whose only hyphen is at index 0 is cut there.
func TestCutSlugBoundaries(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	exact := strings.Repeat("a", 24) + "-" + strings.Repeat("b", slugMaxLen-25)
	if len(exact) != slugMaxLen {
		t.Fatalf("test data has %d runes, want %d", len(exact), slugMaxLen)
	}
	if got := cutSlug(exact); got != exact {
		t.Errorf("cutSlug of exactly %d runes = %q, want it whole", slugMaxLen, got)
	}
	if got := slug(exact); got != exact {
		t.Errorf("slug of exactly %d runes = %q, want it whole", slugMaxLen, got)
	}
	if got := cutSlug("-" + strings.Repeat("a", slugMaxLen+10)); got != "" {
		t.Errorf("cutSlug with its only hyphen at index 0 = %q, want empty", got)
	}
}

// finalizeFixture is a task with one open run on the live ledger.
func finalizeFixture(t *testing.T) (env, string, *runBook) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := newEnv(t)
	id, err := e.led.NewTask("Finalize me", TierOneShot, "t/1-finalize-me")
	if err != nil {
		t.Fatal(err)
	}
	runs := newRunBook(e.led)
	if _, err := runs.start(id, seatWriter, "fake", "m", "pane-1", "Sule"); err != nil {
		t.Fatal(err)
	}
	return e, id, runs
}

// closedLedger is a ledger every call of which fails.
func closedLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "closed.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestFinalizeSuccessAddsNoFailureText: when the runs end, the status is set and
// the pane closes, the returned error names none of those steps.
func TestFinalizeSuccessAddsNoFailureText(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause"))
	if err == nil {
		t.Fatal("finalize returned nil")
	}
	for _, bad := range []string{"end run", "set status stopped", "close pane", "record escalate"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("finalize error = %q, must not contain %q", err, bad)
		}
	}
	if !reflect.DeepEqual(e.herdr.closed, []string{"pane-1"}) {
		t.Errorf("closed panes = %v, want [pane-1]", e.herdr.closed)
	}
}

// TestFinalizeReportsEndRunFailure: a run that cannot end is part of the error.
func TestFinalizeReportsEndRunFailure(t *testing.T) {
	e, id, _ := finalizeFixture(t)
	runs := newRunBook(closedLedger(t))
	runs.open[1] = true
	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "", "boom", "stopped", errors.New("cause"))
	if err == nil || !strings.Contains(err.Error(), "end run") {
		t.Fatalf("finalize error = %v, want the end run failure", err)
	}
	if strings.Contains(err.Error(), "set status stopped") {
		t.Errorf("finalize error = %q, the status step succeeded", err)
	}
}

// TestFinalizeReportsSetStatusFailure: a status that cannot be set is part of
// the error.
func TestFinalizeReportsSetStatusFailure(t *testing.T) {
	e, id, _ := finalizeFixture(t)
	e.deps.Ledger = closedLedger(t)
	err := e.deps.finalize(context.Background(), e.repo, id, nil, "", "", "boom", "stopped", errors.New("cause"))
	if err == nil || !strings.Contains(err.Error(), "set status stopped") {
		t.Fatalf("finalize error = %v, want the set status failure", err)
	}
}

// TestFinalizeReportsClosePaneFailure: a pane that cannot close is part of the
// error.
func TestFinalizeReportsClosePaneFailure(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	e.herdr.closeErr = errors.New("pane is gone")
	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause"))
	if err == nil || !strings.Contains(err.Error(), "close pane: pane is gone") {
		t.Fatalf("finalize error = %v, want the close pane failure", err)
	}
}

// unknownDeps is a Deps on a fake clock with a 20 ms stall bound.
func unknownDeps(t *testing.T, clk *fakeClock) Deps {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	return Deps{Now: clk.Now, StallAfter: 20 * time.Millisecond}
}

// TestUnknownActivityNoteFailureIsReturned: the "activity unknown" note that
// cannot be written is the error of the tick, and a note that is written
// leaves the tick without one.
func TestUnknownActivityNoteFailureIsReturned(t *testing.T) {
	clk := &fakeClock{now: time.Now()}
	d := unknownDeps(t, clk)
	boom := errors.New("ledger is gone")
	failing := watched{note: func(string, string) error { return boom }}
	if err := d.unknownActivity(failing, &stallState{}); !errors.Is(err, boom) {
		t.Fatalf("unknownActivity error = %v, want the note failure", err)
	}
	var notes []string
	ok := watched{note: func(_, line string) error { notes = append(notes, line); return nil }}
	st := &stallState{}
	if err := d.unknownActivity(ok, st); err != nil {
		t.Fatalf("unknownActivity error = %v, want nil", err)
	}
	// Past the bound the same call writes the guard-off note too.
	clk.now = clk.now.Add(21 * time.Millisecond)
	if err := d.unknownActivity(ok, st); err != nil {
		t.Fatalf("unknownActivity error = %v, want nil", err)
	}
	want := []string{"activity unknown", "activity unknown: guard off"}
	if !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %q, want %q", notes, want)
	}
	if !st.off {
		t.Fatal("guard stayed on after the stretch passed the bound")
	}
}

// TestUnknownActivityExactlyAtTheBoundKeepsGuardOn: a stretch of exactly the
// stall bound is not longer than it.
func TestUnknownActivityExactlyAtTheBoundKeepsGuardOn(t *testing.T) {
	clk := &fakeClock{now: time.Now()}
	d := unknownDeps(t, clk)
	var notes []string
	w := watched{note: func(_, line string) error { notes = append(notes, line); return nil }}
	st := &stallState{}
	if err := d.unknownActivity(w, st); err != nil {
		t.Fatal(err)
	}
	clk.now = clk.now.Add(20 * time.Millisecond)
	if err := d.unknownActivity(w, st); err != nil {
		t.Fatal(err)
	}
	if st.off {
		t.Fatal("guard turned off at exactly the stall bound")
	}
	if !reflect.DeepEqual(notes, []string{"activity unknown"}) {
		t.Fatalf("notes = %q, want only activity unknown", notes)
	}
}

// TestFixPromptWithoutOffScopeFilesNamesNone: with no changed file outside the
// scope the prompt has no outside-the-paths section.
func TestFixPromptWithoutOffScopeFilesNamesNone(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	f := fixPrompt(promptAgent("/bin/anjir2", "T-3"), "main", []string{"internal/"}, gate{out: "FAIL", testErr: errors.New("x")})
	if strings.Contains(f, "outside the paths") {
		t.Errorf("fixPrompt names off-scope files with none: %q", f)
	}
	g := fixPrompt(promptAgent("/bin/anjir2", "T-3"), "main", []string{"internal/"}, gate{off: []string{"other.go"}})
	if !strings.Contains(g, "outside the paths") || !strings.Contains(g, "other.go") {
		t.Errorf("fixPrompt = %q, want the off-scope file named", g)
	}
}

// TestDispatchLineModel: the model is joined to the harness only when set.
func TestDispatchLineModel(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if got := dispatchLine(Request{Harness: "pi"}, "pane-1"); got != "worker pi pane pane-1" {
		t.Errorf("dispatchLine without model = %q", got)
	}
	if got := dispatchLine(Request{Harness: "pi", Model: "m1"}, "pane-1"); got != "worker pi/m1 pane pane-1" {
		t.Errorf("dispatchLine with model = %q", got)
	}
}

// resumeToLanding resumes a seeded task whose stored request has storedCmd as
// its test command, with the project command and base branch given, and
// returns the test commands that ran and the base the work landed on.
func resumeToLanding(t *testing.T, storedCmd, projectCmd, projectBase, gitBranch string) ([]string, string) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	e := resumeEnv(t)
	deadClient(&e)
	id := seedResume(t, e, "working")
	r := resumeRequest()
	r.TestCmd = storedCmd
	if err := e.led.SetTaskRequest(id, mustJSON(t, r), resumeDir(e)); err != nil {
		t.Fatal(err)
	}
	e.git.branch = gitBranch
	e.project.TestCmd = projectCmd
	e.project.BaseBranch = projectBase
	e.deps.PID = func() int { return 777 }
	var cmds []string
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		cmds = append(cmds, cmd)
		return "", nil
	}
	reported := reportLater(t, e, id, "did the thing")
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	return cmds, e.git.landed[0][1]
}

// TestResumeTestCommandFromTheStoredRequest: a stored test command replaces the
// project's; a blank one leaves the project's.
func TestResumeTestCommandFromTheStoredRequest(t *testing.T) {
	cmds, _ := resumeToLanding(t, "stored-cmd", "project-cmd", "main", "main")
	if !reflect.DeepEqual(cmds, []string{"stored-cmd"}) {
		t.Errorf("test commands with a stored command = %q, want [stored-cmd]", cmds)
	}
	cmds, _ = resumeToLanding(t, "  ", "project-cmd", "main", "main")
	if !reflect.DeepEqual(cmds, []string{"project-cmd"}) {
		t.Errorf("test commands with a blank stored command = %q, want [project-cmd]", cmds)
	}
}

// TestResumeBaseBranch: the project's base branch wins; without one the main
// checkout's current branch is the base.
func TestResumeBaseBranch(t *testing.T) {
	if _, base := resumeToLanding(t, "true", "true", "release", "dev"); base != "release" {
		t.Errorf("base with a project base branch = %q, want release", base)
	}
	if _, base := resumeToLanding(t, "true", "true", "", "dev"); base != "dev" {
		t.Errorf("base without a project base branch = %q, want dev", base)
	}
}

// TestTailAtTheRuneLimitKeepsInvalidBytes: a string of exactly n runes is
// returned as it is. An invalid UTF-8 byte counts as one rune; going through
// the rune conversion would turn it into U+FFFD.
func TestTailAtTheRuneLimitKeepsInvalidBytes(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if got := tail("\xff", 1); got != "\xff" {
		t.Errorf("tail(\"\\xff\", 1) = %q, want the original byte", got)
	}
	if got := tail("ab\xff", 3); got != "ab\xff" {
		t.Errorf("tail of exactly 3 runes = %q, want it whole", got)
	}
}

// TestEventLineAtTheRuneLimitKeepsInvalidBytes: a line of exactly
// maxEventRunes runes is returned as it is, invalid byte included.
func TestEventLineAtTheRuneLimitKeepsInvalidBytes(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	line := strings.Repeat("a", maxEventRunes-1) + "\xff"
	if got := eventLine(line); got != line {
		t.Errorf("eventLine of exactly %d runes changed the line (len %d, want %d)", maxEventRunes, len(got), len(line))
	}
}
