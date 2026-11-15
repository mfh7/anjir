package flow

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// modifiedGit answers ModifiedFiles from a field; fakeGit answers none.
type modifiedGit struct {
	*fakeGit
	modified []string
	err      error
}

func (g *modifiedGit) ModifiedFiles(string, string) ([]string, error) {
	if g.err != nil {
		return nil, g.err
	}
	return g.modified, nil
}

// outsideTest is a test file outside the scope of the requests below.
const outsideTest = "internal/flow/other_test.go"

// outsideTestEnv is a reviewed-tier env whose branch changes outsideTest in
// place, with the scope set to another package.
func outsideTestEnv(t *testing.T) (env, Request) {
	t.Helper()
	e := newEnv(t)
	withOther(&e)
	e.git.changed = func(int) []string { return []string{outsideTest} }
	e.deps.Git = &modifiedGit{fakeGit: e.git, modified: []string{outsideTest}}
	req := reviewedReq()
	req.Scope = []string{"internal/app/"}
	return e, req
}

func TestReviewTestsSplit(t *testing.T) {
	cases := []struct {
		name     string
		off      []string
		held     []string
		modified []string
		tests    []string
		rest     []string
	}{
		{"modified existing test", []string{"a_test.go"}, nil, []string{"a_test.go"}, []string{"a_test.go"}, nil},
		{"new test", []string{"a_test.go"}, nil, nil, nil, []string{"a_test.go"}},
		{"deleted test", []string{"a_test.go"}, nil, nil, nil, []string{"a_test.go"}},
		{"renamed test", []string{"a_test.go"}, nil, nil, nil, []string{"a_test.go"}},
		{"held test", []string{"a_test.go"}, []string{"a_test.go"}, []string{"a_test.go"}, nil, []string{"a_test.go"}},
		{"non-test", []string{"a.go"}, nil, []string{"a.go"}, nil, []string{"a.go"}},
		{"mixed", []string{"a_test.go", "b_test.go", "c.go"}, nil, []string{"a_test.go", "c.go"}, []string{"a_test.go"}, []string{"b_test.go", "c.go"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tests, rest := reviewTests(c.off, c.held, c.modified, config.Project{}.TestFileGlobs())
			if !reflect.DeepEqual(tests, c.tests) || !reflect.DeepEqual(rest, c.rest) {
				t.Fatalf("reviewTests = %q, %q; want %q, %q", tests, rest, c.tests, c.rest)
			}
		})
	}
}

// A reviewed task whose only out-of-scope change is an existing test file
// passes the gate, records the hand-off, and names the file to the reviewer.
func TestReviewedTierExistingTestOutsideScopeGoesToReview(t *testing.T) {
	e, req := outsideTestEnv(t)
	var reviewerPrompt string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerPrompt = argv[len(argv)-1]
		}
		route(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	var handoffs []string
	for _, line := range eventLines(t, e.led, id, "test") {
		if strings.HasPrefix(line, "scope: tests for the reviewer: ") {
			handoffs = append(handoffs, line)
		}
	}
	if len(handoffs) != 1 || handoffs[0] != "scope: tests for the reviewer: "+outsideTest {
		t.Fatalf("hand-off events = %q, want one naming %s", handoffs, outsideTest)
	}
	if !strings.Contains(reviewerPrompt, "Tests outside the scope that this ticket changed: "+outsideTest) {
		t.Fatalf("reviewer prompt does not name the file: %q", reviewerPrompt)
	}
	if !strings.Contains(reviewerPrompt, "Judge each one") {
		t.Fatalf("reviewer prompt lacks the judge instruction: %q", reviewerPrompt)
	}
	wantOutsideTestsPrompt(t, reviewerPrompt, outsideTest)
}

// wantOutsideTestsPrompt fails unless the whole prompt exempts the listed test
// files from the scope rule and carries the fixed judge block for file.
func wantOutsideTestsPrompt(t *testing.T, prompt, file string) {
	t.Helper()
	if strings.Contains(prompt, "outside that scope is a blocking finding.") {
		t.Fatalf("prompt still makes every out-of-scope path blocking: %q", prompt)
	}
	if !strings.Contains(prompt, "their path alone is not a blocking finding") {
		t.Fatalf("prompt lacks the exception to the scope rule: %q", prompt)
	}
	for _, want := range []string{
		"Tests outside the scope that this ticket changed: " + file,
		"Judge each one: blocking if it weakens, skips or deletes a check instead of following the ticket's behaviour change; name each file in your numbered list.",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt lacks %q: %q", want, prompt)
		}
	}
}

// A one-shot task keeps today's stop for an existing test file outside the
// scope.
func TestOneShotExistingTestOutsideScopeStillStops(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	e.git.changed = func(int) []string { return []string{outsideTest} }
	e.deps.Git = &modifiedGit{fakeGit: e.git, modified: []string{outsideTest}}
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, scoped("internal/app/"))
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") || !strings.Contains(err.Error(), outsideTest) {
		t.Fatalf("Run error = %v, want out of scope naming %s", err, outsideTest)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
	for _, line := range eventLines(t, e.led, id, "test") {
		if strings.HasPrefix(line, "scope: tests for the reviewer: ") {
			t.Fatalf("one-shot task recorded a hand-off: %q", line)
		}
	}
}

// A new test file outside the scope is not an existing one: the reviewed task
// stops as before.
func TestReviewedNewTestFileOutsideScopeStillStops(t *testing.T) {
	e, req := outsideTestEnv(t)
	e.deps.Git = &modifiedGit{fakeGit: e.git}
	e.herdr.onRun = e.workerReports("did it")
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") || !strings.Contains(err.Error(), outsideTest) {
		t.Fatalf("Run error = %v, want out of scope naming %s", err, outsideTest)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand calls = %d, want 1: the reviewer must not launch", e.herdr.runs)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
}

