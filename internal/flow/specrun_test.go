package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
)

// threeTickets is a plan of a, b, c, each blocked by the one before it, so the
// only valid order is a, b, c.
const threeTickets = `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "B"
prompt = "do b"
blocks = ["c"]

[[ticket]]
id = "c"
title = "C"
prompt = "do c"
`

// specReq is a spec tier request that fills every field a child inherits.
func specReq() Request {
	return Request{
		WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
		Title:           "Build it",
		Prompt:          "build it",
		Harness:         "fake",
		Model:           "model-a",
		Effort:          "high",
		Tier:            TierSpec,
		TierReason:      "multi-session build",
		Reviewer:        Lane{Harness: "other", Model: "model-b", Effort: "low", Actor: "Rin"},
		WriterProfile:   "You are Code Writer.",
		ReviewerProfile: "You are Code Reviewer.",
		SpecProfile:     "You are Spec Writer.",
		PlanProfile:     "You are Plan Writer.",
		WriterActor:     "Sule",
		ReviewerActor:   "Rin",
		Scope:           []string{"internal/flow/", "docs/design.md"},
	}
}

// specRun is a fake spec tier: the spec phase writes the given files, each
// child files a report, and the fake records the launch order, the deepest
// concurrency and the child prompts.
type specRun struct {
	e         env
	order     []string
	active    int
	maxActive int
	prompts   map[string]string
	// launches counts every agent launch; reviewer counts only the reviewer
	// launches (its prompt carries the verdict contract).
	launches int
	reviewer int
	// childReport returns the report text of a child, "done" when nil.
	childReport func(id string) string
	// verdict returns the n-th reviewer's report text, an OK verdict when nil.
	verdict func(n int) string
}

// newSpecRun installs the fake agents of a spec tier and returns the fixture.
func newSpecRun(t *testing.T, spec, planText string) *specRun {
	t.Helper()
	e := newEnv(t)
	e.deps.Harnesses["fake"] = harness.Harness{
		Name:       "fake",
		Cmd:        "fake-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
	e.deps.Harnesses["other"] = harness.Harness{
		Name:       "other",
		Cmd:        "other-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
	s := &specRun{e: e, prompts: map[string]string{}}
	e.git.onLand = func() { s.order = append(s.order, "land") }
	e.herdr.onRun = func(dir string, argv []string) {
		s.launches++
		s.active++
		if s.active > s.maxActive {
			s.maxActive = s.active
		}
		defer func() { s.active-- }()
		prompt := argv[len(argv)-1]
		m := reportID.FindStringSubmatch(prompt)
		if m == nil {
			t.Errorf("launch %d has no report instruction: %q", s.launches, prompt)
			return
		}
		id := m[1]
		switch {
		case strings.Contains(prompt, "you are the spec-writer"):
			writePlanFile(t, dir, specFileName, spec)
			_ = report.Write(e.reportDir, id, "", "spec done")
		case strings.Contains(prompt, "you are the plan-writer"):
			writePlanFile(t, dir, planFileName, planText)
			_ = report.Write(e.reportDir, id, "", "plan done")
		case strings.Contains(prompt, "VERDICT: OK or VERDICT: blocking:"):
			s.reviewer++
			text := "VERDICT: OK\nlooks fine"
			if s.verdict != nil {
				text = s.verdict(s.reviewer)
			}
			_ = report.Write(e.reportDir, id, "reviewer", text)
		default:
			s.order = append(s.order, "launch "+id)
			s.prompts[id] = prompt
			text := "done"
			if s.childReport != nil {
				text = s.childReport(id)
			}
			_ = report.Write(e.reportDir, id, "", text)
		}
	}
	return s
}

// writePlanFile writes one file of the spec phase into a worktree.
func writePlanFile(t *testing.T, dir, name, text string) {
	t.Helper()
	pdir := filepath.Join(dir, planDir)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatalf("create %s: %v", planDir, err)
	}
	if err := os.WriteFile(filepath.Join(pdir, name), []byte(text), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// pendingReports counts the unconsumed worker reports in a task's inbox.
func pendingReports(t *testing.T, dir, id string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, id))
	if err != nil {
		t.Fatalf("read the inbox of %s: %v", id, err)
	}
	n := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".txt") {
			n++
		}
	}
	return n
}

