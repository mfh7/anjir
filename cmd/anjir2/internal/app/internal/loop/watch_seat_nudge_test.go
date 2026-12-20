package loop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// The row (f) tests that drive the whole observer: a manager with a seat
// background job waits the full stall bound before the nudge, a manager without
// one is nudged at 60 seconds, and a failed read of the tree is no background
// (fail closed). The job logic itself is tested in package seat; these tests
// check what the tick does with the seat's answer.

// snapCmd is the command of a shell that Claude's Bash tool started: it carries
// the shell-snapshots path.
const snapCmd = "/bin/zsh -c -l source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh && eval 'sleep 600'"

// jobClock is a clock the test moves.
type jobClock struct{ now time.Time }

func (c *jobClock) Now() time.Time { return c.now }

// jobProcs is the process list of a tick: list is returned, or err.
type jobProcs struct {
	list  []proc.Proc
	err   error
	calls int
}

func (p *jobProcs) Procs(context.Context) ([]proc.Proc, error) {
	p.calls++
	if p.err != nil {
		return nil, p.err
	}
	return p.list, nil
}

// jobSend is one text typed into or sent to a pane.
type jobSend struct{ pane, text string }

// fakeJobPanes answers the processes and the screen per pane and records every
// typed text. A pane missing from info reports the zero ProcessInfo.
type fakeJobPanes struct {
	info      map[string]herdr.ProcessInfo
	infoErr   map[string]error
	screen    string
	screenErr error
	promptErr error
	notifyErr error
	prompted  []jobSend
	notified  []jobSend
}

func (p *fakeJobPanes) ProcessInfo(_ context.Context, pane string) (herdr.ProcessInfo, error) {
	if err := p.infoErr[pane]; err != nil {
		return herdr.ProcessInfo{}, err
	}
	return p.info[pane], nil
}

func (p *fakeJobPanes) ReadANSI(context.Context, string, int) (string, error) {
	return p.screen, p.screenErr
}

func (p *fakeJobPanes) Prompt(_ context.Context, pane, text string) error {
	if p.promptErr != nil {
		return p.promptErr
	}
	p.prompted = append(p.prompted, jobSend{pane, text})
	return nil
}

func (p *fakeJobPanes) Notify(_ context.Context, pane, text string) error {
	if p.notifyErr != nil {
		return p.notifyErr
	}
	p.notified = append(p.notified, jobSend{pane, text})
	return nil
}

// jobManager is the manager seat: idle, with the pane the test sets.
type jobManager struct{ pane string }

func (m jobManager) State(context.Context) (PaneState, bool, error) {
	return PaneState{Exists: true, HasAgent: true, Status: "idle"}, true, nil
}

func (m jobManager) Pane() (string, bool, error) { return m.pane, m.pane != "", nil }

// jobTasks has no open task and one finished task, T-5, not yet nudged.
type jobTasks struct{}

func (jobTasks) OpenTasks() (int, error) { return 0, nil }

// ActiveTasks is zero: no ticket is active for the wake step here.
func (jobTasks) ActiveTasks() (int, error) { return 0, nil }
func (jobTasks) Finished() (FinishedTasks, error) {
	return FinishedTasks{Newest: FinishedTask{ID: "T-5", Status: "done"}}, nil
}
func (jobTasks) NudgedAfter() (string, error) { return "", nil }

// jobEvents has no watchdog history.
type jobEvents struct{}

