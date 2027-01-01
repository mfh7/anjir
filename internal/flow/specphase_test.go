package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/flow/internal/plan"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// goroutineDump logs every goroutine's stack so a flake shows where it sat.
func goroutineDump(t *testing.T) {
	t.Helper()
	var buf [1 << 20]byte
	n := runtime.Stack(buf[:], true)
	if n == 0 {
		return
	}
	t.Log(string(buf[:n]))
}

// specFixture is a task with a worktree, ready for the spec phase: the fakes of
// newEnv, a task row, and a specState whose fail is the task's single
// finalizer, as part c will pass it.
type specFixture struct {
	e        env
	st       specState
	dir      string
	launches int
}

func newSpecFixture(t *testing.T) *specFixture {
	t.Helper()
	e := newEnv(t)
	dir := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	id, err := e.led.NewTask("Spec work", "spec", "t/1-spec-work")
	if err != nil {
		t.Fatal(err)
	}
	st := specState{
		id:     id,
		repo:   e.repo,
		base:   "main",
		branch: "t/1-spec-work",
		dir:    dir,
		req:    Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Spec work", Prompt: "build it", Harness: "fake"},
		p:      e.project,
		runs:   newRunBook(e.led),
		note:   func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
	}
	st.fail = func(ctx context.Context, reason string, cause error) error {
		return e.deps.finalize(ctx, e.repo, id, st.runs, dir, "", reason, runReasonOf(reason, cause), cause)
	}
	return &specFixture{e: e, st: st, dir: dir}
}

// agents makes the fake agents of the phase: launch 1 is the spec-writer and
// launch 2 the plan-writer. files says what each writes (an absent launch
// writes nothing); reports says whether each files its report (absent: silent).
func (f *specFixture) agents(t *testing.T, files map[int]string, reports map[int]bool) {
	t.Helper()
	f.e.herdr.onRun = func(dir string, argv []string) {
		f.launches++
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		name := specFileName
		if f.launches == 2 {
			name = planFileName
		}
		if text, ok := files[f.launches]; ok {
			pdir := filepath.Join(dir, planDir)
			if err := os.MkdirAll(pdir, 0o755); err != nil {
				t.Errorf("create %s: %v", planDir, err)
			}
			if err := os.WriteFile(filepath.Join(pdir, name), []byte(text), 0o644); err != nil {
				t.Errorf("write %s: %v", name, err)
			}
		}
		if reports[f.launches] {
			_ = report.Write(f.e.reportDir, m[1], "", "done")
		}
	}
}

// wantStopped asserts the phase stopped the task through the finalizer: the
// status is stopped, the worktree is kept, and the escalate line names reason.
func (f *specFixture) wantStopped(t *testing.T, reason string) {
	t.Helper()
	wantStatus(t, f.e.led, f.st.id, "stopped")
	if len(f.e.git.removed) != 0 {
		t.Fatalf("worktree removed on a failed phase: %v", f.e.git.removed)
	}
	esc := eventLines(t, f.e.led, f.st.id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], reason) {
		t.Fatalf("escalate events = %v, want one naming %q", esc, reason)
	}
}

// wantPanesClosed asserts every pane the phase opened was closed.
func (f *specFixture) wantPanesClosed(t *testing.T) {
	t.Helper()
	if len(f.e.herdr.closed) != f.e.herdr.panes {
		t.Fatalf("closed panes = %v, want all %d opened panes", f.e.herdr.closed, f.e.herdr.panes)
	}
}

// twoTickets is a valid plan whose file order is beta, alpha and whose order is
// alpha, beta: alpha blocks beta.
const twoTickets = `[[ticket]]
id = "beta"
title = "B"
prompt = "do b"

[[ticket]]
id = "alpha"
title = "A"
prompt = "do a"
blocks = ["beta"]
`

// ticketsTOML builds a plan of n independent tickets.
func ticketsTOML(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "[[ticket]]\nid = \"t%d\"\ntitle = \"T%d\"\nprompt = \"do %d\"\n\n", i, i, i)
	}
	return b.String()
}