// storedRequest reads back the request a task stored for a resume.
func storedRequest(t *testing.T, e env, id string) Request {
	t.Helper()
	encoded, _, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest(%s) = %q, %v, %v; want a stored request", id, encoded, ok, err)
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatalf("stored request of %s is not JSON: %v", id, err)
	}
	return r
}

func TestSpecRunsChildrenInOrderOneAtATime(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", threeTickets)
	e := s.e

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id != "T-1" {
		t.Fatalf("parent id = %q, want T-1", id)
	}
	wantOrder := []string{"launch T-2", "land", "launch T-3", "land", "launch T-4", "land"}
	if strings.Join(s.order, ", ") != strings.Join(wantOrder, ", ") {
		t.Fatalf("launch and land order = %v, want %v", s.order, wantOrder)
	}
	if s.maxActive != 1 {
		t.Fatalf("max concurrent launches = %d, want 1 (children run one at a time)", s.maxActive)
	}
	if len(s.prompts) != 3 {
		t.Fatalf("child launches = %d, want 3", len(s.prompts))
	}
	for _, childID := range []string{"T-2", "T-3", "T-4"} {
		wantStatus(t, e.led, childID, "done")
	}
	wantStatus(t, e.led, id, "done")
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Diffstat != "" {
		t.Fatalf("parent diffstat = %q, want empty", task.Diffstat)
	}
	dispatch := strings.Join(eventLines(t, e.led, id, "dispatch"), "\n")
	for _, want := range []string{
		"child a -> T-2 (one-shot)",
		"child b -> T-3 (one-shot)",
		"child c -> T-4 (one-shot)",
	} {
		if !strings.Contains(dispatch, want) {
			t.Fatalf("dispatch events %q lack %q", dispatch, want)
		}
	}
	reports := eventLines(t, e.led, id, "report")
	for _, want := range []string{"child a T-2 done", "child b T-3 done", "child c T-4 done"} {
		if !strings.Contains(strings.Join(reports, "\n"), want) {
			t.Fatalf("report events %v lack %q", reports, want)
		}
	}
}

func TestSpecChildPromptCarriesTicketAndSpecContext(t *testing.T) {
	longTitle := strings.Repeat("t", 80)
	spec := strings.Repeat("s", childSpecBytes+100) + "TAIL"
	planText := fmt.Sprintf("[[ticket]]\nid = \"a\"\ntitle = %q\nprompt = \"do the work\"\n", longTitle)
	s := newSpecRun(t, spec, planText)
	e := s.e

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, specReq()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	prompt, ok := s.prompts["T-2"]
	if !ok {
		t.Fatalf("child T-2 never launched; prompts = %v", s.prompts)
	}
	if !strings.Contains(prompt, "do the work\n\n"+specContext+"\n") {
		t.Fatalf("child prompt does not carry the ticket prompt and the spec context: %q", prompt)
	}
	if !strings.Contains(prompt, "\n"+spec[:childSpecBytes]) {
		t.Fatalf("child prompt does not carry the spec cut at %d bytes", childSpecBytes)
	}
	if strings.Contains(prompt, "TAIL") {
		t.Fatal("child prompt carries spec text beyond the 16 KiB cut")
	}
	task, err := e.led.Task("T-2")
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(task.Title)); n != childTitleRunes {
		t.Fatalf("child title = %q, %d runes, want %d", task.Title, n, childTitleRunes)
	}
	if !strings.HasPrefix(task.Title, "[T-1/a] ") {
		t.Fatalf("child title = %q, want the [parent/ticket] prefix", task.Title)
	}
}

