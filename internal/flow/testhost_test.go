package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/remotetest"
)

// remoteCall records one gate command sent to a test machine.
type remoteCall struct {
	in remotetest.Input
}

// fakeRemote stands in for remotetest.Run in the gate tests. No ssh starts.
type fakeRemote struct {
	calls  []remoteCall
	answer func(in remotetest.Input, n int) remotetest.Result
}

func (f *fakeRemote) run(_ context.Context, in remotetest.Input) remotetest.Result {
	f.calls = append(f.calls, remoteCall{in: in})
	if f.answer == nil {
		return remotetest.Result{Outcome: remotetest.Passed{}}
	}
	return f.answer(in, len(f.calls))
}

// localCall records one gate command run on this computer.
type localCall struct {
	dir, cmd string
}

// fakeLocal is the local test runner of the gate tests.
type fakeLocal struct {
	calls  []localCall
	answer func(ctx context.Context, dir, cmd string) (string, error)
}

func (f *fakeLocal) run(ctx context.Context, dir, cmd string) (string, error) {
	f.calls = append(f.calls, localCall{dir: dir, cmd: cmd})
	if f.answer != nil {
		return f.answer(ctx, dir, cmd)
	}
	return "ok", nil
}

// requiredCmdFor fills the required-tests command with one name.
func requiredCmdFor(name string) string {
	return strings.ReplaceAll(requiredCmd, "{names}", name)
}

// passingRemote answers a gate command with a passing result.
func passingRemote(in remotetest.Input) remotetest.Result {
	switch in.Command {
	case "extra-cmd":
		return remotetest.Result{Output: []byte("extra ok\n"), Outcome: remotetest.Passed{}}
	case requiredCmdFor("TestA"):
		return remotetest.Result{Output: []byte("--- PASS: TestA (0.00s)\n"), Outcome: remotetest.Passed{}}
	default:
		return remotetest.Result{Output: []byte("main ok\n"), Outcome: remotetest.Passed{}}
	}
}

// passingLocal answers a gate command with a passing result on this computer.
func passingLocal(_ context.Context, _, cmd string) (string, error) {
	if cmd == requiredCmdFor("TestA") {
		return "--- PASS: TestA (0.00s)\n", nil
	}
	return "local ok\n", nil
}

// gateAllRequest is a one-shot request with the extra and required commands.
func gateAllRequest() Request {
	return Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake", ExtraTestCmd: "extra-cmd", RequiredTests: []string{"TestA"}}
}

// remoteGateEnv builds a flow env with the test machines set to hosts and
// fake remote and local runners.
func remoteGateEnv(t *testing.T, hosts ...string) (env, *fakeRemote, *fakeLocal) {
	t.Helper()
	e := newEnv(t)
	e.project.RequiredTests = requiredProject()
	remote := &fakeRemote{}
	local := &fakeLocal{}
	e.deps.TestRunner = local.run
	e.deps.RunRemote = remote.run
	e.deps.TestHosts = func() ([]string, error) { return hosts, nil }
	e.deps.TestEnv = []string{"BAZ=qux", "FOO=bar"}
	e.deps.WorkerTimeout = 7 * time.Minute
	return e, remote, local
}

