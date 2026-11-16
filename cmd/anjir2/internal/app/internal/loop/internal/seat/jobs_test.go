package seat

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/proc"
)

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

func (m jobManager) Pane() (string, bool, error) { return m.pane, m.pane != "", nil }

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
	rows     *fakeJobRows
	procs    *jobProcs
	obs      *Seats
	free     bool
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
	f := &jobFixture{
		t:     t,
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
	f.obs = New(Config{Manager: jobManager{pane: "p-manager"}})
	f.obs.seatPanes = f.panes
	f.obs.settings = f.settings
	f.obs.claudeHome = t.TempDir()
	f.obs.seats = []Seat{
		{Name: "manager", PaneKey: "manager.pane", Manager: true},
		{Name: "architect", PaneKey: "architect.pane"},
	}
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

// seatTick is what one watchdog tick reports from the seat observer: its warnings,
// and whether the manager has a background job (the input of row (f)).
type seatTick struct {
	Warnings          []string
	ManagerBackground bool
}

// tick runs the seat observer once, in the order the watchdog tick runs it: the
// models, then the jobs.
func (f *jobFixture) tick(t *testing.T) seatTick {
	t.Helper()
	var warnings []string
	f.obs.ObserveModels(context.Background(), &warnings)
	n := f.obs.ObserveJobs(context.Background(), f.clock.Now(), &warnings)
	return seatTick{Warnings: warnings, ManagerBackground: n > 0}
}

// job is a shell of the manager (ppid 900) that started 5 minutes before base.
func (f *jobFixture) job(pid int, cpu time.Duration) jobEntry {
	return jobEntry{pid: pid, ppid: 900, cmd: snapCmd, started: f.base.Add(-5 * time.Minute), cpu: cpu}
}

// jobKeyOf is the identity of the manager job pid started 5 minutes before base.
func (f *jobFixture) jobKeyOf(pid int) jobKey {
	return jobKey{seat: "manager", pid: pid, started: f.base.Add(-5 * time.Minute)}
}

// countPrefix counts the entries of list that start with prefix.
func countPrefix(list []string, prefix string) int {
	n := 0
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

const bgKey = "seat.manager.background="

// noticeText is the notice of pid with command cmd, as the observer types it.
func noticeText(pid int, cmd string) string {
	return "anjir2: background job " + strconv.Itoa(pid) + " has made no progress for 30 minutes: " + cmd + "; is it still needed?"
}

// TestJobRecordsSeatTimeAndCountsOneJob: a seat that waits and runs claude, with
// one shell-snapshots shell below it, records the time and counts one job.
func TestJobRecordsSeatTimeAndCountsOneJob(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	res := f.tick(t)

	want := bgKey + f.base.UTC().Format(time.RFC3339)
	if got := countPrefix(f.settings.writes, bgKey); got != 1 || f.settings.writes[0] != want {
		t.Fatalf("writes = %v, want one %q", f.settings.writes, want)
	}
	if !res.ManagerBackground {
		t.Fatal("ManagerBackground = false with a manager job, want true")
	}
	if len(f.obs.jobs) != 1 {
		t.Fatalf("jobs = %d, want 1", len(f.obs.jobs))
	}
}

// TestClaudeIsFoundByArgv0OrCmdlineNotByName: the claude process is found by its
// executable or the first word of its command; its Name (the version) and a
// process that is only named claude are not.
func TestClaudeIsFoundByArgv0OrCmdlineNotByName(t *testing.T) {
	tests := []struct {
		name string
		info herdr.ForegroundProc
		want bool
	}{
		{"argv0 claude, version name", herdr.ForegroundProc{PID: 900, Name: "2.1.319", Argv0: "claude", Cmdline: "x"}, true},
		{"cmdline starts with claude", herdr.ForegroundProc{PID: 900, Name: "2.1.319", Cmdline: "claude --model sonnet"}, true},
		{"cmdline path ends in claude", herdr.ForegroundProc{PID: 900, Name: "2.1.319", Cmdline: "/usr/local/bin/claude -p"}, true},
		{"name claude only", herdr.ForegroundProc{PID: 900, Name: "claude", Argv0: "zsh", Cmdline: "-zsh"}, false},
		{"other program", herdr.ForegroundProc{PID: 900, Name: "vim", Argv0: "vim", Cmdline: "vim notes.md"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newJobFixture(t)
			f.jp.info["p-manager"] = herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{tt.info}}
			f.setTree(f.job(950, 0))
			res := f.tick(t)
			if res.ManagerBackground != tt.want {
				t.Fatalf("ManagerBackground = %v, want %v", res.ManagerBackground, tt.want)
			}
		})
	}
}

// TestCaffeinateIsNotAJob: a helper of Claude (caffeinate) below claude is not a job.
func TestCaffeinateIsNotAJob(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(jobEntry{pid: 951, ppid: 900, cmd: "caffeinate -i -w 900", started: f.base.Add(-5 * time.Minute)})
	res := f.tick(t)
	if res.ManagerBackground || len(f.obs.jobs) != 0 {
		t.Fatalf("ManagerBackground = %v, jobs = %d; want no job", res.ManagerBackground, len(f.obs.jobs))
	}
	if n := countPrefix(f.settings.writes, bgKey); n != 0 {
		t.Fatalf("background writes = %v, want none", f.settings.writes)
	}
}

// TestTwoJobsCountAsOneRecord: two jobs give one record of the time, not two.
func TestTwoJobsCountAsOneRecord(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0), f.job(960, 0))
	f.tick(t)
	if n := countPrefix(f.settings.writes, bgKey); n != 1 {
		t.Fatalf("background writes = %v, want one", f.settings.writes)
	}
	if len(f.obs.jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(f.obs.jobs))
	}
}

