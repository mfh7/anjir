package flow

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestWithWriterScratchClaudeHome(t *testing.T) {
	agent := []string{"claude", "--model", "m", "prompt text"}
	cases := []struct {
		name, harness, home string
		want                []string
	}{
		{"claude set", "claude", "/p/home", []string{"env", "TMPDIR=/s", "CLAUDE_CONFIG_DIR=/p/home", "claude", "--model", "m", "prompt text"}},
		{"claude empty", "claude", "", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"claude spaces", "claude", "/p/my home/x y", []string{"env", "TMPDIR=/s", "CLAUDE_CONFIG_DIR=/p/my home/x y", "claude", "--model", "m", "prompt text"}},
		{"pi set", "pi", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"opencode set", "opencode", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"codex set", "codex", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
		{"omp set", "omp", "/p/home", []string{"env", "TMPDIR=/s", "claude", "--model", "m", "prompt text"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := withWriterScratch(agent, "/s", c.harness, c.home)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("argv = %q, want %q", got, c.want)
			}
		})
	}
}

// TestRunClaudeHomeResolver pins the single resolver: the seat profile wins,
// else the process CLAUDE_CONFIG_DIR, else nothing; a non-claude harness
// answers nothing whatever the two inputs say (WATCHHOME).
func TestRunClaudeHomeResolver(t *testing.T) {
	rows := []struct {
		name, harness, seat, clientEnv, want string
	}{
		{"seat wins over the variable", "claude", "/p/seat", "/p/env", "/p/seat"},
		{"no seat takes the variable", "claude", "", "/p/env", "/p/env"},
		{"neither", "claude", "", "", ""},
		{"pi ignores both", "pi", "/p/seat", "/p/env", ""},
		{"opencode ignores both", "opencode", "/p/seat", "/p/env", ""},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Setenv(writerClaudeConfigEnv, r.clientEnv)
			if got := runClaudeHome(r.harness, r.seat); got != r.want {
				t.Fatalf("runClaudeHome = %q, want %q", got, r.want)
			}
		})
	}
}

// runClaudeHomeForTest resolves with an explicit inherited value.
func runClaudeHomeForTest(t *testing.T, harnessName, seat string) string {
	t.Helper()
	t.Setenv(writerClaudeConfigEnv, "/injected/home")
	return runClaudeHome(harnessName, seat)
}

// TestClaudeHomeInjectionWinsOverShellEnv runs a real shell with a conflicting
// CLAUDE_CONFIG_DIR in its environment through the command withWriterScratch
// builds: the injected value is what the agent sees - a pane shell carrying
// another home cannot win (WATCHHOME, D-2809).
func TestClaudeHomeInjectionWinsOverShellEnv(t *testing.T) {
	dir := t.TempDir()
	agent := []string{"/bin/sh", "-c", `printf %s "$CLAUDE_CONFIG_DIR"`}
	argv := withWriterScratch(agent, dir, "claude", runClaudeHomeForTest(t, "claude", ""))
	if len(argv) < 2 || argv[0] != "env" {
		t.Fatalf("argv = %q, want the env wrapper", argv)
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), writerClaudeConfigEnv+"=/pane/shell/other")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("run the injected command: %v", err)
	}
	if got := string(out); got != os.Getenv(writerClaudeConfigEnv) {
		t.Fatalf("agent sees %q, want the injected %q", got, os.Getenv(writerClaudeConfigEnv))
	}
}

// claudeEnv is newEnv with a harness named claude.
func claudeEnv(t *testing.T) env {
	e := newEnv(t)
	e.deps.Harnesses["claude"] = harness.Harness{Name: "claude", Cmd: "fake-claude", PromptArgs: []string{"--prompt", "{prompt}"}}
	return e
}

func TestWriterLaunchCarriesClaudeConfigDir(t *testing.T) {
	e := claudeEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	home := "/profiles/my claude home"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: home})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	argv := e.herdr.argvs[0]
	want := []string{"env", "TMPDIR=" + wantScratchDir(e, id), "CLAUDE_CONFIG_DIR=" + home, "fake-claude"}
	if len(argv) < len(want) || !reflect.DeepEqual(argv[:len(want)], want) {
		t.Fatalf("argv = %q, want prefix %q", argv, want)
	}
}