func TestRemoteGatePasses(t *testing.T) {
	e, remote, local := remoteGateEnv(t, "a")
	e.herdr.onRun = e.workerReports("did it")
	remote.answer = func(in remotetest.Input, _ int) remotetest.Result { return passingRemote(in) }
	local.answer = passingLocal

	id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
	if len(remote.calls) != len(wantCmds) {
		t.Fatalf("remote calls = %d, want %d", len(remote.calls), len(wantCmds))
	}
	wantDir := filepath.Join(e.project.WorktreesDir, "T-1")
	for i, c := range remote.calls {
		in := c.in
		if in.Host != "a" || in.Command != wantCmds[i] {
			t.Errorf("remote call %d = host %q command %q, want a and %q", i, in.Host, in.Command, wantCmds[i])
		}
		if in.Dir != wantDir {
			t.Errorf("remote call %d dir = %q, want %q", i, in.Dir, wantDir)
		}
		if !slices.Equal(in.Env, []string{"BAZ=qux", "FOO=bar"}) {
			t.Errorf("remote call %d env = %q, want the project [env] entries", i, in.Env)
		}
		if in.TimeLimit != 7*time.Minute {
			t.Errorf("remote call %d time limit = %v, want the worker timeout", i, in.TimeLimit)
		}
		if in.QueueLimit != 20*time.Minute {
			t.Errorf("remote call %d queue limit = %v, want 20m", i, in.QueueLimit)
		}
		if in.HomeLimit != 0 {
			t.Errorf("remote call %d home limit = %d, want 0", i, in.HomeLimit)
		}
	}
	landDir := wantDir + ".land"
	if len(local.calls) != len(wantCmds) {
		t.Fatalf("local calls = %d, want the last run's %d commands", len(local.calls), len(wantCmds))
	}
	for i, c := range local.calls {
		if c.dir != landDir || c.cmd != wantCmds[i] {
			t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, landDir, wantCmds[i])
		}
	}
	wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
	if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
		t.Fatalf("test events = %q, want %q", got, wantTests)
	}
	hosts := eventLines(t, e.led, id, "gate-host")
	if len(hosts) != 1 || hosts[0] != "tests ran on a" {
		t.Fatalf("gate-host events = %q, want [tests ran on a]", hosts)
	}
	evs, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	hostAt, testAt := -1, -1
	for i, ev := range evs {
		if ev.Kind == "gate-host" && hostAt < 0 {
			hostAt = i
		}
		if ev.Kind == "test" && testAt < 0 {
			testAt = i
		}
	}
	if hostAt < 0 || testAt < 0 || hostAt >= testAt {
		t.Fatalf("gate-host at %d and test at %d, want gate-host before the test line", hostAt, testAt)
	}
}

