package loop_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// idleLedger is a settings store the observer and the executor share, with
// read and write failures the tests switch on.
type idleLedger struct {
	vals    map[string]string
	readErr map[string]error
}

func (s *idleLedger) Setting(key string) (string, bool, error) {
	if err := s.readErr[key]; err != nil {
		return "", false, err
	}
	v, ok := s.vals[key]
	return v, ok, nil
}

func (s *idleLedger) SetSetting(key, value string) error {
	s.vals[key] = value
	return nil
}

// idlePrompter records the texts typed into panes.
type idlePrompter struct{ typed []string }

func (p *idlePrompter) Prompt(_ context.Context, pane, text string) error {
	p.typed = append(p.typed, pane+": "+text)
	return nil
}

// idleRecorder is an EventRecorder that keeps nothing.
type idleRecorder struct{ lines []string }

func (r *idleRecorder) AddEvent(_, _, line string) error { r.lines = append(r.lines, line); return nil }
func (r *idleRecorder) LastEvent(string, string) (string, bool, error) {
	return "", false, nil
}
func (r *idleRecorder) EventLines(string, string) ([]string, error) { return nil, nil }
func (r *idleRecorder) Events(string) ([]ledger.Event, error)       { return nil, nil }

// idleEnv is the observer, the rules and the executor over one set of fakes:
// manager pane m1 and architect pane a1, both idle, no open task, a finished
// task already nudged (the 21:18 case). tick moves the clock 30 s, like the
// watchdog interval, runs the observer and the rules and applies the actions.
type idleEnv struct {
	f        *observerFixture
	set      *idleLedger
	prompter *idlePrompter
	exec     *loop.Executor
}

func newIdleEnv(t *testing.T) *idleEnv {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	now := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	f := newObserverFixture(t, now)
	set := &idleLedger{vals: map[string]string{"manager.pane": "m1", "architect.pane": "a1"}, readErr: map[string]error{}}
	f.manager.configured = true
	f.manager.pane = "m1"
	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	f.tasks.newest, f.tasks.nudged = "T-263", "T-263"
	f.obs.WithAllIdle(set, "architect.pane", "manager", "architect")
	p := &idlePrompter{}
	e := &idleEnv{f: f, set: set, prompter: p}
	e.exec = &loop.Executor{Prompter: p, Recorder: &idleRecorder{}, Settings: set, Seats: set}
	return e
}

// tick advances 30 s, observes, evaluates and executes; it returns the result.
func (e *idleEnv) tick(t *testing.T) loop.TickResult {
	t.Helper()
	e.f.clock.now = e.f.clock.now.Add(30 * time.Second)
	res := e.f.tick(t)
	if err := e.exec.Apply(context.Background(), watchdog.Evaluate(res.Input)); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	// The real task source reads manager.nudged-after from the same ledger.
	if v := e.set.vals["manager.nudged-after"]; v != "" {
		e.f.tasks.nudged = v
	}
	return res
}

func (e *idleEnv) ticks(t *testing.T, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		e.tick(t)
	}
}

// bgAt marks a seat as waiting for a background job at the current tick time.
func (e *idleEnv) bgAt(seat string, age time.Duration) {
	e.set.vals["seat."+seat+".background"] = e.f.clock.now.Add(30*time.Second - age).UTC().Format(time.RFC3339)
}

func (e *idleEnv) wantNudges(t *testing.T, n int) {
	t.Helper()
	if len(e.prompter.typed) != n {
		t.Fatalf("typed %d texts %q, want %d", len(e.prompter.typed), e.prompter.typed, n)
	}
}