func TestSpecChildRequestInheritsParentAndTicketScope(t *testing.T) {
	planText := `[[ticket]]
id = "narrow"
title = "Narrow"
prompt = "do narrow"
scope = ["internal/flow/"]
test_cmd = "true"

[[ticket]]
id = "wide"
title = "Wide"
prompt = "do wide"
`
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	e.project.TestCmd = "go test ./..."
	e.deps.TestRunner = func(context.Context, string, string) (string, error) { return "", nil }

	req := specReq()
	req.ReviewerAlts = []Lane{{Harness: "third", Model: "model-c", Actor: "Rin"}}
	req.ReviewerBefore = []Lane{{Harness: "first", Model: "model-f"}}
	req.ReviewerOverCap = "D-9"
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	parent := specReq()
	narrow := storedRequest(t, e, "T-2")
	for _, got := range []struct {
		name string
		val  string
		want string
	}{
		{"tier", narrow.Tier, TierOneShot},
		{"harness", narrow.Harness, parent.Harness},
		{"model", narrow.Model, parent.Model},
		{"effort", narrow.Effort, parent.Effort},
		{"writer profile", narrow.WriterProfile, parent.WriterProfile},
		{"reviewer profile", narrow.ReviewerProfile, parent.ReviewerProfile},
		{"writer actor", narrow.WriterActor, parent.WriterActor},
		{"reviewer actor", narrow.ReviewerActor, parent.ReviewerActor},
		{"test command", narrow.TestCmd, e.project.TestCmd},
		{"extra test command", narrow.ExtraTestCmd, "true"},
	} {
		if got.val != got.want {
			t.Fatalf("%s = %q, want %q", got.name, got.val, got.want)
		}
	}
	if narrow.Reviewer != parent.Reviewer {
		t.Fatalf("reviewer lane = %+v, want the parent's %+v", narrow.Reviewer, parent.Reviewer)
	}
	if len(narrow.ReviewerAlts) != 1 || narrow.ReviewerAlts[0] != req.ReviewerAlts[0] {
		t.Fatalf("reviewer alts = %+v, want the parent's %+v", narrow.ReviewerAlts, req.ReviewerAlts)
	}
	if len(narrow.ReviewerBefore) != 1 || narrow.ReviewerBefore[0] != req.ReviewerBefore[0] {
		t.Fatalf("earlier lanes = %+v, want the parent's %+v", narrow.ReviewerBefore, req.ReviewerBefore)
	}
	if narrow.ReviewerOverCap != "D-9" {
		t.Fatalf("reviewer over cap = %q, want the parent's D-9", narrow.ReviewerOverCap)
	}
	if strings.Join(narrow.Scope, ",") != "internal/flow/" {
		t.Fatalf("narrow scope = %v, want the ticket's own scope", narrow.Scope)
	}
	wide := storedRequest(t, e, "T-3")
	if strings.Join(wide.Scope, ",") != strings.Join(parent.Scope, ",") {
		t.Fatalf("wide scope = %v, want the request scope %v", wide.Scope, parent.Scope)
	}
	if wide.ExtraTestCmd != "" {
		t.Fatalf("wide extra test command = %q, want none", wide.ExtraTestCmd)
	}
}