func TestRemoteGateRedStays(t *testing.T) {
	for _, tc := range []struct {
		name, wantLine string
		output         string
		outcome        remotetest.Outcome
	}{
		{
			name:     "exit status",
			output:   "FAIL main\n",
			outcome:  remotetest.CommandFailed{ExitCode: 1},
			wantLine: "remote test on a: exit status 1",
		},
		{
			name:     "time limit",
			output:   "still running\n",
			outcome:  remotetest.CommandFailed{TimedOut: true},
			wantLine: "remote test on a: over the time limit",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, remote, local := remoteGateEnv(t, "a", "b")
			e.herdr.onRun = e.workerReports("did it")
			e.herdr.onPrompt = e.workerReportsAgain("fixed it")
			remote.answer = func(remotetest.Input, int) remotetest.Result {
				return remotetest.Result{Output: []byte(tc.output), Outcome: tc.outcome}
			}

			id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
			if err == nil || !strings.Contains(err.Error(), "test failed twice") {
				t.Fatalf("Run error = %v, want a stopped task", err)
			}
			if !strings.Contains(err.Error(), tc.wantLine) {
				t.Errorf("Run error = %v, want it to name %q", err, tc.wantLine)
			}
			wantStatus(t, e.led, id, "stopped")
			for _, c := range remote.calls {
				if c.in.Host != "a" {
					t.Errorf("remote call to %q, want only the first machine a", c.in.Host)
				}
			}
			if len(local.calls) != 0 {
				t.Fatalf("local calls = %v, want none on a red remote test", local.calls)
			}
			if len(e.herdr.prompts) != 1 {
				t.Fatalf("fix prompts = %d, want 1", len(e.herdr.prompts))
			}
			prompt := e.herdr.prompts[0]
			for _, want := range []string{tc.output, tc.wantLine} {
				if !strings.Contains(prompt, want) {
					t.Errorf("fix prompt lacks %q: %q", want, prompt)
				}
			}
			hosts := eventLines(t, e.led, id, "gate-host")
			if len(hosts) != 2 || hosts[0] != "tests ran on a" || hosts[1] != "tests ran on a" {
				t.Fatalf("gate-host events = %q, want two rounds on a", hosts)
			}
			testLines := eventLines(t, e.led, id, "test")
			if len(testLines) == 0 || !isTestFailLine(testLines[0]) {
				t.Fatalf("test events = %q, want a failing line", testLines)
			}
			logPath := gateLogFile(t, e.reportDir, testLines[0])
			data, readErr := os.ReadFile(logPath)
			if readErr != nil {
				t.Fatalf("read gate log: %v", readErr)
			}
			if !strings.HasSuffix(string(data), tc.wantLine+"\n") {
				t.Errorf("gate log = %q, want it to end with %q", string(data), tc.wantLine)
			}
		})
	}

	t.Run("required without pass lines", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		e.herdr.onRun = e.workerReports("did it")
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Command == requiredCmdFor("TestA") {
				return remotetest.Result{Output: []byte("required ran, nothing passed here\n"), Outcome: remotetest.CommandFailed{ExitCode: 1}}
			}
			return passingRemote(in)
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err == nil || !strings.Contains(err.Error(), "test failed twice") {
			t.Fatalf("Run error = %v, want a stopped task", err)
		}
		wantStatus(t, e.led, id, "stopped")
		for _, c := range remote.calls {
			if c.in.Host != "a" {
				t.Errorf("remote call to %q, want only the first machine a", c.in.Host)
			}
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want none on a red required command", local.calls)
		}
		const remoteLine = "remote test on a: exit status 1"
		if len(e.herdr.prompts) != 1 || !strings.Contains(e.herdr.prompts[0], remoteLine) {
			t.Fatalf("fix prompt = %q, want it to carry %q", e.herdr.prompts, remoteLine)
		}
		hosts := eventLines(t, e.led, id, "gate-host")
		if len(hosts) != 2 || hosts[0] != "tests ran on a" || hosts[1] != "tests ran on a" {
			t.Fatalf("gate-host events = %q, want two rounds on a", hosts)
		}
		testLines := eventLines(t, e.led, id, "test")
		if len(testLines) == 0 || !strings.Contains(testLines[0], "required tests missing, skipped or failing: TestA") {
			t.Fatalf("test events = %q, want the missing required name", testLines)
		}
		data, readErr := os.ReadFile(gateLogFile(t, e.reportDir, testLines[0]))
		if readErr != nil {
			t.Fatalf("read gate log: %v", readErr)
		}
		if !strings.Contains(string(data), remoteLine) {
			t.Errorf("gate log lacks %q: %q", remoteLine, string(data))
		}
	})

	t.Run("long required names keep the diagnostic", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a")
		e.herdr.onRun = e.workerReports("did it")
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		names := make([]string, maxRequiredTests)
		for i := range names {
			names[i] = fmt.Sprintf("Test%s_%02d", strings.Repeat("A", 80), i)
		}
		req := gateAllRequest()
		req.RequiredTests = names
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Command != "true" && in.Command != "extra-cmd" {
				return remotetest.Result{Output: []byte("required ran, no pass lines\n"), Outcome: remotetest.CommandFailed{ExitCode: 1}}
			}
			return passingRemote(in)
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
		if err == nil || !strings.Contains(err.Error(), "test failed twice") {
			t.Fatalf("Run error = %v, want a stopped task", err)
		}
		wantStatus(t, e.led, id, "stopped")
		const remoteLine = "remote test on a: exit status 1"
		if len(e.herdr.prompts) != 1 || !strings.Contains(e.herdr.prompts[0], remoteLine) {
			t.Fatalf("fix prompt = %q, want it to carry %q with the long missing-name list", e.herdr.prompts, remoteLine)
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want none on a red required command", local.calls)
		}
	})
}