// TestAllIdleNudgesOnSecondTickOnly: everything idle with no open task nudges on
// the second tick in a row, not the first, although the finished task was
// already nudged; the nudge text is the fixed one, typed into the manager pane.
func TestAllIdleNudgesOnSecondTickOnly(t *testing.T) {
	e := newIdleEnv(t)
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
	if want := "m1: " + watchdog.IdleNudgeText; e.prompter.typed[0] != want {
		t.Errorf("typed %q, want %q", e.prompter.typed[0], want)
	}
	if e.set.vals["manager.nudged-idle"] == "" {
		t.Error("manager.nudged-idle not stored")
	}
	e.ticks(t, 3)
	e.wantNudges(t, 1)
}

// TestAllIdleNeedsEverySeatIdle: a busy manager, architect or worker pane, or an
// architect that is blocked, gives no nudge.
func TestAllIdleNeedsEverySeatIdle(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(e *idleEnv)
	}{
		{"manager busy", func(e *idleEnv) { e.f.manager.state.Status = "working" }},
		{"architect busy", func(e *idleEnv) {
			e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
		}},
		{"architect blocked", func(e *idleEnv) {
			e.f.panes.states["a1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
		}},
		{"worker busy", func(e *idleEnv) {
			e.f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "w1", Started: e.f.clock.now}}
			e.f.panes.states["w1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newIdleEnv(t)
			tt.mutate(e)
			e.ticks(t, 4)
			e.wantNudges(t, 0)
		})
	}
}

// TestAllIdleWaitingForBackgroundIsNotIdle: a seat that waits for a background
// job is not idle; the same seat with an old time is idle.
func TestAllIdleWaitingForBackgroundIsNotIdle(t *testing.T) {
	for _, seat := range []string{"manager", "architect"} {
		t.Run(seat+" fresh", func(t *testing.T) {
			e := newIdleEnv(t)
			for i := 0; i < 4; i++ {
				e.bgAt(seat, 10*time.Second)
				e.tick(t)
			}
			e.wantNudges(t, 0)
		})
		t.Run(seat+" old", func(t *testing.T) {
			e := newIdleEnv(t)
			for i := 0; i < 2; i++ {
				e.bgAt(seat, 120*time.Second)
				e.tick(t)
			}
			e.wantNudges(t, 1)
		})
	}
}

// TestAllIdleNeedsNoOpenTask: an open task gives no all-idle nudge (the idle
// manager gets the no-recorded-reason nudge instead, once), and an open count
// that cannot be read gives none.
func TestAllIdleNeedsNoOpenTask(t *testing.T) {
	e := newIdleEnv(t)
	e.f.tasks.n = 1
	e.ticks(t, 4)
	e.wantNudges(t, 1)
	if want := "m1: " + watchdog.UnreasonedNudgeText; e.prompter.typed[0] != want {
		t.Errorf("typed %q, want the no-recorded-reason nudge", e.prompter.typed[0])
	}

	e = newIdleEnv(t)
	e.f.tasks.err = errors.New("ledger down")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
}

// TestAllIdleOncePerPeriodAcrossRestart: after the nudge the period never nudges
// again, also for a new observer over the same settings.
func TestAllIdleOncePerPeriodAcrossRestart(t *testing.T) {
	e := newIdleEnv(t)
	e.ticks(t, 2)
	e.wantNudges(t, 1)

	e.f.obs = loop.NewObserver(e.f.runs, e.f.panes, e.f.reports, e.f.tasks, e.f.events, e.f.manager, e.f.clock, 10*time.Minute).
		WithRoles("code-writer", "code-reviewer").WithAllIdle(e.set, "architect.pane", "manager", "architect")
	e.ticks(t, 4)
	e.wantNudges(t, 1)
}

// TestAllIdleLaterPeriodNudgesAgain: somebody works, then everything is idle
// again: one more nudge.
func TestAllIdleLaterPeriodNudgesAgain(t *testing.T) {
	e := newIdleEnv(t)
	e.ticks(t, 2)
	e.wantNudges(t, 1)

	e.f.manager.state.Status = "working"
	e.tick(t)
	if got := e.set.vals["manager.nudged-idle"]; got != "" {
		t.Errorf("nudged-idle = %q after a busy tick, want empty", got)
	}
	e.f.manager.state.Status = "idle"
	e.tick(t)
	e.wantNudges(t, 1)
	e.tick(t)
	e.wantNudges(t, 2)
}