func TestWriterLaunchWithoutClaudeHomeIsUnchanged(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	for _, home := range []string{""} {
		e := claudeEnv(t)
		e.herdr.onRun = e.workerReports("did it")
		if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: home}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		argv := e.herdr.argvs[0]
		if argv[0] != "env" || !strings.HasPrefix(argv[1], "TMPDIR=") || argv[2] != "fake-claude" {
			t.Fatalf("argv = %q, want env TMPDIR=... fake-claude", argv)
		}
	}
}

func TestWriterLaunchNonClaudeHarnessGetsNoVariable(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did it")
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", WriterClaudeHome: "/p/home"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, a := range e.herdr.argvs[0] {
		if strings.HasPrefix(a, "CLAUDE_CONFIG_DIR=") {
			t.Fatalf("a non-claude writer got %q: %q", a, e.herdr.argvs[0])
		}
	}
}

func TestRelaunchKeepsClaudeConfigDir(t *testing.T) {
	e := claudeEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("herdr: agent_not_found")
		}
		return nil
	}
	fileReport := e.workerReports("did it")
	launches := 0
	e.herdr.onRun = func(dir string, argv []string) {
		launches++
		if launches == 2 {
			fileReport(dir, argv)
		}
	}
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude", WriterClaudeHome: "/p/h"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.argvs) != 2 {
		t.Fatalf("launches = %d, want 2", len(e.herdr.argvs))
	}
	if !reflect.DeepEqual(e.herdr.argvs[0], e.herdr.argvs[1]) {
		t.Fatalf("relaunch argv %q differs from the first %q", e.herdr.argvs[1], e.herdr.argvs[0])
	}
	if e.herdr.argvs[1][2] != "CLAUDE_CONFIG_DIR=/p/h" {
		t.Fatalf("relaunch argv lacks the variable: %q", e.herdr.argvs[1])
	}
}

// waitHomes records, on every agent-start wait, the Claude home the ledger
// holds for each then-running run, keyed "role=home" (WATCHHOME).
func waitHomes(t *testing.T, e *env, homes map[string]bool) func(int) error {
	return func(int) error {
		runs, err := e.led.RunningRuns()
		if err != nil {
			t.Errorf("RunningRuns: %v", err)
			return nil
		}
		for _, r := range runs {
			v, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(r.ID))
			if err != nil {
				t.Errorf("Setting run home %d: %v", r.ID, err)
			} else if ok {
				homes[r.Role+"="+v] = true
			}
		}
		return nil
	}
}

// assertNoClaudeHomeKeys: after the task ends, no run of it holds a record
// anymore (WATCHHOME).
func assertNoClaudeHomeKeys(t *testing.T, e env, id string) {
	t.Helper()
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) == 0 {
		t.Fatalf("no runs recorded for %s", id)
	}
	for _, r := range runs {
		if _, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(r.ID)); err != nil || ok {
			t.Errorf("run %d: the home key survived the task: ok %v err %v", r.ID, ok, err)
		}
	}
}

// TestRunBookRecordsClaudeHome: startHome records the pane's Claude home
// beside the run under ledger.RunClaudeHomeKey; start and an empty home record
// nothing; end clears the record (WATCHHOME).
func TestRunBookRecordsClaudeHome(t *testing.T) {
	e := newEnv(t)
	tid, err := e.led.NewTask("record", "one-shot", "anjir2/record-home")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	b := newRunBook(e.led)
	open, err := b.startHome(tid, "code-writer", "claude", "opus", "p1", "", "/profiles/a home")
	if err != nil {
		t.Fatalf("startHome: %v", err)
	}
	if got, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(open)); err != nil || !ok || got != "/profiles/a home" {
		t.Fatalf("recorded home = %q ok %v err %v, want the home", got, ok, err)
	}
	plain, err := b.start(tid, "code-writer", "pi", "glm", "p2", "")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if _, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(plain)); err != nil || ok {
		t.Fatalf("start without a home left a key: ok %v err %v", ok, err)
	}
	empty, err := b.startHome(tid, "code-writer", "pi", "glm", "p3", "", "")
	if err != nil {
		t.Fatalf("startHome with an empty home: %v", err)
	}
	if _, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(empty)); err != nil || ok {
		t.Fatalf("an empty home was recorded: ok %v err %v", ok, err)
	}
	if err := b.end(open, "done", ""); err != nil {
		t.Fatalf("end: %v", err)
	}
	if _, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(open)); err != nil || ok {
		t.Fatalf("the key survived the run's end: ok %v err %v", ok, err)
	}
}

