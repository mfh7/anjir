package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestF4BriefScopeRule pins both outcomes of the scope rule line: no scope, and
// a scope whose paths are named.
func TestF4BriefScopeRule(t *testing.T) {
	if got, want := briefScopeRule(nil), "this task has no path scope: it may change any path. question 6 does not apply and is not a gap; answer it with \"no scope: not applicable\"."; got != want {
		t.Errorf("briefScopeRule(nil) = %q, want %q", got, want)
	}
	scope := []string{"a/b.go"}
	want := fmt.Sprintf("the scope of this task is: %s. question 6 asks whether every path exists and whether the scope covers the brief.", scopeText(scope))
	if got := briefScopeRule(scope); got != want {
		t.Errorf("briefScopeRule(%v) = %q, want %q", scope, got, want)
	}
}

// TestNoScopeBriefPrompt: a task launched without --scope gets a brief prompt
// that tells the reviewer question 6 does not apply, both in the scope line and
// in question 6 itself; a scoped prompt keeps its scope line and does not get
// the no-scope line.
func TestNoScopeBriefPrompt(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/usr/local/bin/anjir2", "T-7")
	noScope := briefPrompt("the profile", textRule, "the brief", a, nil, assets.BriefQuestions())
	for _, want := range []string{
		"this task has no path scope: it may change any path. question 6 does not apply and is not a gap; answer it with \"no scope: not applicable\".",
		"A task without a scope may change any path: this question does\n   not apply to it.",
	} {
		if !strings.Contains(noScope, want) {
			t.Errorf("no-scope brief prompt lacks %q:\n%s", want, noScope)
		}
	}

	scope := []string{"a/b.go"}
	scoped := briefPrompt("the profile", textRule, "the brief", a, scope, assets.BriefQuestions())
	scopeLine := fmt.Sprintf("the scope of this task is: %s. question 6 asks whether every path exists and whether the scope covers the brief.", scopeText(scope))
	if !strings.Contains(scoped, scopeLine) {
		t.Errorf("scoped brief prompt lacks its scope line %q", scopeLine)
	}
	if strings.Contains(scoped, "this task has no path scope") {
		t.Errorf("scoped brief prompt holds the no-scope line:\n%s", scoped)
	}
}

// TestF4BriefPromptUserRules pins the user-rules tail: empty rules leave the
// prompt byte for byte as briefPrompt builds it, and nonempty rules are added
// once, after the fixed header.
func TestF4BriefPromptUserRules(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/usr/local/bin/anjir2", "T-7")
	scope := []string{"a/b.go"}
	base := briefPrompt("the profile", textRule, "the brief", a, scope, assets.BriefQuestions())

	if got := briefPromptWithRules("the profile", textRule, "", "the brief", a, scope); got != base {
		t.Errorf("empty user rules changed the prompt:\ngot:\n%s\nwant:\n%s", got, base)
	}

	rules := "rule one\nrule two"
	want := base + "\n\nUser rules (they win over this prompt where they apply):\n" + rules
	got := briefPromptWithRules("the profile", textRule, rules, "the brief", a, scope)
	if got != want {
		t.Errorf("user rules prompt = %q, want %q", got, want)
	}
	if n := strings.Count(got, rules); n != 1 {
		t.Errorf("the user rules appear %d times, want once", n)
	}
}

// TestF4WriterLeftoverLimit pins the continue bound of the leftover writer case:
// the last allowed continue still applies, the limit itself no longer.
func TestF4WriterLeftoverLimit(t *testing.T) {
	in, _ := planInputBase(t, TierOneShot)
	in.Request.Seat = "code-writer"
	in.Runs = []ledger.Run{
		{Role: briefSeat, Status: "done"},
		{Role: "code-writer", Status: "done"},
	}

	in.Continues = continueLimit - 1
	if !writerLeftover(in) {
		t.Fatalf("writerLeftover with %d continues = false, want true", in.Continues)
	}

	in.Continues = continueLimit
	if writerLeftover(in) {
		t.Fatalf("writerLeftover with %d continues = true, want false", in.Continues)
	}
}