// TestAllIdleOneIdleTickThenBusyGivesNoNudge: idle on one tick and busy on the
// next resets the count.
func TestAllIdleOneIdleTickThenBusyGivesNoNudge(t *testing.T) {
	e := newIdleEnv(t)
	e.tick(t)
	e.f.manager.state.Status = "working"
	e.tick(t)
	e.f.manager.state.Status = "idle"
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
}

// TestAllIdleFinishedTaskNudgeDoesNotDouble: the old nudge still fires once per
// finished task, and the two rows never type two nudges into one period.
func TestAllIdleFinishedTaskNudgeDoesNotDouble(t *testing.T) {
	// The period was nudged already: the finished-task row alone, once.
	e := newIdleEnv(t)
	e.f.tasks.newest, e.f.tasks.nudged = "T-264", "T-263"
	e.set.vals["manager.nudged-idle"] = e.f.clock.now.Format(time.RFC3339)
	e.ticks(t, 6)
	e.wantNudges(t, 1)
	if !strings.Contains(e.prompter.typed[0], "T-264 finished") {
		t.Errorf("typed %q, want the finished-task nudge", e.prompter.typed[0])
	}
	if e.set.vals["manager.nudged-after"] != "T-264" {
		t.Errorf("nudged-after = %q", e.set.vals["manager.nudged-after"])
	}

	// Both are due: one nudge in the period, and the finished task is settled.
	e = newIdleEnv(t)
	e.f.tasks.newest, e.f.tasks.nudged = "T-264", "T-263"
	e.ticks(t, 6)
	e.wantNudges(t, 1)
	if e.set.vals["manager.nudged-after"] != "T-264" {
		t.Errorf("nudged-after = %q, want T-264", e.set.vals["manager.nudged-after"])
	}
}

// TestAllIdleArchitectReadFailsOrIsNotConfigured: a failed architect state read
// is a warning and no nudge; no architect pane does not block.
func TestAllIdleArchitectReadFailsOrIsNotConfigured(t *testing.T) {
	e := newIdleEnv(t)
	e.f.panes.stateErr["a1"] = errors.New("herdr down")
	var warned bool
	for i := 0; i < 4; i++ {
		res := e.tick(t)
		for _, w := range res.Warnings {
			warned = warned || strings.Contains(w, "architect pane a1")
		}
	}
	e.wantNudges(t, 0)
	if !warned {
		t.Error("want a warning for the failed architect read")
	}

	e = newIdleEnv(t)
	e.set.vals["architect.pane"] = ""
	e.ticks(t, 2)
	e.wantNudges(t, 1)
}

// TestAllIdleNudgedIdleReadFailsClosed: a failed read of manager.nudged-idle
// gives no nudge.
func TestAllIdleNudgedIdleReadFailsClosed(t *testing.T) {
	e := newIdleEnv(t)
	e.set.readErr["manager.nudged-idle"] = errors.New("ledger down")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
}

// TestAllIdleUnknownKeepsPeriod: an unreadable tick neither ends nor starts
// the period; only a busy or held one does, as before.
func TestAllIdleUnknownKeepsPeriod(t *testing.T) {
	e := newIdleEnv(t)
	e.tick(t)
	e.f.panes.stateErr["a1"] = errors.New("herdr down")
	e.tick(t)
	e.f.panes.stateErr["a1"] = nil
	e.tick(t)
	e.wantNudges(t, 1)
	e.ticks(t, 3)
	e.wantNudges(t, 1)
}