func (jobEvents) WatchdogEvents(string) ([]string, error)        { return nil, nil }
func (jobEvents) ManagerEventsSince(time.Time) ([]string, error) { return nil, nil }
func (jobEvents) LastWatchdogAction(string, string, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

// modelRuns is a run source with no runs.
type modelRuns struct{}

func (modelRuns) RunningRuns() ([]RunInfo, error) { return nil, nil }

// fakeSeatPanes answers PaneSession from a map; a pane missing from the map is
// reported as absent, and an error pane fails.
type fakeSeatPanes struct {
	sessions map[string]herdr.PaneSession
	errs     map[string]error
}

func (f *fakeSeatPanes) PaneSession(_ context.Context, pane string) (herdr.PaneSession, error) {
	if err := f.errs[pane]; err != nil {
		return herdr.PaneSession{}, err
	}
	return f.sessions[pane], nil
}

// fakeSeatSettings is an in-memory ledger for the seat settings.
type fakeSeatSettings struct {
	values map[string]string
}

func (f *fakeSeatSettings) Setting(key string) (string, bool, error) {
	v, ok := f.values[key]
	return v, ok, nil
}

func (f *fakeSeatSettings) SetSetting(key, value string) error {
	f.values[key] = value
	return nil
}

// jobEntry is one process of the tree: its parent, its command, when it started
// and its CPU time.
type jobEntry struct {
	pid, ppid int
	cmd       string
	started   time.Time
	cpu       time.Duration
}

// jobFixture is one observer with both seats set: the manager on pane p-manager
// running claude pid 900, the architect on p-architect running claude pid 901.
// Both are idle. base is the first tick's time.
type jobFixture struct {
	t        *testing.T
	base     time.Time
	clock    *jobClock
	panes    *fakeSeatPanes
	settings *fakeSeatSettings
	jp       *fakeJobPanes
	procs    *jobProcs
	obs      *Observer
	free     bool
	// home is the Claude config home the seat observer reads transcripts from.
	home string
}

// claudeInfo is the process info of a pane whose foreground is claude pid. The
// Name is the version, as Claude Code reports it.
func claudeInfo(pid int) herdr.ProcessInfo {
	return herdr.ProcessInfo{ShellPID: pid - 1, Foreground: []herdr.ForegroundProc{
		{PID: pid, Name: "2.1.319", Argv0: "claude", Cmdline: "claude --model sonnet"},
	}}
}

// guard is the test's input-line guard: the screen is free when f.free is set.
func (f *jobFixture) guard(string) bool { return f.free }

func newJobFixture(t *testing.T) *jobFixture {
	t.Helper()
	base := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	home := t.TempDir()
	f := &jobFixture{
		t:     t,
		home:  home,
		base:  base,
		clock: &jobClock{now: base},
		panes: &fakeSeatPanes{
			sessions: map[string]herdr.PaneSession{
				"p-manager":   {Exists: true, Agent: "claude", Status: "idle", SessionID: "s-manager", Cwd: t.TempDir()},
				"p-architect": {Exists: true, Agent: "claude", Status: "idle", SessionID: "s-architect", Cwd: t.TempDir()},
			},
			errs: map[string]error{},
		},
		settings: &fakeSeatSettings{values: map[string]string{
			"manager.pane":   "p-manager",
			"architect.pane": "p-architect",
		}},
		jp: &fakeJobPanes{
			info:    map[string]herdr.ProcessInfo{"p-manager": claudeInfo(900), "p-architect": claudeInfo(901)},
			infoErr: map[string]error{},
		},
		procs: &jobProcs{},
		free:  true,
	}
	f.obs = NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, f.clock, 10*time.Minute)
	f.obs.seats = seat.New(seat.Config{
		Panes:      f.panes,
		Settings:   f.settings,
		ClaudeHome: home,
		Seats:      seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Manager:    jobManager{pane: "p-manager"},
	})
	f.obs.WithJobs(f.jp, f.procs.Procs, f.guard)
	return f
}

// at moves the clock to base plus d.
func (f *jobFixture) at(d time.Duration) { f.clock.now = f.base.Add(d) }

// setTree sets the process list of the next tick: the two claude processes (900
// under the manager, 901 under the architect) and the given entries. An entry's
// elapsed time is the clock minus its start, in whole seconds as ps etime reports it.
func (f *jobFixture) setTree(entries ...jobEntry) {
	list := []proc.Proc{
		{PID: 900, PPID: 1, Command: "claude --model sonnet", Elapsed: time.Hour},
		{PID: 901, PPID: 1, Command: "claude --model opus", Elapsed: time.Hour},
	}
	for _, e := range entries {
		list = append(list, proc.Proc{PID: e.pid, PPID: e.ppid, CPU: e.cpu, Elapsed: f.clock.now.Sub(e.started).Truncate(time.Second), Command: e.cmd})
	}
	f.procs.list = list
}