func TestSpecPhaseProducesSpecAndPlan(t *testing.T) {
	f := newSpecFixture(t)
	spec := "# Spec\n\nmake it work\n"
	f.agents(t, map[int]string{1: spec, 2: twoTickets}, map[int]bool{1: true, 2: true})

	res, err := f.e.deps.specPhase(context.Background(), f.st)
	if err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	if res.Spec != spec {
		t.Fatalf("Spec = %q, want %q", res.Spec, spec)
	}
	if len(res.Plan.Tickets) != 2 {
		t.Fatalf("Plan has %d tickets, want 2", len(res.Plan.Tickets))
	}
	inbox := filepath.Join(f.e.reportDir, f.st.id)
	if res.PlanPath != filepath.Join(inbox, planFileName) {
		t.Fatalf("PlanPath = %q, want the inbox copy", res.PlanPath)
	}
	for name, want := range map[string]string{specFileName: spec, planFileName: twoTickets} {
		file := filepath.Join(inbox, name)
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read the inbox copy of %s: %v", name, err)
		}
		if string(data) != want {
			t.Fatalf("inbox %s = %q, want %q", name, data, want)
		}
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); !testenv.HasPerm(info, 0o600) {
			t.Fatalf("inbox %s mode = %o, want 600", name, got)
		}
	}

	// Two panes, one per agent, both closed; two runs with the phase's roles.
	if f.e.herdr.panes != 2 {
		t.Fatalf("panes = %d, want 2", f.e.herdr.panes)
	}
	f.wantPanesClosed(t)
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Role != "spec-writer" || runs[1].Role != "plan-writer" {
		t.Fatalf("runs = %+v, want spec-writer then plan-writer", runs)
	}
	for _, run := range runs {
		if run.Status != "done" || !run.EndedAt.Valid {
			t.Fatalf("run %d = %+v, want done and ended", run.ID, run)
		}
	}
	if got := eventLines(t, f.e.led, f.st.id, "report"); len(got) != 2 {
		t.Fatalf("report events = %v, want two", got)
	}
	dispatch := eventLines(t, f.e.led, f.st.id, "dispatch")
	if len(dispatch) != 1 || dispatch[0] != "plan: 2 tickets: alpha, beta" {
		t.Fatalf("dispatch events = %v, want the plan in order", dispatch)
	}

	// Nothing is landed or committed, and the worktree and branch are gone.
	if len(f.e.git.landed) != 0 || f.e.git.commits != 0 {
		t.Fatalf("landed = %v, commits = %d; want none", f.e.git.landed, f.e.git.commits)
	}
	if len(f.e.git.removed) != 1 || f.e.git.removed[0] != f.dir {
		t.Fatalf("removed = %v, want [%s]", f.e.git.removed, f.dir)
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Fatalf("worktree still present at %s: %v", f.dir, err)
	}
}

func TestSpecPhaseRefusesBadSpec(t *testing.T) {
	cases := []struct {
		name string
		spec *string
		want string
	}{
		{"missing", nil, "the file does not exist"},
		{"empty", ptr(""), "it is empty"},
		{"over 64 KiB", ptr(strings.Repeat("a", maxSpecBytes+1)), "the limit is 65536"},
		{"NUL", ptr("spec\x00"), "NUL"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSpecFixture(t)
			files := map[int]string{}
			if c.spec != nil {
				files[1] = *c.spec
			}
			f.agents(t, files, map[int]bool{1: true})
			_, err := f.e.deps.specPhase(context.Background(), f.st)
			if err == nil || !strings.Contains(err.Error(), "spec phase: spec.md is missing or invalid: ") || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("specPhase error = %v, want the spec.md refusal %q", err, c.want)
			}
			if f.launches != 1 {
				t.Fatalf("launches = %d, want only the spec-writer", f.launches)
			}
			f.wantStopped(t, "spec.md is missing or invalid")
			f.wantPanesClosed(t)
		})
	}
}

