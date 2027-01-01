package seat

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/inputline"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// The seat background jobs (D-15, D-16). Each tick the observer finds, for each
// seat that waits for input and runs claude, the shells Claude's Bash tool started
// below the claude process: those are the jobs. The process tree replaces the
// screen-text check of F4. The seat's last time with a job is recorded in the
// ledger (seat.<seat>.background, package seatbg), and the progress of each job is watched, see
// jobs_act.go.

const (
	// shellSnapshotsMarker is the folder name in the command of the shell that
	// Claude's Bash tool starts. Only the descendants that carry it are jobs:
	// Claude's own helpers (caffeinate, MCP servers) do not.
	shellSnapshotsMarker = "shell-snapshots"
	// claudeCommand is the executable name of Claude Code. Its version (the
	// process Name, such as 2.1.319) is not used.
	claudeCommand = "claude"
	// guardLines is how many lines of a pane the input-line guard reads.
	guardLines = 20
)

// JobPanes is what the seat observer reads from and types into herdr: the
// processes of a pane, the screen for the input-line guard, and the two typed-text
// paths. *herdr.Owned satisfies it, so every text it types passes the owner
// check of D-11.
type JobPanes interface {
	ProcessInfo(ctx context.Context, pane string) (herdr.ProcessInfo, error)
	ReadANSI(ctx context.Context, pane string, lines int) (string, error)
	Prompt(ctx context.Context, pane, text string) error
	Notify(ctx context.Context, pane, text string) error
}

// ProcLister lists the processes of the machine with one call. ProcessList is
// the real one; tests inject a fake.
type ProcLister func(ctx context.Context) ([]proc.Proc, error)

// JobRows writes the ledger rows of the seat jobs: the one taskless escalate row
// of a job. *ledger.Ledger satisfies it; a nil JobRows writes no row.
type JobRows interface {
	AddEvent(task, kind, line string) error
}

// InputGuard reports whether a pane's screen, read with ReadANSI, shows a free
// input line: empty or dim, the rule the refresher applies before it types. A
// nil guard types nothing.
type InputGuard func(screen string) bool

// ProcessList lists the processes of the machine through proc.List.
func ProcessList(ctx context.Context) ([]proc.Proc, error) {
	return proc.List(ctx, proc.ExecRunner)
}

// WithJobs turns on the seat background-job observer. panes reads the seat
// processes and types the notices, procs lists the machine's processes, and
// guard decides whether a notice may be typed. A nil guard is InputClear, the
// real rule; a test passes its own.
func (o *Seats) WithJobs(panes JobPanes, procs ProcLister, guard InputGuard) {
	if guard == nil {
		guard = InputClear
	}
	o.jobPanes = panes
	o.procs = procs
	o.guard = guard
}

// InputClear is the input-line guard of a job notice: the screen (read with
// ReadANSI) shows an input line that is empty or holds only dim text, so typed
// text does not join a draft. A read of the line that fails is busy. It is the
// default guard of WithJobs.
func InputClear(screen string) bool {
	return inputline.Clear(screen)
}

// seatWait is a seat whose processes were read this tick: its name, its pane and
// the pid of its claude process (0 when the pane runs no claude process).
type seatWait struct {
	seat, pane string
	claude     int
}

// ObserveJobs finds the jobs of the seats that wait for input, records them and
// watches their progress. It returns the number of jobs the manager has this
// tick. It never fails the tick: a failed read is a warning, and it counts as
// no job this tick. An unreadable tree writes nothing and forgets nothing. A nil
// Seats, or one without its readers and ledger, returns 0 and does nothing.
func (o *Seats) ObserveJobs(ctx context.Context, now time.Time, warnings *[]string) int {
	if o == nil || o.jobPanes == nil || o.procs == nil || o.seatPanes == nil || o.settings == nil {
		return 0
	}
	var waits []seatWait
	for _, s := range o.seats {
		if w, ok := o.considerSeat(ctx, s, warnings); ok {
			waits = append(waits, w)
		}
	}
	if len(waits) == 0 {
		// No seat waits for input: the process list is not read at all.
		return 0
	}
	all, err := o.procs(ctx)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat background jobs: process list: %v", err))
		return 0
	}
	managerJobs := 0
	for _, w := range waits {
		jobs := jobsOf(all, w.claude)
		if o.isManager(w.seat) {
			managerJobs = len(jobs)
		}
		// The marks come first: the seat waits only for the jobs that made
		// progress within jobNoticeAfter.
		o.trackJobs(ctx, now, w, all, jobs, warnings)
		o.recordBackground(w.seat, now, o.progressing(w.seat, now, jobs), warnings)
	}
	return managerJobs
}