// tick runs one observer tick and fails the test on an error.
func (f *jobFixture) tick(t *testing.T) TickResult {
	t.Helper()
	res, err := f.obs.Tick(context.Background())
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	return res
}

// job is a shell of the manager (ppid 900) that started 5 minutes before base.
func (f *jobFixture) job(pid int, cpu time.Duration) jobEntry {
	return jobEntry{pid: pid, ppid: 900, cmd: snapCmd, started: f.base.Add(-5 * time.Minute), cpu: cpu}
}

// nudgeAt ticks the observer and reports whether row (f) nudges the manager.
func nudgeAt(t *testing.T, f *jobFixture) bool {
	t.Helper()
	res := f.tick(t)
	for _, a := range watchdog.Evaluate(res.Input) {
		if a.Kind == "nudge" {
			return true
		}
	}
	return false
}

func TestManagerJobDelaysNudgeToStallBound(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(5 * time.Minute)
	f.setTree(f.job(950, 0))
	if nudgeAt(t, f) {
		t.Fatal("nudge at 5 min with a manager job, want none")
	}
	f.at(10 * time.Minute)
	f.setTree(f.job(950, 0))
	if !nudgeAt(t, f) {
		t.Fatal("no nudge at 10 min with a manager job, want one")
	}
}

func TestNoManagerJobNudgesAt60s(t *testing.T) {
	f := newJobFixture(t)
	f.setTree()
	f.tick(t)

	f.at(59 * time.Second)
	f.setTree()
	if nudgeAt(t, f) {
		t.Fatal("nudge at 59 s, want none")
	}
	f.at(60 * time.Second)
	f.setTree()
	if !nudgeAt(t, f) {
		t.Fatal("no nudge at 60 s, want one")
	}
}

func TestFailedTreeReadIsNoBackground(t *testing.T) {
	f := newJobFixture(t)
	f.procs.err = errors.New("ps: exit status 1")
	f.tick(t)

	f.at(60 * time.Second)
	if !nudgeAt(t, f) {
		t.Fatal("no nudge at 60 s after a failed tree read, want one (fail closed: no background)")
	}
}

func TestFailedProcessInfoIsNoBackground(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.jp.infoErr["p-manager"] = errors.New("herdr: pane gone")
	f.tick(t)

	f.at(60 * time.Second)
	f.setTree(f.job(950, 0))
	if !nudgeAt(t, f) {
		t.Fatal("no nudge at 60 s after a failed pane read, want one (fail closed: no background)")
	}
}

// usageLine is a literal assistant record that qualifies, with the given model.
func usageLine(model string) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"model":%q,"role":"assistant","usage":{"input_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":3,"output_tokens":4}}}`, model)
}

// TestObservedModelRecordedAndOffByTick: the tick records the manager's observed
// model (O2) from its transcript, and writes nothing once the seat observer is
// off (a nil seat observer, as an observer built without one). This is the only
// test that proves the tick runs the model record.
func TestObservedModelRecordedAndOffByTick(t *testing.T) {
	f := newJobFixture(t)
	s := f.panes.sessions["p-manager"]
	path, err := ctxmeter.TranscriptPath(f.home, s.Cwd, s.SessionID)
	if err != nil {
		t.Fatalf("TranscriptPath: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(usageLine("claude-opus-5-5")+"\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("observed model = %q, want the transcript's model: the tick must run the model record", got)
	}

	f.obs.seats = nil
	if err := os.WriteFile(path, []byte(usageLine("claude-sonnet-5-5")+"\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	f.tick(t)
	if got := f.settings.values["seat.manager.observed-model"]; got != "claude-opus-5-5" {
		t.Fatalf("observed model = %q with the seat observer off, want it kept", got)
	}
}
