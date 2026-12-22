package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

const (
	requiredCmd  = "go test -run '^({names})$'"
	requiredPass = "--- PASS: {name} "
)

// TestParseRequiredTests: the flag takes top-level names, and refuses a subtest
// path, bad characters, a duplicate and more than 30 names.
func TestParseRequiredTests(t *testing.T) {
	names, err := ParseRequiredTests(" TestA, Test_B2 ")
	if err != nil || len(names) != 2 || names[0] != "TestA" || names[1] != "Test_B2" {
		t.Fatalf("ParseRequiredTests = %v, %v", names, err)
	}
	if names, err := ParseRequiredTests(""); err != nil || names != nil {
		t.Fatalf("empty flag = %v, %v; want no names", names, err)
	}

	thirtyOne := make([]string, maxRequiredTests+1)
	for i := range thirtyOne {
		thirtyOne[i] = fmt.Sprintf("Test%02d", i)
	}
	for _, tc := range []struct {
		name, flag, want string
	}{
		{"subtest path", "TestA/Child", "top-level"},
		{"bad characters", "Test-A", "top-level"},
		{"duplicate", "TestA,TestA", "twice"},
		{"31 names", strings.Join(thirtyOne, ","), "at most 30"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseRequiredTests(tc.flag)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseRequiredTests(%q) error = %v, want one containing %q", tc.flag, err, tc.want)
			}
		})
	}
}

// requiredProject is a project with the required-tests section filled in.
func requiredProject() config.RequiredTests {
	return config.RequiredTests{Cmd: requiredCmd, Pass: requiredPass}
}

// requiredResult is a test runner that passes the main command and answers the
// required-tests command with out and err.
func requiredResult(mainCmd, out string, err error) func(context.Context, string, string) (string, error) {
	return func(_ context.Context, _, cmd string) (string, error) {
		if cmd == mainCmd {
			return "ok", nil
		}
		return out, err
	}
}

// TestRequiredTestsGatePasses: every name with its PASS line passes the gate,
// and the command ran with the names filled in.
func TestRequiredTestsGatePasses(t *testing.T) {
	const mainCmd = "true"
	var ran []string
	d := Deps{Git: &fakeGit{}, TestRunner: func(_ context.Context, _, cmd string) (string, error) {
		ran = append(ran, cmd)
		if cmd == mainCmd {
			return "ok", nil
		}
		return "--- PASS: TestA (0.00s)\n--- PASS: TestB (0.00s)\n", nil
	}}
	rc := requiredCheck{cmd: requiredCmd, pass: requiredPass, names: []string{"TestA", "TestB"}}
	g, err := d.verify(context.Background(), t.TempDir(), "main", mainCmd, "", rc, nil, nil, mergeIdentity{})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if g.failed() || g.cmd != "" {
		t.Fatalf("gate failed: %+v", g)
	}
	if len(ran) != 2 || !strings.Contains(ran[1], "TestA|TestB") {
		t.Fatalf("commands run = %q, want the required names filled in", ran)
	}
}

// TestRequiredTestsGateMissingName: a name without its PASS line fails, and
// the error names exactly that name.
func TestRequiredTestsGateMissingName(t *testing.T) {
	d := Deps{Git: &fakeGit{}, TestRunner: requiredResult("true", "--- PASS: TestA (0.00s)\n", nil)}
	rc := requiredCheck{cmd: requiredCmd, pass: requiredPass, names: []string{"TestA", "TestB"}}
	g, err := d.verify(context.Background(), t.TempDir(), "main", "true", "", rc, nil, nil, mergeIdentity{})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !g.failed() || g.cmd != requiredCmd {
		t.Fatalf("gate = %+v, want a failure of the required command", g)
	}
	if got := g.testErr.Error(); got != "required tests missing, skipped or failing: TestB" {
		t.Fatalf("gate error = %q", got)
	}
}

// TestRequiredTestsGateSkipLine: a SKIP line is not a PASS line, so the name
// fails.
func TestRequiredTestsGateSkipLine(t *testing.T) {
	out := "--- PASS: TestY (0.00s)\n--- SKIP: TestX (0.00s)\n"
	d := Deps{Git: &fakeGit{}, TestRunner: requiredResult("true", out, nil)}
	rc := requiredCheck{cmd: requiredCmd, pass: requiredPass, names: []string{"TestX", "TestY"}}
	g, err := d.verify(context.Background(), t.TempDir(), "main", "true", "", rc, nil, nil, mergeIdentity{})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got := g.testErr.Error(); got != "required tests missing, skipped or failing: TestX" {
		t.Fatalf("gate error = %q", got)
	}
}