func TestRemoteGateUnreachableGoesOn(t *testing.T) {
	t.Run("next machine", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		local.answer = passingLocal
		e.herdr.onRun = e.workerReports("did it")
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Host == "a" {
				return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New("host unreachable: ssh failed"), Unreachable: true}}
			}
			return passingRemote(in)
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(remote.calls) != 6 {
			t.Fatalf("remote calls = %d, want each of the three commands to try a then b", len(remote.calls))
		}
		for i, c := range remote.calls {
			wantHost := "a"
			if i%2 == 1 {
				wantHost = "b"
			}
			if c.in.Host != wantHost {
				t.Errorf("remote call %d host = %q, want %q", i, c.in.Host, wantHost)
			}
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		landDir := filepath.Join(e.project.WorktreesDir, "T-1") + ".land"
		if len(local.calls) != len(wantCmds) {
			t.Fatalf("local calls = %v, want the last run's %d commands in %s", local.calls, len(wantCmds), landDir)
		}
		for i, c := range local.calls {
			if c.dir != landDir || c.cmd != wantCmds[i] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, landDir, wantCmds[i])
			}
		}
		if got := eventLines(t, e.led, id, "gate-host"); len(got) != 1 || got[0] != "tests ran on b (a: unreachable)" {
			t.Fatalf("gate-host events = %q, want [tests ran on b (a: unreachable)]", got)
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})

	t.Run("all unreachable", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		e.herdr.onRun = e.workerReports("did it")
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New("host unreachable: ssh failed"), Unreachable: true}}
		}
		local.answer = passingLocal

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(remote.calls) != 6 {
			t.Fatalf("remote calls = %d, want both machines for each command", len(remote.calls))
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		if len(local.calls) != 6 {
			t.Fatalf("local calls = %d, want the gate fallback and the last run, three commands each", len(local.calls))
		}
		for i, c := range local.calls {
			wantDir := worktree
			if i >= 3 {
				wantDir = landDir
			}
			if c.dir != wantDir || c.cmd != wantCmds[i%3] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, wantDir, wantCmds[i%3])
			}
		}
		if got := eventLines(t, e.led, id, "gate-host"); len(got) != 1 || got[0] != "tests ran on this computer (a: unreachable, b: unreachable)" {
			t.Fatalf("gate-host events = %q, want the local fallback line", got)
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})
}

func TestRemoteGateFaultRunsLocal(t *testing.T) {
	t.Run("busy lock", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		e.herdr.onRun = e.workerReports("did it")
		remote.answer = func(remotetest.Input, int) remotetest.Result {
			return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New("no result line: exit status 9: lock busy")}}
		}
		local.answer = passingLocal

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(remote.calls) != 3 {
			t.Fatalf("remote calls = %d, want one per command", len(remote.calls))
		}
		for _, c := range remote.calls {
			if c.in.Host != "a" {
				t.Errorf("remote call to %q, want never the second machine b", c.in.Host)
			}
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		if len(local.calls) != 6 {
			t.Fatalf("local calls = %d, want the gate fallback and the last run, three commands each", len(local.calls))
		}
		for i, c := range local.calls {
			wantDir := worktree
			if i >= 3 {
				wantDir = landDir
			}
			if c.dir != wantDir || c.cmd != wantCmds[i%3] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, wantDir, wantCmds[i%3])
			}
		}
		want := "tests ran on this computer (a: no result line: exit status 9: lock busy)"
		if got := eventLines(t, e.led, id, "gate-host"); len(got) != 1 || got[0] != want {
			t.Fatalf("gate-host events = %q, want [%s]", got, want)
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})

	t.Run("different places", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a")
		e.herdr.onRun = e.workerReports("did it")
		longReason := "no result line: exit status 9: lock busy " + strings.Repeat("x", 300)
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Command == "extra-cmd" {
				return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New(longReason)}}
			}
			return passingRemote(in)
		}
		local.answer = passingLocal

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		want := cutLine("tests ran on a; tests ran on this computer (a: "+longReason+")", maxGateLine)
		got := eventLines(t, e.led, id, "gate-host")
		if len(got) != 1 || got[0] != want {
			t.Fatalf("gate-host events = %q, want [%s]", got, want)
		}
		if len([]rune(got[0])) != maxGateLine || !strings.HasSuffix(got[0], "...") {
			t.Errorf("gate-host line length = %d, end = %q; want cut at %d with ...", len([]rune(got[0])), got[0][len(got[0])-3:], maxGateLine)
		}
		if strings.Count(got[0], "tests ran on a") != 1 {
			t.Errorf("gate-host line = %q, want the repeated command text once", got[0])
		}
		if len(local.calls) != 4 {
			t.Fatalf("local calls = %d, want the extra fallback and the last run's three commands", len(local.calls))
		}
		landDir := filepath.Join(e.project.WorktreesDir, "T-1") + ".land"
		for i, c := range local.calls[1:] {
			if c.dir != landDir {
				t.Errorf("last-run local call %d dir = %q, want %q", i, c.dir, landDir)
			}
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})
}