// TestNoJobWritesEmptyOnce: after a tick that saw a job, the first tick with none
// writes the empty string, and later empty ticks write nothing.
func TestNoJobWritesEmptyOnce(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(time.Minute)
	f.setTree()
	f.tick(t)
	f.at(2 * time.Minute)
	f.setTree()
	f.tick(t)

	if n := countPrefix(f.settings.writes, bgKey); n != 2 {
		t.Fatalf("background writes = %v, want the time then one empty", f.settings.writes)
	}
	if got := f.settings.values["seat.manager.background"]; got != "" {
		t.Fatalf("background = %q, want empty", got)
	}
}

// TestNoJobNeverSetWritesNothing: with the setting unset and no job, nothing is
// written.
func TestNoJobNeverSetWritesNothing(t *testing.T) {
	f := newJobFixture(t)
	f.setTree()
	f.tick(t)
	if n := countPrefix(f.settings.writes, bgKey); n != 0 {
		t.Fatalf("background writes = %v, want none", f.settings.writes)
	}
}

// TestFailedPSWritesNothingAndKeepsRecord: a failed process list writes nothing,
// keeps the old time and forgets no job.
func TestFailedPSWritesNothingAndKeepsRecord(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	before := f.settings.values["seat.manager.background"]

	f.at(time.Minute)
	f.procs.err = errors.New("ps: exit status 1")
	res := f.tick(t)

	if n := countPrefix(f.settings.writes, bgKey); n != 1 {
		t.Fatalf("background writes = %v, want only the first", f.settings.writes)
	}
	if got := f.settings.values["seat.manager.background"]; got != before {
		t.Fatalf("background = %q, want kept %q", got, before)
	}
	if res.ManagerBackground || len(f.obs.jobs) != 1 {
		t.Fatalf("ManagerBackground = %v, jobs = %d; want none this tick and the job kept", res.ManagerBackground, len(f.obs.jobs))
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "process list") {
		t.Fatalf("warnings = %v, want the process list failure", res.Warnings)
	}
}