// TestRequiredTestsGateCommandFails: a non-zero exit fails the gate; without
// PASS lines the error names every name.
func TestRequiredTestsGateCommandFails(t *testing.T) {
	boom := errors.New("exit status 1")
	for _, tc := range []struct {
		name, out, want string
	}{
		{"no pass lines", "", "required tests missing, skipped or failing: TestA, TestB"},
		{"all pass lines", "--- PASS: TestA (0.00s)\n--- PASS: TestB (0.00s)\n", "exit status 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := Deps{Git: &fakeGit{}, TestRunner: requiredResult("true", tc.out, boom)}
			rc := requiredCheck{cmd: requiredCmd, pass: requiredPass, names: []string{"TestA", "TestB"}}
			g, err := d.verify(context.Background(), t.TempDir(), "main", "true", "", rc, nil, nil, mergeIdentity{})
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if !g.failed() || !strings.Contains(g.testErr.Error(), tc.want) {
				t.Fatalf("gate error = %v, want one containing %q", g.testErr, tc.want)
			}
		})
	}
}

// TestRequiredTestsRefusedWithoutSection: a ticket that names required tests
// in a project without [required_tests] is refused before any task row exists.
func TestRequiredTestsRefusedWithoutSection(t *testing.T) {
	e := newEnv(t)
	req := Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", RequiredTests: []string{"TestA"}}
	_, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "[required_tests]") {
		t.Fatalf("Run error = %v, want one naming [required_tests]", err)
	}
	tasks, err := e.led.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks = %+v, want none", tasks)
	}
}

// TestRequiredTestsOneShotRecordsAndGates: the one-shot path records, runs,
// stores and lands on the required names.
func TestRequiredTestsOneShotRecordsAndGates(t *testing.T) {
	e := newEnv(t)
	e.project.RequiredTests = requiredProject()
	e.herdr.onRun = e.workerReports("did it")
	e.deps.TestRunner = requiredResult(e.project.TestCmd, "--- PASS: TestA (0.00s)\n--- PASS: TestB (0.00s)\n", nil)
	req := Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", RequiredTests: []string{"TestA", "TestB"}}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "tier", "required", "dispatch", "report", "test", "merge")
	if got := eventLines(t, e.led, id, "required"); len(got) != 1 || got[0] != "required tests: TestA, TestB" {
		t.Fatalf("required event = %q", got)
	}
	if got := storedRequest(t, e, id).RequiredTests; strings.Join(got, ",") != "TestA,TestB" {
		t.Fatalf("stored required tests = %q", got)
	}
}

// TestRequiredTestsFixPromptHoldsTheFailLine: a missing name gets one fix
// round carrying the line, then a second failure stops the task.
func TestRequiredTestsFixPromptHoldsTheFailLine(t *testing.T) {
	e := newEnv(t)
	e.project.RequiredTests = requiredProject()
	e.herdr.onRun = e.workerReports("did it")
	e.herdr.onPrompt = e.workerReportsAgain("still missing")
	requiredRuns := 0
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		if cmd == e.project.TestCmd {
			return "ok", nil
		}
		requiredRuns++
		return "--- PASS: TestA (0.00s)\n", nil
	}
	req := Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", RequiredTests: []string{"TestA", "TestB"}}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "test failed twice") {
		t.Fatalf("Run error = %v, want test failed twice", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	const line = "required tests missing, skipped or failing: TestB"
	if !strings.Contains(e.herdr.prompts[0], line) {
		t.Fatalf("fix prompt lacks %q: %q", line, e.herdr.prompts[0])
	}
	if requiredRuns != 2 {
		t.Fatalf("required command ran %d times, want 2 (the gate and the re-gate)", requiredRuns)
	}
	testLines := eventLines(t, e.led, id, "test")
	if len(testLines) == 0 || !strings.Contains(testLines[0], line) {
		t.Fatalf("test events = %q, want the first to carry %q", testLines, line)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// The Go example of the refusal is a section the config accepts.
func TestRequiredTestsSectionHint(t *testing.T) {
	err := CheckRequiredTestsSection(config.Project{}, []string{"TestA"})
	if err == nil {
		t.Fatal("no error without a section")
	}
	var section strings.Builder
	section.WriteString("test_cmd = \"true\"\n[required_tests]\n")
	for _, key := range []string{`cmd = "`, `pass = "`} {
		_, rest, ok := strings.Cut(err.Error(), key)
		value, _, closed := strings.Cut(rest, `"`)
		if !ok || !closed {
			t.Fatalf("error %q lacks %s", err, key)
		}
		section.WriteString(key + value + "\"\n")
	}
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(section.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("the example section does not load: %v\n%s", err, section.String())
	}
	if err := CheckRequiredTestsSection(p, []string{"TestA"}); err != nil {
		t.Errorf("with the example section: %v", err)
	}
}