// TestClaudeWriterRunRecordsInheritedConfigDir: a claude pane launched with no
// seat profile resolves its home to the process's CLAUDE_CONFIG_DIR, and that
// value is BOTH injected into the pane command and recorded beside the run
// (WATCHHOME, D-2807 and D-2809) - the shape settings.go can never name for a
// seat that does not write or review, and a pane shell with another
// CLAUDE_CONFIG_DIR cannot override the injection.
func TestClaudeWriterRunRecordsInheritedConfigDir(t *testing.T) {
	e := claudeEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "/inherited/home")
	e.herdr.onRun = e.workerReports("did it")
	homes := map[string]bool{}
	e.herdr.waitFails = waitHomes(t, &e, homes)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "claude"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(homes) != 1 || !homes["code-writer=/inherited/home"] {
		t.Fatalf("homes = %v, want only the inherited CLAUDE_CONFIG_DIR on the writer run", homes)
	}
	// The value is INJECTED into the pane command, not left to shell
	// inheritance (D-2809): whatever the pane's shell carries, claude starts
	// in the recorded home.
	injected := false
	for _, a := range e.herdr.argvs[0] {
		if a == "CLAUDE_CONFIG_DIR=/inherited/home" {
			injected = true
		}
	}
	if !injected {
		t.Fatalf("pane command %q lacks the injected inherited home", e.herdr.argvs[0])
	}
	assertNoClaudeHomeKeys(t, e, id)
}

// TestClaudeReviewerRunRecordsSeatHome: the claude reviewer round records the
// seat profile its pane ran with, beside its own run; the writer's non-claude
// run records nothing (WATCHHOME).
func TestClaudeReviewerRunRecordsSeatHome(t *testing.T) {
	e := reviewerHomeEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "/inherited/decoy")
	e.deps.ReviewerClaudeHome = func(seat string) (string, error) {
		if seat == "doc-reviewer" {
			return "/profiles/rev home", nil
		}
		return "", nil
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	homes := map[string]bool{}
	e.herdr.waitFails = waitHomes(t, &e, homes)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedClaudeReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(homes) != 1 || !homes["doc-reviewer=/profiles/rev home"] {
		t.Fatalf("homes = %v, want only the claude reviewer run's home", homes)
	}
	assertNoClaudeHomeKeys(t, e, id)
}

// TestFixRunCarriesLaunchHome: the review fix opens its new code-writer run on
// the writer's already-launched pane; it records the home carried from that
// pane's launch even when the process resolves another one in between (a
// resume or any environment change), so the record cannot name a home the
// running pane does not use (WATCHHOME, D-2813).
func TestFixRunCarriesLaunchHome(t *testing.T) {
	e := reviewerHomeEnv(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "/launch/home")
	routed := routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			// the writer pane is already launched when the review starts: from
			// here the process resolves another home.
			t.Setenv("CLAUDE_CONFIG_DIR", "/after/env")
		}
		routed(dir, argv)
	}
	inner := e.workerReportsAgain("fixed it")
	carried := ""
	e.herdr.onPrompt = func(text string) {
		runs, err := e.led.RunningRuns()
		if err != nil {
			t.Errorf("RunningRuns: %v", err)
		}
		for _, r := range runs {
			if r.Role != "code-writer" {
				continue
			}
			if v, ok, err := e.led.Setting(ledger.RunClaudeHomeKey(r.ID)); err == nil && ok {
				carried = v
			}
		}
		inner(text)
	}
	req := reviewedClaudeReq()
	req.Harness = "claude"
	// the blocking verdict repeats at verification and stops the task: the fix
	// round has run by then, which is all this test observes.
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err != nil && !strings.Contains(err.Error(), "verification:") {
		t.Fatalf("Run: %v", err)
	}
	if carried != "/launch/home" {
		t.Fatalf("fix run recorded %q, want the home carried from the writer launch", carried)
	}
}