func TestSpecPhaseRefusesBadPlan(t *testing.T) {
	cycle := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "B"
prompt = "do b"
blocks = ["a"]
`
	cases := []struct {
		name string
		plan *string
		want string
	}{
		{"missing", nil, "tickets.toml is missing or invalid"},
		{"cycle", ptr(cycle), "invalid tickets.toml"},
		{"13 tickets", ptr(ticketsTOML(13)), "invalid tickets.toml"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSpecFixture(t)
			files := map[int]string{1: "# Spec\n"}
			if c.plan != nil {
				files[2] = *c.plan
			}
			f.agents(t, files, map[int]bool{1: true, 2: true})
			_, err := f.e.deps.specPhase(context.Background(), f.st)
			if err == nil || !strings.Contains(err.Error(), "plan phase: "+c.want) {
				t.Fatalf("specPhase error = %v, want the plan refusal %q", err, c.want)
			}
			f.wantStopped(t, "plan phase")
			f.wantPanesClosed(t)
		})
	}
}

func TestSpecPhaseStopsOnChangesOutsidePlanDir(t *testing.T) {
	cases := []struct {
		name    string
		dirty   func(n int) []string
		launch  int
		listed  []string
		notList string
	}{
		{
			name: "after the spec run",
			dirty: func(n int) []string {
				if n == 1 {
					return []string{planDir + "/spec.md", "stray.txt", "a.txt", "b.txt", "c.txt", "d.txt", "e.txt"}
				}
				return nil
			},
			launch:  1,
			listed:  []string{"stray.txt", "a.txt", "b.txt", "c.txt", "d.txt"},
			notList: "e.txt",
		},
		{
			name: "after the plan run",
			dirty: func(n int) []string {
				if n == 2 {
					return []string{"notes.md"}
				}
				return nil
			},
			launch: 2,
			listed: []string{"notes.md"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSpecFixture(t)
			f.e.git.dirtyFiles = c.dirty
			f.agents(t, map[int]string{1: "# Spec\n", 2: twoTickets}, map[int]bool{1: true, 2: true})
			_, err := f.e.deps.specPhase(context.Background(), f.st)
			if err == nil || !strings.Contains(err.Error(), "spec phase changed files outside .anjir-plan/: ") {
				t.Fatalf("specPhase error = %v, want the outside-change refusal", err)
			}
			for _, want := range c.listed {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q does not name %q", err, want)
				}
			}
			if c.notList != "" && strings.Contains(err.Error(), c.notList) {
				t.Fatalf("error %q names %q beyond the first five", err, c.notList)
			}
			if f.launches != c.launch {
				t.Fatalf("launches = %d, want %d", f.launches, c.launch)
			}
			f.wantStopped(t, "changed files outside .anjir-plan/")
			f.wantPanesClosed(t)
		})
	}
}

func TestSpecPhaseTicketScopeMayOnlyNarrowTheRequest(t *testing.T) {
	inside := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
scope = ["internal/flow/specphase.go"]

[[ticket]]
id = "b"
title = "B"
prompt = "do b"
`
	outside := `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
scope = ["internal"]
`
	t.Run("narrower passes", func(t *testing.T) {
		f := newSpecFixture(t)
		f.st.req.Scope = []string{"internal/flow"}
		f.agents(t, map[int]string{1: "# Spec\n", 2: inside}, map[int]bool{1: true, 2: true})
		res, err := f.e.deps.specPhase(context.Background(), f.st)
		if err != nil {
			t.Fatalf("specPhase: %v", err)
		}
		if len(res.Plan.Tickets) != 2 {
			t.Fatalf("Plan has %d tickets, want 2", len(res.Plan.Tickets))
		}
	})
	t.Run("wider stops", func(t *testing.T) {
		f := newSpecFixture(t)
		f.st.req.Scope = []string{"internal/flow"}
		f.agents(t, map[int]string{1: "# Spec\n", 2: outside}, map[int]bool{1: true, 2: true})
		_, err := f.e.deps.specPhase(context.Background(), f.st)
		want := "plan phase: ticket a scope internal is outside the request scope"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("specPhase error = %v, want %q", err, want)
		}
		f.wantStopped(t, want)
		f.wantPanesClosed(t)
	})
}