// TestFailedProcessInfoKeepsRecordAndJobs: a failed ProcessInfo of a seat is no
// job for it this tick, and it writes and forgets nothing for that seat.
func TestFailedProcessInfoKeepsRecordAndJobs(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	before := f.settings.values["seat.manager.background"]

	f.at(time.Minute)
	f.jp.infoErr["p-manager"] = errors.New("herdr: pane gone")
	res := f.tick(t)

	if got := f.settings.values["seat.manager.background"]; got != before || countPrefix(f.settings.writes, bgKey) != 1 {
		t.Fatalf("background = %q, writes = %v; want the record kept", got, f.settings.writes)
	}
	if res.ManagerBackground || len(f.obs.jobs) != 1 {
		t.Fatalf("ManagerBackground = %v, jobs = %d; want none this tick and the job kept", res.ManagerBackground, len(f.obs.jobs))
	}
}

// TestSeatNotWaitingIsNotConsidered: a seat that does not wait for input has no
// job considered, and the process list is not read.
func TestSeatNotWaitingIsNotConsidered(t *testing.T) {
	f := newJobFixture(t)
	f.panes.sessions["p-manager"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "working", SessionID: "s-manager", Cwd: t.TempDir()}
	f.panes.sessions["p-architect"] = herdr.PaneSession{Exists: true, Agent: "claude", Status: "working", SessionID: "s-architect", Cwd: t.TempDir()}
	f.setTree(f.job(950, 0))
	res := f.tick(t)
	if res.ManagerBackground || len(f.obs.jobs) != 0 || f.procs.calls != 0 {
		t.Fatalf("ManagerBackground = %v, jobs = %d, list calls = %d; want no job and no list", res.ManagerBackground, len(f.obs.jobs), f.procs.calls)
	}
	if n := countPrefix(f.settings.writes, bgKey); n != 0 {
		t.Fatalf("background writes = %v, want none", f.settings.writes)
	}
}

// TestProcessListIsReadOncePerTick: with both seats waiting, one list call serves
// both, and a tick with no waiting seat makes none.
func TestProcessListIsReadOncePerTick(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0), jobEntry{pid: 961, ppid: 901, cmd: snapCmd, started: f.base.Add(-5 * time.Minute)})
	f.tick(t)
	if f.procs.calls != 1 {
		t.Fatalf("list calls = %d, want 1", f.procs.calls)
	}
	if len(f.obs.jobs) != 2 {
		t.Fatalf("jobs = %d, want one per seat", len(f.obs.jobs))
	}
}

// TestNoClaudeProcessIsNoJobAndNoWarning: a pane whose foreground has no claude
// process has no job and gives no warning.
func TestNoClaudeProcessIsNoJobAndNoWarning(t *testing.T) {
	f := newJobFixture(t)
	f.jp.info["p-manager"] = herdr.ProcessInfo{Foreground: []herdr.ForegroundProc{{PID: 77, Name: "zsh", Argv0: "-zsh", Cmdline: "-zsh"}}}
	f.setTree(f.job(950, 0))
	res := f.tick(t)
	if res.ManagerBackground || len(res.Warnings) != 0 {
		t.Fatalf("ManagerBackground = %v, warnings = %v; want no job and no warning", res.ManagerBackground, res.Warnings)
	}
}

// TestProgressGrowthResetsClock: a job whose CPU grows every ten minutes is never
// asked about, however long the first sight is past.
func TestProgressGrowthResetsClock(t *testing.T) {
	f := newJobFixture(t)
	for i := 0; i <= 6; i++ {
		f.at(time.Duration(i) * 10 * time.Minute)
		f.setTree(f.job(950, time.Duration(i)*time.Second))
		f.tick(t)
	}
	if len(f.jp.prompted) != 0 || len(f.jp.notified) != 0 {
		t.Fatalf("typed %v, notified %v; want nothing for a job that progresses", f.jp.prompted, f.jp.notified)
	}
	if got := f.obs.jobs[f.jobKeyOf(950)].lastProgress; !got.Equal(f.base.Add(60 * time.Minute)) {
		t.Fatalf("lastProgress = %v, want the last growth tick", got)
	}
}