func TestSpecChildGateRunsProjectTestBeforeTicketTest(t *testing.T) {
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
test_cmd = "true"
`
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	e.project.TestCmd = "make test"
	var calls []string
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		calls = append(calls, cmd)
		if cmd == "make test" {
			return "FAIL: broken", errors.New("exit status 1")
		}
		return "", nil
	}
	e.herdr.onPrompt = func(string) { _ = report.Write(e.reportDir, "T-2", "", "tried") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil && !strings.Contains(err.Error(), "test failed twice") {
		t.Fatalf("Run error = %v, want the parent stopped on the child's failing gate", err)
	}
	if err == nil {
		t.Fatal("Run succeeded with a failing project test command")
	}
	for _, cmd := range calls {
		if cmd == "true" {
			t.Fatalf("the ticket's extra check ran although the project command failed: %v", calls)
		}
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "child a (T-2) stopped: test failed twice: make test") {
		t.Fatalf("escalate = %v, want the child stop naming the project command", esc)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	wantStatus(t, e.led, "T-2", "stopped")
}

func TestSpecChildGateNeedsBothCommandsToPass(t *testing.T) {
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
test_cmd = "extra check"
`
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	var calls []string
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		calls = append(calls, cmd)
		return "", nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Join(calls, ",") != "true,extra check" {
		t.Fatalf("test commands = %v, want the project's then the ticket's", calls)
	}
	wantStatus(t, e.led, "T-2", "done")
	wantStatus(t, e.led, id, "done")
}