// A non-test file outside the scope still stops a reviewed task.
func TestReviewedNonTestOutsideScopeStillStops(t *testing.T) {
	e, req := outsideTestEnv(t)
	const file = "internal/flow/other.go"
	e.git.changed = func(int) []string { return []string{file} }
	e.deps.Git = &modifiedGit{fakeGit: e.git, modified: []string{file}}
	e.herdr.onRun = e.workerReports("did it")
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") || !strings.Contains(err.Error(), file) {
		t.Fatalf("Run error = %v, want out of scope naming %s", err, file)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand calls = %d, want 1: the reviewer must not launch", e.herdr.runs)
	}
}

// A blocking verdict on the outside test file is a normal finding: one fix
// round, then the existing stop when the verification blocks too.
func TestReviewBlockingOnOutsideTestUsesFixRound(t *testing.T) {
	e, req := outsideTestEnv(t)
	var n reviewLaunches
	first := "the test weakens a check\nVERDICT: blocking: " + outsideTest + " weakens a check"
	second := "still weak\nVERDICT: blocking: " + outsideTest + " still weakens a check"
	var reviewPrompt, verifyPrompt string
	route := verifyRoutes(e, e.workerReports("did it"), first, second, &n)
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if strings.Contains(p, reviewerMarker) {
			if strings.Contains(p, verificationMarker) {
				verifyPrompt = p
			} else {
				reviewPrompt = p
			}
		}
		route(dir, argv)
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "verification:") {
		t.Fatalf("Run error = %v, want the verification stop", err)
	}
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one each", n.review, n.verify)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	if !strings.Contains(e.herdr.prompts[0], outsideTest) {
		t.Fatalf("fix prompt does not name the file: %q", e.herdr.prompts[0])
	}
	if reviewPrompt == "" || verifyPrompt == "" {
		t.Fatalf("reviewer prompts = %q, %q; want the review and the verification", reviewPrompt, verifyPrompt)
	}
	wantOutsideTestsPrompt(t, reviewPrompt, outsideTest)
	wantOutsideTestsPrompt(t, verifyPrompt, outsideTest)
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
}

// A continue at the review stage recomputes the list from git, so its reviewer
// prompt names the outside test file too.
func TestContinueReviewPromptNamesOutsideTests(t *testing.T) {
	e, req := outsideTestEnv(t)
	id, _ := seedStopped(t, e, req)
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	var reviewerPrompt string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerPrompt = argv[len(argv)-1]
		}
		route(dir, argv)
	}

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(line, "review after the tested checkpoint") {
		t.Fatalf("plan line = %q", line)
	}
	if !strings.Contains(reviewerPrompt, "Tests outside the scope that this ticket changed: "+outsideTest) {
		t.Fatalf("reviewer prompt does not name the file: %q", reviewerPrompt)
	}
	wantStatus(t, e.led, id, "done")
}

// reviewedOutsideFile is a reviewed-tier env whose branch modifies file in
// place outside the scope, with the given project.
func reviewedOutsideFile(t *testing.T, file string, project config.Project) (env, Request) {
	t.Helper()
	e := newEnv(t)
	e.project.Files = project.Files
	withOther(&e)
	e.git.changed = func(int) []string { return []string{file} }
	e.deps.Git = &modifiedGit{fakeGit: e.git, modified: []string{file}}
	req := reviewedReq()
	req.Scope = []string{"internal/app/"}
	return e, req
}

// TestReviewTestsPythonTestFileGoesToReview: in a Python repository the default
// tests globs send a modified existing test file to the reviewer.
func TestReviewTestsPythonTestFileGoesToReview(t *testing.T) {
	const file = "tests/test_x.py"
	e, req := reviewedOutsideFile(t, file, config.Project{})
	var reviewerPrompt string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerPrompt = argv[len(argv)-1]
		}
		route(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if !strings.Contains(reviewerPrompt, "Tests outside the scope that this ticket changed: "+file) {
		t.Fatalf("reviewer prompt does not name the file: %q", reviewerPrompt)
	}
}

// TestReviewTestsJSSpecFileGoesToReview: a modified existing *.spec.ts file goes
// to the reviewer through the default tests globs.
func TestReviewTestsJSSpecFileGoesToReview(t *testing.T) {
	const file = "src/a.spec.ts"
	e, req := reviewedOutsideFile(t, file, config.Project{})
	var reviewerPrompt string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerPrompt = argv[len(argv)-1]
		}
		route(dir, argv)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if !strings.Contains(reviewerPrompt, "Tests outside the scope that this ticket changed: "+file) {
		t.Fatalf("reviewer prompt does not name the file: %q", reviewerPrompt)
	}
}

// TestReviewTestsEmptyGlobsStillStops: [files] tests = [] turns the reviewer
// route off, so a modified existing test file still stops the task.
func TestReviewTestsEmptyGlobsStillStops(t *testing.T) {
	const file = "a_test.go"
	project := config.Project{Files: config.Files{Tests: []string{}}}
	e, req := reviewedOutsideFile(t, file, project)
	e.herdr.onRun = e.workerReports("did it")
	e.herdr.onPrompt = e.workerReportsAgain("still did it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") || !strings.Contains(err.Error(), file) {
		t.Fatalf("Run error = %v, want out of scope naming %s", err, file)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != 1 {
		t.Fatalf("RunCommand calls = %d, want 1: the reviewer must not launch", e.herdr.runs)
	}
}