// TestAllIdleUnknownAfterBusy: after somebody works an unknown tick starts no
// period; the period starts at the next idle tick.
func TestAllIdleUnknownAfterBusy(t *testing.T) {
	e := newIdleEnv(t)
	e.tick(t)
	e.f.manager.state.Status = "working"
	e.tick(t)
	e.f.manager.state.Status = "idle"
	e.f.panes.stateErr["a1"] = errors.New("herdr down")
	e.tick(t)
	e.f.panes.stateErr["a1"] = nil
	e.tick(t)
	e.tick(t)
	e.wantNudges(t, 1)
	e.ticks(t, 3)
	e.wantNudges(t, 1)
}

// TestAllIdleUnknownAloneStartsNoPeriod: unknown ticks from zero give no nudge.
func TestAllIdleUnknownAloneStartsNoPeriod(t *testing.T) {
	e := newIdleEnv(t)
	e.f.panes.stateErr["a1"] = errors.New("herdr down")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
	e.f.panes.stateErr["a1"] = nil
	e.ticks(t, 2)
	e.wantNudges(t, 1)
}

// TestAllIdleNudgeRefusedOnArchitectPane: when manager.pane is the architect
// pane the nudge is refused with a warning, and nothing is typed.
func TestAllIdleNudgeRefusedOnArchitectPane(t *testing.T) {
	e := newIdleEnv(t)
	e.set.vals["manager.pane"] = "a1"
	var warned []string
	e.exec.Warn = func(s string) { warned = append(warned, s) }
	e.ticks(t, 2)
	e.wantNudges(t, 0)
	if len(warned) == 0 || !strings.Contains(warned[0], "is the architect pane") {
		t.Errorf("warnings = %q, want the refusal", warned)
	}
}

// TestAllIdleOnFinishedReadErrorKeepsGenericText: a failed finished read does
// not silence the all-idle rule (D-165); it names no task and row (f) is quiet.
func TestAllIdleOnFinishedReadErrorKeepsGenericText(t *testing.T) {
	e := newIdleEnv(t)
	e.f.tasks.newErr = errors.New("events down")
	e.f.tasks.newest, e.f.tasks.status = "T-264", "stopped"
	e.f.tasks.stopped = []loop.FinishedTask{{ID: "T-264", Status: "stopped"}}
	e.ticks(t, 2)
	e.wantNudges(t, 1)
	if want := "m1: " + watchdog.IdleNudgeText; e.prompter.typed[0] != want {
		t.Errorf("typed %q, want %q", e.prompter.typed[0], want)
	}
	e.ticks(t, 4)
	e.wantNudges(t, 1)
}

// withSharedHome clears this repository's architect.pane and attaches the
// shared home resolver, the two changes a shared-home row makes to the idle
// environment.
func (e *idleEnv) withSharedHome(read func(context.Context) (string, error)) {
	e.set.vals["architect.pane"] = ""
	e.f.obs.WithArchitectHome(read)
}

// TestAllIdleSharedArchitectBusyBlocksNudge: with no own architect.pane, a
// working or blocked architect pane of the shared home blocks the nudge.
func TestAllIdleSharedArchitectBusyBlocksNudge(t *testing.T) {
	for _, status := range []string{"working", "blocked"} {
		t.Run(status, func(t *testing.T) {
			e := newIdleEnv(t)
			e.withSharedHome(func(context.Context) (string, error) { return "h1", nil })
			e.f.panes.states["h1"] = loop.PaneState{Exists: true, HasAgent: true, Status: status}
			for i := 0; i < 4; i++ {
				res := e.tick(t)
				for _, w := range res.Warnings {
					if strings.Contains(w, "architect pane") {
						t.Errorf("tick %d warning %q, want none", i+1, w)
					}
				}
			}
			e.wantNudges(t, 0)
		})
	}
}