// TestNoticeAt29MinSendsNothingAt30SendsOnce: no growth for 29 minutes sends
// nothing; at 30 the exact notice goes once into the seat's own pane.
func TestNoticeAt29MinSendsNothingAt30SendsOnce(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(29 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if len(f.jp.prompted) != 0 {
		t.Fatalf("typed at 29 min: %v, want nothing", f.jp.prompted)
	}

	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	want := jobSend{pane: "p-manager", text: noticeText(950, snapCmd)}
	if len(f.jp.prompted) != 1 || f.jp.prompted[0] != want {
		t.Fatalf("typed = %+v, want one %+v", f.jp.prompted, want)
	}
}

// TestNoticeCommandCutTo120Runes: the command in the notice is cut to 120 runes,
// with no ellipsis.
func TestNoticeCommandCutTo120Runes(t *testing.T) {
	f := newJobFixture(t)
	cmd := "sleep " + strings.Repeat("é", 150) + " /shell-snapshots/x"
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: cmd, started: f.base.Add(-5 * time.Minute)})
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: cmd, started: f.base.Add(-5 * time.Minute)})
	f.tick(t)

	cut := "sleep " + strings.Repeat("é", 114)
	if len([]rune(cut)) != 120 {
		t.Fatalf("test setup: cut has %d runes", len([]rune(cut)))
	}
	if len(f.jp.prompted) != 1 || f.jp.prompted[0].text != noticeText(950, cut) {
		t.Fatalf("typed = %+v, want the command cut to 120 runes", f.jp.prompted)
	}
}

// TestBusyInputLineSendsNothingAndRetries: a busy input line types nothing and
// stores no mark; the next free tick sends it.
func TestBusyInputLineSendsNothingAndRetries(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.free = false
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if len(f.jp.prompted) != 0 || f.obs.jobs[f.jobKeyOf(950)].noticed {
		t.Fatalf("busy line: typed %v, noticed = %v; want nothing and no mark", f.jp.prompted, f.obs.jobs[f.jobKeyOf(950)].noticed)
	}

	f.free = true
	f.at(31 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if len(f.jp.prompted) != 1 {
		t.Fatalf("free line: typed %d texts, want 1", len(f.jp.prompted))
	}
}

// TestFailedTypingStoresNoMark: a notice that fails to be typed stores no mark,
// so the next tick sends it.
func TestFailedTypingStoresNoMark(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.jp.promptErr = errors.New("herdr: send failed")
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if f.obs.jobs[f.jobKeyOf(950)].noticed {
		t.Fatal("notice marked after a failed typing, want no mark")
	}

	f.jp.promptErr = nil
	f.at(31 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if len(f.jp.prompted) != 1 || f.jp.prompted[0].text != noticeText(950, snapCmd) {
		t.Fatalf("typed = %+v, want the notice on the next tick", f.jp.prompted)
	}
}

// TestNoticeReadErrorTypesNothing: a failed read of the input line types nothing
// and stores no mark, so the next tick retries.
func TestNoticeReadErrorTypesNothing(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.jp.screenErr = errors.New("herdr: read failed")
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	res := f.tick(t)
	if len(f.jp.prompted) != 0 || f.obs.jobs[f.jobKeyOf(950)].noticed {
		t.Fatalf("typed %v; want nothing", f.jp.prompted)
	}
	if !strings.Contains(strings.Join(res.Warnings, "\n"), "input line") {
		t.Fatalf("warnings = %v, want the input line read", res.Warnings)
	}
}

// TestProductionGuardNoticesFreeLineAndEscalates: with the production guard (a
// nil guard passed to WithJobs) and an empty input line read from a real Claude
// screen, the notice is typed at 30 minutes and the escalate at 60.
func TestProductionGuardNoticesFreeLineAndEscalates(t *testing.T) {
	f := newJobFixture(t)
	f.obs.WithJobs(f.jp, f.procs.Procs, nil)
	data, err := os.ReadFile("testdata/prompt-empty-working.ansi")
	if err != nil {
		t.Fatal(err)
	}
	f.jp.screen = string(data)
	f.setTree(f.job(950, 0))
	f.tick(t)
	for _, d := range []time.Duration{30, 45, 60, 90} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, 0))
		f.tick(t)
	}
	if len(f.jp.prompted) != 1 || f.jp.prompted[0].text != noticeText(950, snapCmd) {
		t.Fatalf("typed = %+v, want one notice", f.jp.prompted)
	}
	if len(f.jp.notified) != 1 {
		t.Fatalf("escalates = %d, want one", len(f.jp.notified))
	}
}