// checkContextStop asserts the round stopped by an ended context without a
// fix run, a gate-host line or an outside cause.
func checkContextStop(t *testing.T, e env, id string) {
	t.Helper()
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeUnset)
	if got := eventLines(t, e.led, id, "gate-host"); len(got) != 0 {
		t.Errorf("gate-host events = %q, want none for an ended context", got)
	}
	if len(e.herdr.prompts) != 0 {
		t.Errorf("fix prompts = %d, want no fix round after an ended context", len(e.herdr.prompts))
	}
}

func TestRemoteGateContextEnded(t *testing.T) {
	for _, tc := range []struct {
		name    string
		outcome remotetest.Outcome
	}{
		{"passed", remotetest.Passed{}},
		{"command failed", remotetest.CommandFailed{ExitCode: 1}},
		{"timed out", remotetest.CommandFailed{TimedOut: true}},
		{"unreachable", remotetest.MachineFailed{Reason: errors.New("host unreachable"), Unreachable: true}},
		{"machine fault", remotetest.MachineFailed{Reason: errors.New("no result line: exit status 9: lock busy")}},
	} {
		t.Run("during remote run "+tc.name, func(t *testing.T) {
			e, remote, local := remoteGateEnv(t, "a", "b")
			e.herdr.onRun = e.workerReports("did it")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			remote.answer = func(remotetest.Input, int) remotetest.Result {
				cancel()
				return remotetest.Result{Output: []byte("out\n"), Outcome: tc.outcome}
			}

			id, err := Run(ctx, e.deps, e.repo, e.project, gateAllRequest())
			if err == nil || !errors.Is(err, context.Canceled) {
				t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
			}
			if len(remote.calls) != 1 || remote.calls[0].in.Host != "a" {
				t.Fatalf("remote calls = %d, hosts = %v; want only the first machine a", len(remote.calls), remote.calls)
			}
			if len(local.calls) != 0 {
				t.Fatalf("local calls = %v, want none after an ended context", local.calls)
			}
			checkContextStop(t, e, id)
		})
	}

	t.Run("during extra command", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		e.herdr.onRun = e.workerReports("did it")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Command == "extra-cmd" {
				cancel()
				return remotetest.Result{Outcome: remotetest.Passed{}}
			}
			return passingRemote(in)
		}

		id, err := Run(ctx, e.deps, e.repo, e.project, gateAllRequest())
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
		}
		if len(remote.calls) != 2 || remote.calls[0].in.Host != "a" || remote.calls[1].in.Host != "a" {
			t.Fatalf("remote calls = %+v, want main and extra on a only", remote.calls)
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want none after an ended context", local.calls)
		}
		checkContextStop(t, e, id)
	})

	t.Run("during required command", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a", "b")
		e.herdr.onRun = e.workerReports("did it")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Command == requiredCmdFor("TestA") {
				cancel()
				return remotetest.Result{Outcome: remotetest.Passed{}}
			}
			return passingRemote(in)
		}

		id, err := Run(ctx, e.deps, e.repo, e.project, gateAllRequest())
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
		}
		if len(remote.calls) != 3 {
			t.Fatalf("remote calls = %d, want main, extra and required only", len(remote.calls))
		}
		for i, want := range []string{"true", "extra-cmd", requiredCmdFor("TestA")} {
			if remote.calls[i].in.Host != "a" || remote.calls[i].in.Command != want {
				t.Errorf("remote call %d = %+v, want a and %q", i, remote.calls[i].in, want)
			}
		}
		if len(local.calls) != 0 {
			t.Fatalf("local calls = %v, want none after an ended context", local.calls)
		}
		checkContextStop(t, e, id)
	})

	t.Run("during local run after fallback", func(t *testing.T) {
		e, remote, local := remoteGateEnv(t, "a")
		e.herdr.onRun = e.workerReports("did it")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		remote.answer = func(remotetest.Input, int) remotetest.Result {
			return remotetest.Result{Outcome: remotetest.MachineFailed{Reason: errors.New("no result line: exit status 9: lock busy")}}
		}
		local.answer = func(context.Context, string, string) (string, error) {
			cancel()
			return "ok", nil
		}

		id, err := Run(ctx, e.deps, e.repo, e.project, gateAllRequest())
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
		}
		if len(remote.calls) != 1 || remote.calls[0].in.Host != "a" {
			t.Fatalf("remote calls = %+v, want only the first command on a", remote.calls)
		}
		if len(local.calls) != 1 || local.calls[0].cmd != "true" {
			t.Fatalf("local calls = %+v, want only the fallback run of the main command", local.calls)
		}
		checkContextStop(t, e, id)
	})
}