func TestSpecPhaseStallGuardAppliesToBothAgents(t *testing.T) {
	cases := []struct {
		name  string
		files map[int]string
		done  map[int]bool
	}{
		{"spec wait", nil, nil},
		{"plan wait", map[int]string{1: "# Spec\n"}, map[int]bool{1: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSpecFixture(t)
			clk := &fakeClock{now: time.Now()}
			f.e.deps.Now = clk.Now
			f.e.deps.StallAfter = 20 * time.Millisecond
			// A broken guard must fail as a timeout, not hang the suite. The
			// worker timeout is a real-time deadline, while the stall needs
			// about 20 real guard ticks.
			f.e.deps.WorkerTimeout = 30 * time.Second
			var activity atomic.Int64
			f.e.deps.Activity = func(string, string) (time.Time, error) {
				activity.Add(1)
				clk.now = clk.now.Add(time.Millisecond)
				return time.Time{}, nil
			}
			f.agents(t, c.files, c.done)
			_, err := f.e.deps.specPhase(context.Background(), f.st)
			if err == nil || !strings.Contains(err.Error(), "stalled: no activity") {
				t.Logf("specPhase error = %v, Activity calls = %d", err, activity.Load())
				goroutineDump(t)
				t.Fatalf("specPhase error = %v, want the stall", err)
			}
			if len(f.e.herdr.interrupts) != 1 {
				t.Fatalf("interrupts = %v, want exactly one", f.e.herdr.interrupts)
			}
			f.wantStopped(t, "stalled")
			f.wantPanesClosed(t)
		})
	}
}

func TestSpecPhaseWorkerTimeoutAppliesToBothAgents(t *testing.T) {
	cases := []struct {
		name  string
		files map[int]string
		done  map[int]bool
	}{
		{"spec wait", nil, nil},
		{"plan wait", map[int]string{1: "# Spec\n"}, map[int]bool{1: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSpecFixture(t)
			f.e.deps.WorkerTimeout = 20 * time.Millisecond
			f.agents(t, c.files, c.done)
			_, err := f.e.deps.specPhase(context.Background(), f.st)
			if err == nil || !strings.Contains(err.Error(), "worker timeout") {
				t.Fatalf("specPhase error = %v, want the worker timeout", err)
			}
			f.wantStopped(t, "worker timeout")
			f.wantPanesClosed(t)
		})
	}
}

func TestSpecPhasePrompts(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-3")
	scope := []string{"internal/flow"}
	sp := specPrompt("spec-writer", "You are Spec Writer.", textRule, "build the thing", a, scope)
	pp := planPrompt("plan-writer", "You are Plan Writer.", textRule, "build the thing", a, scope)
	for name, p := range map[string]string{"specPrompt": sp, "planPrompt": pp} {
		for _, want := range []string{
			worktreeRule(a.dir),
			"build the thing",
			"do not push; do not merge",
			shellQuote("/bin/anjir2") + " report T-3",
			"internal/flow",
			"change nothing else in this worktree",
		} {
			if !strings.Contains(p, want) {
				t.Errorf("%s lacks %q: %q", name, want, p)
			}
		}
	}
	for _, want := range []string{"You are Spec Writer.", specPromptPath, "no questions to the user", "acceptance check"} {
		if !strings.Contains(sp, want) {
			t.Errorf("specPrompt lacks %q", want)
		}
	}
	for _, want := range []string{"You are Plan Writer.", planPromptPath, specPromptPath, plan.Format, "at most 12 tickets", "256 KiB"} {
		if !strings.Contains(pp, want) {
			t.Errorf("planPrompt lacks %q", want)
		}
	}
}

// ptr returns a pointer to s, for a table of file contents.
func ptr(s string) *string { return &s }