// TestF4ReviewedCheckpointFirstEvent pins the backwards scan: a reviewed
// checkpoint in the oldest event is found, and the newest reviewed one wins.
func TestF4ReviewedCheckpointFirstEvent(t *testing.T) {
	log := &planLog{}
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-first"})
	log.add("verdict", "OK")
	log.add("cause", causeOutside)

	cp, ok := reviewedCheckpoint(log.events)
	if !ok || cp.SHA != "sha-first" {
		t.Fatalf("reviewedCheckpoint = %+v, %v; want the first event's reviewed checkpoint", cp, ok)
	}

	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-second"})
	cp, ok = reviewedCheckpoint(log.events)
	if !ok || cp.SHA != "sha-second" {
		t.Fatalf("reviewedCheckpoint = %+v, %v; want the newest reviewed checkpoint", cp, ok)
	}
}

// TestF4FinalizeCauseRecorded pins the cause row: a working ledger records it
// once, adds no failure text and does not call the stop outside.
func TestF4FinalizeCauseRecorded(t *testing.T) {
	e, id, runs := finalizeFixture(t)

	err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "", "boom", "stopped", errors.New("plain cause"))
	if err == nil {
		t.Fatal("finalize returned nil")
	}
	for _, bad := range []string{"record cause event", "record escalate event"} {
		if strings.Contains(err.Error(), bad) {
			t.Errorf("finalize error = %q, must not contain %q", err, bad)
		}
	}
	if isOutside(err) {
		t.Errorf("finalize error = %q, a plain cause is not outside", err)
	}
	if causes := eventLines(t, e.led, id, "cause"); len(causes) != 1 {
		t.Fatalf("cause events = %q, want exactly one", causes)
	}
}

// TestF4WriterStatusWorking pins the status the gate sees: a one-shot writer
// whose launch succeeded has set the task to working before the tests run, and
// the task ends done.
func TestF4WriterStatusWorking(t *testing.T) {
	e := newEnv(t)

	var id string
	report := e.workerReports("did the thing")
	e.herdr.onRun = func(dir string, argv []string) {
		if m := reportID.FindStringSubmatch(argv[len(argv)-1]); m != nil {
			id = m[1]
		}
		report(dir, argv)
	}

	var seen string
	var readErr error
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			task, err := e.led.Task(id)
			readErr = err
			seen = task.Status
		}
		return "", nil
	}

	got, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if readErr != nil {
		t.Fatalf("read the task status at the gate: %v", readErr)
	}
	if calls == 0 {
		t.Fatal("the test runner was never called")
	}
	if seen != "working" {
		t.Fatalf("task status at the gate = %q, want working", seen)
	}
	wantStatus(t, e.led, got, "done")
}

// TestF4FixPromptScopeAndHeld pins the two error-line variants and the held
// sentence of the fix prompt.
func TestF4FixPromptScopeAndHeld(t *testing.T) {
	a := promptAgent("/usr/local/bin/anjir2", "T-7")
	off := []string{"docs/x.md"}
	const noScopeLine = "these changed files may not be changed by this task:"

	got := fixPrompt(a, "main", nil, gate{off: off})
	if !strings.Contains(got, noScopeLine) {
		t.Errorf("fixPrompt without a scope = %q, want %q", got, noScopeLine)
	}
	if strings.Contains(got, "outside the paths") {
		t.Errorf("fixPrompt without a scope names outside paths: %q", got)
	}

	got = fixPrompt(a, "main", []string{"a/b.go"}, gate{off: off})
	if !strings.Contains(got, "outside the paths") {
		t.Errorf("fixPrompt with a scope = %q, want the outside-paths line", got)
	}
	if strings.Contains(got, noScopeLine) {
		t.Errorf("fixPrompt with a scope names no scope: %q", got)
	}
	if strings.Contains(got, "belong to the") {
		t.Errorf("fixPrompt without held files names a seat: %q", got)
	}

	got = fixPrompt(a, "main", nil, gate{off: off, held: []string{"docs/x.md"}, owners: []string{"doc-writer"}})
	want := "docs/x.md belong to the doc-writer seat, so this task never changes them: list the document changes the task needs in your report, for a ticket of that seat."
	if !strings.Contains(got, want) {
		t.Errorf("fixPrompt with held files = %q, want it to contain %q", got, want)
	}
}