// TestProductionGuardReadsRealScreens: a dim placeholder is free to type into; a
// draft the user is typing is not, so neither the notice nor the escalate goes.
func TestProductionGuardReadsRealScreens(t *testing.T) {
	tests := []struct {
		file       string
		wantNotice bool
	}{
		{"prompt-dim-placeholder.ansi", true},
		{"prompt-draft.ansi", false},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			f := newJobFixture(t)
			f.obs.WithJobs(f.jp, f.procs.Procs, nil)
			data, err := os.ReadFile("testdata/" + tt.file)
			if err != nil {
				t.Fatal(err)
			}
			f.jp.screen = string(data)
			f.setTree(f.job(950, 0))
			f.tick(t)
			for _, d := range []time.Duration{30, 60} {
				f.at(d * time.Minute)
				f.setTree(f.job(950, 0))
				f.tick(t)
			}
			if got := len(f.jp.prompted) == 1; got != tt.wantNotice {
				t.Fatalf("notice typed = %v (%+v), want %v", got, f.jp.prompted, tt.wantNotice)
			}
			if got := len(f.jp.notified) == 1; got != tt.wantNotice {
				t.Fatalf("escalate sent = %v, want %v", got, tt.wantNotice)
			}
		})
	}
}

// TestNoticeIsNotRepeated: after the notice, later stalled ticks before the
// escalate type nothing more.
func TestNoticeIsNotRepeated(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	for _, d := range []time.Duration{30, 40, 50} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, 0))
		f.tick(t)
	}
	if len(f.jp.prompted) != 1 || len(f.jp.notified) != 0 {
		t.Fatalf("typed %d, notified %d; want one notice and no escalate", len(f.jp.prompted), len(f.jp.notified))
	}
}

// TestEscalateOnceThirtyMinutesAfterNotice: still no progress 30 minutes after
// the notice gives one escalate to the manager pane, and never a second one.
func TestEscalateOnceThirtyMinutesAfterNotice(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	for _, d := range []time.Duration{30, 59} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, 0))
		f.tick(t)
	}
	if len(f.jp.notified) != 0 {
		t.Fatalf("escalated at 59 min: %v, want none", f.jp.notified)
	}

	for _, d := range []time.Duration{60, 70, 90, 120} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, 0))
		f.tick(t)
	}
	if len(f.jp.notified) != 1 {
		t.Fatalf("escalates = %d, want exactly one", len(f.jp.notified))
	}
	got := f.jp.notified[0]
	wantText := "anjir2: needs you: background job 950 of the manager seat has made no progress for 1h0m0s: " + snapCmd + "; stop it or say it is still needed"
	if got.pane != "p-manager" || got.text != wantText {
		t.Fatalf("escalate = %+v, want pane p-manager and %q", got, wantText)
	}
	if len(f.jp.prompted) != 1 {
		t.Fatalf("notices = %d, want one", len(f.jp.prompted))
	}
}