// A second report the spec-writer filed must not answer the plan-writer's
// wait: both agents file under the empty worker role, so the phase drains the
// inbox before the plan launch. Without the drain the leftover report is
// consumed at once and the phase fails on the missing tickets.toml.
func TestSpecPhaseDrainsTheSpecReportBeforeThePlanWait(t *testing.T) {
	f := newSpecFixture(t)
	f.e.deps.WorkerTimeout = 50 * time.Millisecond
	f.e.herdr.onRun = func(dir string, argv []string) {
		f.launches++
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil || f.launches != 1 {
			return // the plan-writer stays silent
		}
		pdir := filepath.Join(dir, planDir)
		if err := os.MkdirAll(pdir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pdir, specFileName), []byte("# Spec\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = report.Write(f.e.reportDir, m[1], "", "first")
		_ = report.Write(f.e.reportDir, m[1], "", "second")
	}
	_, err := f.e.deps.specPhase(context.Background(), f.st)
	if err == nil || !strings.Contains(err.Error(), "worker timeout") {
		t.Fatalf("specPhase error = %v, want the plan wait to time out, not a leftover report", err)
	}
	if strings.Contains(err.Error(), "tickets.toml") {
		t.Fatalf("specPhase error = %v: a leftover spec report answered the plan wait", err)
	}
	f.wantStopped(t, "worker timeout")
}

// KeepPanes leaves the phase's panes open on a failure too, as it does for
// every other stopped task.
func TestSpecPhaseKeepsPanesOnFailureWithKeepPanes(t *testing.T) {
	f := newSpecFixture(t)
	f.e.deps.KeepPanes = true
	f.agents(t, nil, map[int]bool{1: true})
	_, err := f.e.deps.specPhase(context.Background(), f.st)
	if err == nil || !strings.Contains(err.Error(), "spec.md is missing or invalid") {
		t.Fatalf("specPhase error = %v, want the spec.md refusal", err)
	}
	if len(f.e.herdr.closed) != 0 {
		t.Fatalf("closed panes = %v, want none with KeepPanes", f.e.herdr.closed)
	}
	f.wantStopped(t, "spec.md is missing or invalid")
}

// A cancelled parent must not leave the phase's agents alive: the close runs
// on a context that is not cancelled, so the panes are really closed.
func TestSpecPhaseClosesPanesAfterACancelledParent(t *testing.T) {
	f := newSpecFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := f.e.deps.specPhase(ctx, f.st)
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Fatalf("specPhase error = %v, want the cancellation", err)
	}
	if strings.Contains(err.Error(), "closing the phase panes failed") {
		t.Fatalf("specPhase error = %v: the close ran on the cancelled parent", err)
	}
	if len(f.e.herdr.closed) != 1 || f.e.herdr.closed[0] != "pane-1" {
		t.Fatalf("closed panes = %v, want [pane-1]", f.e.herdr.closed)
	}
}

// A close failure is part of the failure: it is named in the reason and joined
// into the cause, never dropped.
func TestSpecPhaseReportsACloseFailure(t *testing.T) {
	f := newSpecFixture(t)
	f.e.herdr.closeErr = errors.New("pane is gone")
	f.agents(t, nil, map[int]bool{1: true})
	_, err := f.e.deps.specPhase(context.Background(), f.st)
	if err == nil || !strings.Contains(err.Error(), "closing the phase panes failed") || !strings.Contains(err.Error(), "pane is gone") {
		t.Fatalf("specPhase error = %v, want the close failure", err)
	}
	f.wantStopped(t, "closing the phase panes failed")
}

// TestSpecPhaseUsesSpecLane: with a SpecLane the two agents run on it: the
// launch command carries its model and effort, and both runs record its
// harness and model.
func TestSpecPhaseUsesSpecLane(t *testing.T) {
	f := newSpecFixture(t)
	f.e.deps.Harnesses["specfake"] = harness.Harness{
		Name:       "specfake",
		Cmd:        "spec-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
	f.st.req.SpecLane = Lane{Harness: "specfake", Model: "spec-model", Effort: "low"}
	f.agents(t, map[int]string{1: "# Spec\n", 2: twoTickets}, map[int]bool{1: true, 2: true})
	var commands []string
	inner := f.e.herdr.onRun
	f.e.herdr.onRun = func(dir string, argv []string) {
		commands = append(commands, strings.Join(argv, " "))
		inner(dir, argv)
	}

	if _, err := f.e.deps.specPhase(context.Background(), f.st); err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	if len(commands) != 2 {
		t.Fatalf("launches = %d, want 2", len(commands))
	}
	for i, cmd := range commands {
		if !strings.Contains(cmd, "--model spec-model") || !strings.Contains(cmd, "--effort low") {
			t.Errorf("launch %d = %q, want the spec lane's model and effort", i+1, cmd)
		}
	}
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want two", runs)
	}
	for _, run := range runs {
		if run.Harness != "specfake" || run.Model != "spec-model" {
			t.Errorf("run %s = %s/%s, want specfake/spec-model", run.Role, run.Harness, run.Model)
		}
	}
}