// considerSeat reads one seat. A seat is considered only when its pane is set,
// exists, runs claude and waits for input (herdr.WaitsForInput). The bool is
// false when the seat is not considered: a pane that is unset, absent, not
// claude or busy, or a failed read (a warning, once).
func (o *Seats) considerSeat(ctx context.Context, s Seat, warnings *[]string) (seatWait, bool) {
	pane, ok, err := o.settings.Setting(s.PaneKey)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s background jobs: %v", s.Name, err))
		return seatWait{}, false
	}
	if !ok || pane == "" {
		return seatWait{}, false
	}
	ps, err := o.seatPanes.PaneSession(ctx, pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s: %v", s.Name, pane, err))
		return seatWait{}, false
	}
	if !ps.Exists || ps.Agent != "claude" || !herdr.WaitsForInput(ps.Status) {
		return seatWait{}, false
	}
	info, err := o.jobPanes.ProcessInfo(ctx, pane)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s processes: %v", s.Name, pane, err))
		return seatWait{}, false
	}
	return seatWait{seat: s.Name, pane: pane, claude: claudePID(info)}, true
}

// claudePID returns the pid of the foreground process that is Claude Code, or 0
// when there is none. A pane with no such process has no job and no warning.
func claudePID(info herdr.ProcessInfo) int {
	for _, f := range info.Foreground {
		if isClaude(f) {
			return f.PID
		}
	}
	return 0
}

// isClaude reports whether a foreground process is Claude Code: its executable
// base name (Argv0) or the base name of the first word of its command line is
// "claude". The process Name is not used, since it is the version.
func isClaude(f herdr.ForegroundProc) bool {
	return isClaudeReading(f, cmdline.System())
}

// isClaudeReading is isClaude with an explicit command-line reading, so tests
// can pass the Windows reading anywhere. Only claude.exe or claude is covered;
// Claude Code run as node.exe with its script is not recognised.
func isClaudeReading(f herdr.ForegroundProc, reading cmdline.Reading) bool {
	if cmdline.ProgramName(reading, f.Argv0) == claudeCommand {
		return true
	}
	words, err := cmdline.Words(reading, f.Cmdline)
	if err != nil || len(words) == 0 {
		return false
	}
	return cmdline.ProgramName(reading, words[0]) == claudeCommand
}

// selfPID is the pid of this process, the watchdog that reads the jobs. A test
// sets it.
var selfPID = os.Getpid()

// jobsOf returns the background jobs below the claude process, in pid order: its
// descendants whose command carries the shell-snapshots marker. A marker shell
// whose parent is a marker shell is a fork of the same command, not another job.
// A job that runs anjir2's own watchdog, board or wait hold (ownDaemon) is not a
// job: the seat does not wait for it. A zero pid has none.
func jobsOf(all []proc.Proc, claude int) []proc.Proc {
	if claude == 0 {
		return nil
	}
	byPID := make(map[int]proc.Proc, len(all))
	for _, p := range all {
		byPID[p.PID] = p
	}
	var jobs []proc.Proc
	for _, d := range proc.Descendants(all, claude) {
		if !isJobShell(d) || isJobShell(byPID[d.PPID]) || ownDaemon(all, d) {
			continue
		}
		jobs = append(jobs, d)
	}
	return jobs
}

// isJobShell reports whether p is a shell of Claude's Bash tool.
func isJobShell(p proc.Proc) bool {
	return isJobShellReading(p, cmdline.System())
}

// isJobShellReading is isJobShell with an explicit command-line reading, so
// tests can pass the Windows reading anywhere. The marker is the folder name
// between slashes: forward slash on Unix, and forward or backslash on Windows.
func isJobShellReading(p proc.Proc, reading cmdline.Reading) bool {
	if strings.Contains(p.Command, "/"+shellSnapshotsMarker+"/") {
		return true
	}
	return reading == cmdline.Windows && strings.Contains(p.Command, `\`+shellSnapshotsMarker+`\`)
}

// ownDaemon reports whether job or a process below it is this watchdog (selfPID)
// or an anjir2 watchdog, board or wait hold: the first word of its command has the
// base name anjir2 and the second is watchdog, board or wait. A wait hold can run
// for hours and is not a stuck job.
func ownDaemon(all []proc.Proc, job proc.Proc) bool {
	return ownDaemonReading(all, job, cmdline.System())
}

// ownDaemonReading is ownDaemon with an explicit command-line reading, so tests
// can pass the Windows reading anywhere.
func ownDaemonReading(all []proc.Proc, job proc.Proc, reading cmdline.Reading) bool {
	for _, p := range append([]proc.Proc{job}, proc.Descendants(all, job.PID)...) {
		if p.PID == selfPID {
			return true
		}
		words, err := cmdline.Words(reading, p.Command)
		if err != nil || len(words) < 2 {
			continue
		}
		if cmdline.ProgramName(reading, words[0]) == "anjir2" && (words[1] == "watchdog" || words[1] == "board" || words[1] == "wait") {
			return true
		}
	}
	return false
}

// warnOnce adds msg to this tick's warnings the first time this process reports
// it, so a failure that repeats every tick is named once.
func (o *Seats) warnOnce(warnings *[]string, msg string) {
	if o.warned == nil {
		o.warned = map[string]bool{}
	}
	if o.warned[msg] {
		return
	}
	o.warned[msg] = true
	*warnings = append(*warnings, msg)
}

// isManager reports whether the named seat is the manager's: the one whose
// jobs are reported to row (f).
func (o *Seats) isManager(name string) bool {
	for _, s := range o.seats {
		if s.Name == name && s.Manager {
			return true
		}
	}
	return false
}