func TestSpecExtraTestFailureGetsOneFixRound(t *testing.T) {
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
test_cmd = "extra check"
`
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	var calls []string
	extra := 0
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		calls = append(calls, cmd)
		if cmd == "extra check" {
			extra++
			if extra == 1 {
				return "FAIL: extra broke", errors.New("exit status 1")
			}
		}
		return "", nil
	}
	e.herdr.onPrompt = func(string) { _ = report.Write(e.reportDir, "T-2", "", "fixed the extra check") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Join(calls, ",") != "true,extra check,true,extra check" {
		t.Fatalf("test commands = %v, want the project command first in both rounds", calls)
	}
	if len(e.herdr.prompts) != 1 || !strings.Contains(e.herdr.prompts[0], "extra broke") {
		t.Fatalf("fix prompts = %v, want one carrying the extra check's failure", e.herdr.prompts)
	}
	wantStatus(t, e.led, "T-2", "done")
	wantStatus(t, e.led, id, "done")
	// The test event names the extra command, not the project command.
	test := eventLines(t, e.led, "T-2", "test")
	if len(test) < 2 || !isTestFailLine(test[0]) || strings.HasPrefix(test[0], "fail: true") {
		t.Fatalf("test events = %v, want the first naming the extra command", test)
	}
}

func TestSpecExtraTestRunsAfterTheReviewFix(t *testing.T) {
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
tier = "reviewed"
test_cmd = "extra check"
`
	s := newSpecRun(t, "# Spec\n", planText)
	s.verdict = func(n int) string {
		if n == 1 {
			return "VERDICT: blocking: the name is wrong"
		}
		return "VERDICT: OK\nfixed"
	}
	e := s.e
	var calls []string
	e.deps.TestRunner = func(_ context.Context, _, cmd string) (string, error) {
		calls = append(calls, cmd)
		return "", nil
	}
	e.herdr.onPrompt = func(string) { _ = report.Write(e.reportDir, "T-2", "", "fixed the finding") }

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	extra := 0
	for _, cmd := range calls {
		if cmd == "extra check" {
			extra++
		}
	}
	if extra != 2 {
		t.Fatalf("extra check ran %d times, want the gate and the check after the review fix: %v", extra, calls)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("review fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	wantStatus(t, e.led, "T-2", "done")
	wantStatus(t, e.led, id, "done")
}

func TestSpecRefusesInvalidTicketTestCmd(t *testing.T) {
	for name, tc := range map[string]struct {
		cmd  string
		want string
	}{
		"blank":        {"   ", "must not be empty"},
		"too long":     {strings.Repeat("x", maxChildTestCmd+1), "at most 300 characters"},
		"line break":   {"a\nb", "must not contain a line break"},
		"carriage ret": {"a\rb", "must not contain a line break"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ticketTestCmd(plan.Ticket{ID: "a", TestCmd: tc.cmd})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ticketTestCmd(%q) = %v, want one containing %q", tc.cmd, err, tc.want)
			}
		})
	}

	// The same refusal stops the parent before any child starts.
	planText := "[[ticket]]\nid = \"a\"\ntitle = \"A\"\nprompt = \"do a\"\ntest_cmd = \"   \"\n"
	s := newSpecRun(t, "# Spec\n", planText)
	e := s.e
	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err == nil || !strings.Contains(err.Error(), "test_cmd: must not be empty") {
		t.Fatalf("Run error = %v, want the ticket test_cmd refusal", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(s.prompts) != 0 {
		t.Fatalf("children launched although a ticket is invalid: %v", s.prompts)
	}
	if tasks, _ := e.led.Tasks(); len(tasks) != 1 {
		t.Fatalf("tasks = %d, want only the parent", len(tasks))
	}
}

func TestSpecChildStopStopsParentAndListsTheRest(t *testing.T) {
	s := newSpecRun(t, "# Spec\n", threeTickets)
	e := s.e
	e.git.landErrOnBranch = map[string]error{taskBranch("T-3", "[T-1/b] B"): errors.New("boom")}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err == nil {
		t.Fatal("Run succeeded although child b stopped")
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	want := "child b (T-3) stopped: land failed: boom"
	if len(esc) != 1 || esc[0] != want {
		t.Fatalf("escalate = %v, want exactly [%q]", esc, want)
	}
	dispatch := strings.Join(eventLines(t, e.led, id, "dispatch"), "\n")
	if !strings.Contains(dispatch, "not run: c") {
		t.Fatalf("dispatch events %q lack the not run line", dispatch)
	}
	reports := eventLines(t, e.led, id, "report")
	if len(reports) < 2 || reports[len(reports)-2] != "child a T-2 done" || reports[len(reports)-1] != "child b T-3 stopped: land failed: boom" {
		t.Fatalf("report events = %v, want the done child and the stopped child's reason", reports)
	}
	wantStatus(t, e.led, "T-2", "done")
	wantStatus(t, e.led, "T-3", "stopped")
	if _, err := e.led.Task("T-4"); err == nil {
		t.Fatal("task c was created although child b stopped")
	}
	if _, err := os.Stat(filepath.Join(e.project.WorktreesDir, "T-4")); !os.IsNotExist(err) {
		t.Fatalf("worktree of c exists: %v", err)
	}
	// The stopped child keeps its worktree, as any stopped task does.
	if _, err := os.Stat(filepath.Join(e.project.WorktreesDir, "T-3")); err != nil {
		t.Fatalf("worktree of the stopped child is gone: %v", err)
	}
}

func TestSpecRefusesReviewedChildWithoutIndependentReviewer(t *testing.T) {
	planText := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
tier = "reviewed"
`
	for name, mutate := range map[string]func(*Request){
		"same lane":    func(r *Request) { r.Reviewer = Lane{Harness: "fake", Model: "model-a"} },
		"no reviewer":  func(r *Request) { r.Reviewer = Lane{} },
		"unknown lane": func(r *Request) { r.Reviewer = Lane{Harness: "nope"} },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSpecRun(t, "# Spec\n", planText)
			e := s.e
			r := specReq()
			mutate(&r)
			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil {
				t.Fatal("Run succeeded although the reviewed child has no independent reviewer")
			}
			wantStatus(t, e.led, id, "stopped")
			esc := eventLines(t, e.led, id, "escalate")
			if len(esc) != 1 || !strings.HasPrefix(esc[0], "ticket a: flow: ") {
				t.Fatalf("escalate = %v, want the child preflight refusal", esc)
			}
			if len(s.prompts) != 0 {
				t.Fatalf("children launched although the child preflight failed: %v", s.prompts)
			}
			if tasks, _ := e.led.Tasks(); len(tasks) != 1 {
				t.Fatalf("tasks = %d, want only the parent", len(tasks))
			}
		})
	}
}

func TestSpecStaleReportsDoNotAnswerAChild(t *testing.T) {
	s := newSpecRun(t, "# Spec\n", threeTickets)
	e := s.e
	s.childReport = func(id string) string {
		if id == "T-3" {
			return "done b"
		}
		return "done a"
	}
	// After child a landed, leave a report for the parent and one for the
	// finished child: the next child must not be answered by either.
	lands := 0
	e.git.onLand = func() {
		s.order = append(s.order, "land")
		lands++
		if lands == 1 {
			_ = report.Write(e.reportDir, "T-1", "", "stale parent report")
			_ = report.Write(e.reportDir, "T-2", "", "stale child report")
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	reports := eventLines(t, e.led, "T-3", "report")
	if len(reports) != 1 || reports[0] != "done b" {
		t.Fatalf("child b reports = %v, want its own report only", reports)
	}
	if left := pendingReports(t, e.reportDir, "T-1"); left != 0 {
		t.Fatalf("stale reports of the parent still present: %d", left)
	}
	if left := pendingReports(t, e.reportDir, "T-2"); left != 1 {
		t.Fatalf("the previous child's leftover = %d reports, want it untouched", left)
	}
	wantStatus(t, e.led, id, "done")
}

func TestResumeRefusesSpecTier(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("Build it", TierSpec, "t/1-build-it")
	if err != nil {
		t.Fatal(err)
	}
	r := specReq()
	encoded, err := encodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetTaskRequest(id, encoded, filepath.Join(e.project.WorktreesDir, id)); err != nil {
		t.Fatal(err)
	}
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatal(err)
	}

	_, err = Resume(context.Background(), e.deps, e.repo, e.project, id)
	want := "resume refused: the spec tier cannot be resumed in M3"
	if err == nil || err.Error() != want {
		t.Fatalf("Resume error = %v, want %q", err, want)
	}
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || esc[0] != want {
		t.Fatalf("escalate events = %v, want exactly one with the refusal", esc)
	}
	if e.herdr.panes != 0 {
		t.Fatalf("panes opened by a refused resume: %d", e.herdr.panes)
	}
}

func TestChildRequestRefusesSpecTicket(t *testing.T) {
	_, err := childRequest("T-1", specReq(), config.Project{TestCmd: "true"}, "# Spec\n", plan.Ticket{ID: "a", Title: "A", Prompt: "do a", Tier: TierSpec})
	if err == nil || !strings.Contains(err.Error(), "ticket a: tier: the spec tier cannot nest") {
		t.Fatalf("childRequest error = %v, want the nested spec refusal", err)
	}
}

// TestSpecChildrenNeverUseTheSpecLane: the spec phase runs on SpecLane, but a
// child keeps the request's own writer lane; SpecLane is never a child's lane.
func TestSpecChildrenNeverUseTheSpecLane(t *testing.T) {
	s := newSpecRun(t, "# Spec\n", threeTickets)
	e := s.e
	r := specReq()
	r.SpecLane = Lane{Harness: "fake", Model: "spec-model", Effort: "low"}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	parentRuns, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(parentRuns) != 2 {
		t.Fatalf("parent runs = %+v, want the spec-writer and the plan-writer", parentRuns)
	}
	for _, run := range parentRuns {
		if run.Model != "spec-model" {
			t.Errorf("parent run %s model = %q, want spec-model (the spec lane)", run.Role, run.Model)
		}
	}
	for _, childID := range []string{"T-2", "T-3", "T-4"} {
		if got := storedRequest(t, e, childID); got.SpecLane != (Lane{}) {
			t.Errorf("child %s stored SpecLane = %+v, want none", childID, got.SpecLane)
		}
		runs, err := e.led.Runs(childID)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 0 {
			t.Fatalf("child %s has no runs", childID)
		}
		for _, run := range runs {
			if run.Model == "spec-model" {
				t.Errorf("child %s run %s used the spec lane: %+v", childID, run.Role, run)
			}
			if run.Harness != r.Harness || run.Model != r.Model {
				t.Errorf("child %s run %s = %s/%s, want the request lane %s/%s", childID, run.Role, run.Harness, run.Model, r.Harness, r.Model)
			}
		}
	}
}