// TestSpecPhaseUsesRequestLaneWithoutSpecLane: without a SpecLane the agents
// keep the request's own lane, as before.
func TestSpecPhaseUsesRequestLaneWithoutSpecLane(t *testing.T) {
	f := newSpecFixture(t)
	f.agents(t, map[int]string{1: "# Spec\n", 2: twoTickets}, map[int]bool{1: true, 2: true})
	if _, err := f.e.deps.specPhase(context.Background(), f.st); err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want two", runs)
	}
	for _, run := range runs {
		if run.Harness != f.st.req.Harness || run.Model != f.st.req.Model {
			t.Errorf("run %s = %s/%s, want the request lane %s/%s", run.Role, run.Harness, run.Model, f.st.req.Harness, f.st.req.Model)
		}
		if run.Actor.String != "" {
			t.Errorf("run %s actor = %q, want none", run.Role, run.Actor.String)
		}
	}
}

// The spec lane's actor belongs to both phases, which run on that one lane.
func TestSpecPhaseRecordsSpecActor(t *testing.T) {
	f := newSpecFixture(t)
	f.e.deps.Harnesses["specfake"] = harness.Harness{Name: "specfake", Cmd: "spec-agent", ModelArgs: []string{"--model", "{model}"}, PromptArgs: []string{"--prompt", "{prompt}"}}
	f.st.req.SpecLane = Lane{Harness: "specfake", Model: "spec-model"}
	f.st.req.SpecActor = "Sule"
	f.agents(t, map[int]string{1: "# Spec\n", 2: twoTickets}, map[int]bool{1: true, 2: true})
	if _, err := f.e.deps.specPhase(context.Background(), f.st); err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v, want two", runs)
	}
	for _, run := range runs {
		if run.Model != "spec-model" || run.Actor.String != "Sule" {
			t.Errorf("run %s = %s, actor %q; want spec-model, Sule", run.Role, run.Model, run.Actor.String)
		}
	}
}

// TestSpecPhaseRecordsInheritedConfigDir (WATCHHOME, D-2807 and D-2809): the
// spec and plan agents of a seat settings.go keeps a claude-home from resolve
// to the process's CLAUDE_CONFIG_DIR, get it injected into the pane command,
// and record the same value beside their runs - so the watchdog gate reads what
// the pane really ran with, whatever its shell carries.
func TestSpecPhaseRecordsInheritedConfigDir(t *testing.T) {
	f := newSpecFixture(t)
	f.e.deps.Harnesses["claude"] = harness.Harness{
		Name:       "claude",
		Cmd:        "fake-claude",
		ModelArgs:  []string{"--model", "{model}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
	f.st.req.SpecLane = Lane{Harness: "claude", Model: "claude-opus-5-5"}
	t.Setenv("CLAUDE_CONFIG_DIR", "/inherited/spec home")
	f.agents(t, map[int]string{1: "# Spec\n", 2: twoTickets}, map[int]bool{1: true, 2: true})
	homes := map[string]bool{}
	f.e.herdr.waitFails = func(int) error {
		runs, err := f.e.led.RunningRuns()
		if err != nil {
			t.Errorf("RunningRuns: %v", err)
			return nil
		}
		for _, r := range runs {
			v, ok, err := f.e.led.Setting(ledger.RunClaudeHomeKey(r.ID))
			if err != nil {
				t.Errorf("Setting run home %d: %v", r.ID, err)
			} else if ok {
				homes[r.Role+"="+v] = true
			}
		}
		return nil
	}
	if _, err := f.e.deps.specPhase(context.Background(), f.st); err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	if len(homes) != 2 {
		t.Fatalf("homes = %v, want the inherited home on both agents", homes)
	}
	for k := range homes {
		if !strings.HasSuffix(k, "=/inherited/spec home") {
			t.Fatalf("recorded %q, want the inherited home", k)
		}
	}
	runs, err := f.e.led.Runs(f.st.id)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %v err %v, want two", runs, err)
	}
	for _, r := range runs {
		if _, ok, err := f.e.led.Setting(ledger.RunClaudeHomeKey(r.ID)); err != nil || ok {
			t.Errorf("run %d: the home key survived the phase: ok %v err %v", r.ID, ok, err)
		}
	}
	// Both launches carry the injected variable in their command (D-2809).
	if len(f.e.herdr.argvs) != 2 {
		t.Fatalf("launches = %d, want 2", len(f.e.herdr.argvs))
	}
	for i, argv := range f.e.herdr.argvs {
		if !strings.Contains(strings.Join(argv, " "), "CLAUDE_CONFIG_DIR=/inherited/spec home") {
			t.Fatalf("launch %d = %q, want the injected inherited home", i+1, argv)
		}
	}
}