func TestRemoteGateNotAtLand(t *testing.T) {
	e, remote, local := remoteGateEnv(t, "a")
	movedBase(&e)
	e.herdr.onRun = e.workerReports("did it")
	remote.answer = func(in remotetest.Input, _ int) remotetest.Result { return passingRemote(in) }
	local.answer = passingLocal

	id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	worktree := filepath.Join(e.project.WorktreesDir, "T-1")
	landDir := worktree + ".land"
	wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
	if len(remote.calls) != len(wantCmds) {
		t.Fatalf("remote calls = %d, want the three gate commands", len(remote.calls))
	}
	for i, c := range remote.calls {
		if c.in.Host != "a" || c.in.Dir != worktree || c.in.Command != wantCmds[i] {
			t.Errorf("remote call %d = host %q dir %q command %q, want a, %q, %q", i, c.in.Host, c.in.Dir, c.in.Command, worktree, wantCmds[i])
		}
	}
	if len(local.calls) != len(wantCmds) {
		t.Fatalf("local calls = %d, want the three land commands", len(local.calls))
	}
	for i, c := range local.calls {
		if c.dir != landDir || c.cmd != wantCmds[i] {
			t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, landDir, wantCmds[i])
		}
	}
	if got := eventLines(t, e.led, id, "gate-host"); len(got) != 1 || got[0] != "tests ran on a" {
		t.Fatalf("gate-host events = %q, want only the gate round on a", got)
	}
}