// TestAllIdleSharedArchitectIdleAllowsNudge: an idle shared architect pane
// lets the nudge through on the second tick, and so does a shared home that
// names no architect pane.
func TestAllIdleSharedArchitectIdleAllowsNudge(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(context.Context) (string, error)
	}{
		{"shared architect pane", func(context.Context) (string, error) { return "h1", nil }},
		{"home names no pane", func(context.Context) (string, error) { return "", nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newIdleEnv(t)
			e.withSharedHome(tc.read)
			e.f.panes.states["h1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
			e.ticks(t, 2)
			e.wantNudges(t, 1)
			if want := "m1: " + watchdog.IdleNudgeText; e.prompter.typed[0] != want {
				t.Errorf("typed %q, want %q", e.prompter.typed[0], want)
			}
		})
	}
}

// TestAllIdleOwnArchitectPaneWinsOverHome: a non-empty own architect.pane is
// judged on its own and the shared home resolver is not called.
func TestAllIdleOwnArchitectPaneWinsOverHome(t *testing.T) {
	e := newIdleEnv(t)
	calls := 0
	e.f.obs.WithArchitectHome(func(context.Context) (string, error) {
		calls++
		return "h1", nil
	})
	e.f.panes.states["h1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	e.ticks(t, 2)
	e.wantNudges(t, 1)
	if calls != 0 {
		t.Errorf("resolver called %d times, want 0 while own architect.pane is set", calls)
	}
}

// TestAllIdleSharedArchitectFailsClosed: a resolver error, a failed read of the
// shared pane, a missing shared pane and an unknown status all give no nudge.
func TestAllIdleSharedArchitectFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		read   func(context.Context) (string, error)
		mutate func(e *idleEnv)
		want   string
	}{
		{"resolver error", func(context.Context) (string, error) { return "", errors.New("home down") }, func(*idleEnv) {}, "architect pane shared home:"},
		{"pane read error", func(context.Context) (string, error) { return "h1", nil }, func(e *idleEnv) { e.f.panes.stateErr["h1"] = errors.New("herdr down") }, "architect pane h1"},
		{"missing pane", func(context.Context) (string, error) { return "h1", nil }, func(*idleEnv) {}, ""},
		{"unknown status", func(context.Context) (string, error) { return "h1", nil }, func(e *idleEnv) {
			e.f.panes.states["h1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "unknown"}
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newIdleEnv(t)
			e.withSharedHome(tc.read)
			tc.mutate(e)
			var warned bool
			for i := 0; i < 4; i++ {
				res := e.tick(t)
				for _, w := range res.Warnings {
					warned = warned || (tc.want != "" && strings.Contains(w, tc.want))
				}
			}
			e.wantNudges(t, 0)
			if tc.want != "" && !warned {
				t.Errorf("want a warning containing %q", tc.want)
			}
		})
	}
}

// TestAllIdleSharedArchitectResolvedEachTick: the resolver runs on every tick,
// so a pane id that moves from a busy h1 to an idle h2 starts the period on
// h2's first idle tick.
func TestAllIdleSharedArchitectResolvedEachTick(t *testing.T) {
	e := newIdleEnv(t)
	e.f.panes.states["h1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	e.f.panes.states["h2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
	tick := 0
	e.withSharedHome(func(context.Context) (string, error) {
		if tick < 2 {
			return "h1", nil
		}
		return "h2", nil
	})
	for i, want := range []int{0, 0, 0, 1} {
		tick = i
		e.tick(t)
		e.wantNudges(t, want)
	}
}

// TestAllIdleNudgeNamesTheReadyTasks: a task that waits ready to apply makes
// the all-idle nudge say no ticket is running and name it.
func TestAllIdleNudgeNamesTheReadyTasks(t *testing.T) {
	e := newIdleEnv(t)
	e.f.tasks.ready = []string{"T-7"}
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
	if want := "m1: nobody is working and no ticket is running; ready to apply on a clean main checkout: T-7; check whether"; !strings.HasPrefix(e.prompter.typed[0], want) {
		t.Errorf("typed %q, want prefix %q", e.prompter.typed[0], want)
	}
}