// TestProgressAfterNoticeCancelsEscalate: growth after the notice means the job
// is not escalated, and it is not asked about again.
func TestProgressAfterNoticeCancelsEscalate(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.at(40 * time.Minute)
	f.setTree(f.job(950, time.Second))
	f.tick(t)
	for _, d := range []time.Duration{60, 80} {
		f.at(d * time.Minute)
		f.setTree(f.job(950, time.Second))
		f.tick(t)
	}
	if len(f.jp.notified) != 0 || len(f.jp.prompted) != 1 {
		t.Fatalf("notified %d, prompted %d; want no escalate and one notice", len(f.jp.notified), len(f.jp.prompted))
	}
}

// TestJobThatExitsIsForgotten: a job gone from the tree loses its marks, so a new
// job with the same pid starts a new clock and is not escalated for the old one.
func TestJobThatExitsIsForgotten(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(35 * time.Minute)
	f.setTree()
	f.tick(t)
	if len(f.obs.jobs) != 0 {
		t.Fatalf("jobs = %d after the job exited, want 0", len(f.obs.jobs))
	}

	f.at(40 * time.Minute)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: snapCmd, started: f.base.Add(35 * time.Minute)})
	f.tick(t)
	f.at(60 * time.Minute)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: snapCmd, started: f.base.Add(35 * time.Minute)})
	f.tick(t)
	if len(f.jp.notified) != 0 || len(f.jp.prompted) != 1 {
		t.Fatalf("notified %d, prompted %d; want the old job's escalate forgotten", len(f.jp.notified), len(f.jp.prompted))
	}
}

// TestReusedPidWithOtherStartIsAnotherJob: the same pid with another start time is
// a different job: the old job's marks go, and the new one has its own clock.
func TestReusedPidWithOtherStartIsAnotherJob(t *testing.T) {
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(31 * time.Minute)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: snapCmd, started: f.base.Add(29 * time.Minute)})
	f.tick(t)
	if len(f.jp.notified) != 0 || len(f.jp.prompted) != 1 {
		t.Fatalf("at 31 min: notified %d, prompted %d; want the new job to wait", len(f.jp.notified), len(f.jp.prompted))
	}

	f.at(61 * time.Minute)
	f.setTree(jobEntry{pid: 950, ppid: 900, cmd: snapCmd, started: f.base.Add(29 * time.Minute)})
	f.tick(t)
	if len(f.jp.notified) != 0 || len(f.jp.prompted) != 2 {
		t.Fatalf("at 61 min: notified %d, prompted %d; want the new job's own notice and no escalate of the old one", len(f.jp.notified), len(f.jp.prompted))
	}
}

// TestArchitectNoticeGoesToArchitectPane: a stalled architect job is noticed in
// the architect's pane, and the manager's pane gets nothing.
func TestArchitectNoticeGoesToArchitectPane(t *testing.T) {
	f := newJobFixture(t)
	architect := jobEntry{pid: 960, ppid: 901, cmd: snapCmd, started: f.base.Add(-5 * time.Minute)}
	f.setTree(architect)
	f.tick(t)
	f.at(30 * time.Minute)
	f.setTree(architect)
	f.tick(t)
	if len(f.jp.prompted) != 1 || f.jp.prompted[0].pane != "p-architect" {
		t.Fatalf("typed = %+v, want one notice to p-architect", f.jp.prompted)
	}
	if !strings.Contains(f.jp.prompted[0].text, "background job 960 ") {
		t.Fatalf("notice = %q, want the architect's job pid 960", f.jp.prompted[0].text)
	}
}

// TestRepeatedListWarningIsOnce: a process list that keeps failing is named once.
func TestRepeatedListWarningIsOnce(t *testing.T) {
	f := newJobFixture(t)
	f.setTree()
	f.procs.err = errors.New("ps: exit status 1")
	first := f.tick(t)
	second := f.tick(t)
	if len(first.Warnings) != 1 || len(second.Warnings) != 0 {
		t.Fatalf("warnings first %v, second %v; want one then none", first.Warnings, second.Warnings)
	}
}