func TestRemoteGateReadsPerRound(t *testing.T) {
	t.Run("changed between rounds", func(t *testing.T) {
		e := newEnv(t)
		e.project.RequiredTests = requiredProject()
		remote := &fakeRemote{}
		local := &fakeLocal{answer: passingLocal}
		hosts := []string{"a"}
		reads := 0
		e.deps.TestRunner = local.run
		e.deps.RunRemote = remote.run
		e.deps.TestHosts = func() ([]string, error) {
			reads++
			return hosts, nil
		}
		e.herdr.onRun = e.workerReports("did it")
		e.herdr.onPrompt = func(text string) {
			hosts = []string{"b"}
			e.workerReportsAgain("fixed it")(text)
		}
		remote.answer = func(in remotetest.Input, _ int) remotetest.Result {
			if in.Host == "a" {
				return remotetest.Result{Output: []byte("FAIL\n"), Outcome: remotetest.CommandFailed{ExitCode: 1}}
			}
			return passingRemote(in)
		}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if reads != 3 {
			t.Errorf("tests.host reads = %d, want one per gate round plus the read at the landing", reads)
		}
		hostA := 0
		for _, c := range remote.calls {
			if c.in.Host == "a" {
				hostA++
			}
		}
		if hostA != 1 {
			t.Errorf("remote calls on a = %d, want the first round only", hostA)
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		landDir := filepath.Join(e.project.WorktreesDir, "T-1") + ".land"
		if len(local.calls) != len(wantCmds) {
			t.Fatalf("local calls = %v, want the last run's %d commands", local.calls, len(wantCmds))
		}
		for i, c := range local.calls {
			if c.dir != landDir || c.cmd != wantCmds[i] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, landDir, wantCmds[i])
			}
		}
		want := []string{"tests ran on a", "tests ran on b"}
		if got := eventLines(t, e.led, id, "gate-host"); !slices.Equal(got, want) {
			t.Fatalf("gate-host events = %q, want %q", got, want)
		}
		tests := eventLines(t, e.led, id, "test")
		if len(tests) != 3 || !isTestFailLine(tests[0]) || tests[1] != "pass: true" ||
			tests[2] != "land: last run on this computer at main sha-1; the tests passed on the merge" {
			t.Fatalf("test events = %q, want the red first round, the pass and the last run", tests)
		}
	})

	t.Run("failed read runs locally", func(t *testing.T) {
		e := newEnv(t)
		e.project.RequiredTests = requiredProject()
		remote := &fakeRemote{}
		local := &fakeLocal{answer: passingLocal}
		e.deps.TestRunner = local.run
		e.deps.RunRemote = remote.run
		e.deps.TestHosts = func() ([]string, error) {
			return nil, errors.New("read tests.host: disk error")
		}
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(remote.calls) != 0 {
			t.Fatalf("remote calls = %v, want none when the read failed", remote.calls)
		}
		wantCmds := []string{"true", "extra-cmd", requiredCmdFor("TestA")}
		worktree := filepath.Join(e.project.WorktreesDir, "T-1")
		landDir := worktree + ".land"
		if len(local.calls) != 6 {
			t.Fatalf("local calls = %d, want the gate and the last run on this computer, three commands each", len(local.calls))
		}
		for i, c := range local.calls {
			wantDir := worktree
			if i >= 3 {
				wantDir = landDir
			}
			if c.dir != wantDir || c.cmd != wantCmds[i%3] {
				t.Errorf("local call %d = dir %q command %q, want %q, %q", i, c.dir, c.cmd, wantDir, wantCmds[i%3])
			}
		}
		if got := eventLines(t, e.led, id, "gate-host"); len(got) != 0 {
			t.Fatalf("gate-host events = %q, want none when the read failed", got)
		}
		wantTests := []string{"pass: true", "land: last run on this computer at main sha-1; the tests passed on the merge"}
		if got := eventLines(t, e.led, id, "test"); !slices.Equal(got, wantTests) {
			t.Fatalf("test events = %q, want %q", got, wantTests)
		}
	})
}

func TestRemoteGateOff(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hosts func() ([]string, error)
	}{
		{"no reader", nil},
		{"empty list", func() ([]string, error) { return nil, nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project.RequiredTests = requiredProject()
			remote := &fakeRemote{}
			local := &fakeLocal{answer: passingLocal}
			e.deps.TestRunner = local.run
			e.deps.RunRemote = remote.run
			e.deps.TestHosts = tc.hosts
			e.herdr.onRun = e.workerReports("did it")

			id, err := Run(context.Background(), e.deps, e.repo, e.project, gateAllRequest())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if len(remote.calls) != 0 {
				t.Fatalf("remote calls = %v, want none with the setting off", remote.calls)
			}
			if len(local.calls) != 3 {
				t.Fatalf("local calls = %d, want the task's own runner for all three commands", len(local.calls))
			}
			if got := eventLines(t, e.led, id, "gate-host"); len(got) != 0 {
				t.Fatalf("gate-host events = %q, want none with the setting off", got)
			}
			if got := eventLines(t, e.led, id, "test"); len(got) != 1 || got[0] != "pass: true" {
				t.Fatalf("test events = %q, want [pass: true]", got)
			}
		})
	}
}
