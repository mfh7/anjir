package seat

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/proc"
)

// The test binary's own pid could equal a fixture pid; no fixture process is
// the watchdog unless a test sets one with setSelfPID.
func init() { selfPID = 0 }

// shellOf is a Bash-tool shell of the manager that evals cmd, started 5 minutes
// before base.
func (f *jobFixture) shellOf(pid int, cmd string) jobEntry {
	return jobEntry{pid: pid, ppid: 900, cmd: "/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh && eval '" + cmd + "' < /dev/null", started: f.base.Add(-5 * time.Minute)}
}

// childOf starts 5 minutes before base, like the other fixture processes.
func (f *jobFixture) childOf(pid, parent int, cmd string) jobEntry {
	return jobEntry{pid: pid, ppid: parent, cmd: cmd, started: f.base.Add(-5 * time.Minute)}
}

// setSelfPID makes pid the watchdog's own pid for the test.
func setSelfPID(t *testing.T, pid int) {
	t.Helper()
	old := selfPID
	selfPID = pid
	t.Cleanup(func() { selfPID = old })
}

// TestOwnDaemonIsNotAJob: a Bash-tool shell that runs anjir2's own watchdog,
// board or wait hold, or a process with the watchdog's own pid, is not a job: no
// background time, no count, no mark and no notice at 31 minutes. A shell that
// only names the watchdog in its text, and one that runs another anjir2 command,
// stay jobs.
func TestOwnDaemonIsNotAJob(t *testing.T) {
	tests := []struct {
		name  string
		self  int
		child string
		isJob bool
	}{
		{"anjir2 watchdog", 0, "anjir2 watchdog", false},
		{"absolute path watchdog with flags", 0, "/Users/u/bin/anjir2 watchdog --repo /r", false},
		{"anjir2 board", 0, "/abs/path/anjir2 board", false},
		{"anjir2 wait --hold", 0, "anjir2 wait --hold T-1 go", false},
		{"own pid, renamed binary", 951, "/x/renamed-bin watchdog", false},
		{"anjir2 run is a job", 0, "anjir2 run T-1", true},
		{"other program is a job", 0, "sleep 600", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setSelfPID(t, tt.self)
			f := newJobFixture(t)
			tree := func() { f.setTree(f.shellOf(950, tt.child), f.childOf(951, 950, tt.child)) }
			tree()
			res := f.tick(t)
			if res.ManagerBackground != tt.isJob {
				t.Fatalf("ManagerBackground = %v, want %v", res.ManagerBackground, tt.isJob)
			}
			if n := countPrefix(f.settings.writes, bgKey); (n == 1) != tt.isJob {
				t.Fatalf("background writes = %v, want job %v", f.settings.writes, tt.isJob)
			}
			if tt.isJob {
				return
			}
			f.at(31 * time.Minute)
			tree()
			f.tick(t)
			if len(f.obs.jobs) != 0 || len(f.jp.prompted) != 0 {
				t.Fatalf("marks = %d, typed = %v; want no mark and nothing typed", len(f.obs.jobs), f.jp.prompted)
			}
		})
	}
}

// TestTextNamingWatchdogIsAJob: a shell whose command only names the watchdog or
// wait, with no anjir2 process below it, stays a job.
func TestTextNamingWatchdogIsAJob(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	f.setTree(f.shellOf(950, "grep anjir2 watchdog log.txt"))
	if res := f.tick(t); !res.ManagerBackground {
		t.Fatal("ManagerBackground = false for a grep that names the watchdog, want true")
	}
	f2 := newJobFixture(t)
	f2.setTree(f2.shellOf(950, "grep anjir2 wait log.txt"))
	if res := f2.tick(t); !res.ManagerBackground {
		t.Fatal("ManagerBackground = false for a grep that names wait, want true")
	}
}

// TestOtherJobBesideWatchdogStillCounts: beside a watchdog job, a sleep job counts
// alone and is what the seat waits for.
func TestOtherJobBesideWatchdogStillCounts(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	f.setTree(
		f.shellOf(950, "anjir2 watchdog"), f.childOf(951, 950, "anjir2 watchdog"),
		f.shellOf(960, "sleep 600"),
	)
	if n := f.observe(); n != 1 || len(f.obs.jobs) != 1 {
		t.Fatalf("count = %d, marks = %d; want 1 and 1", n, len(f.obs.jobs))
	}
	if got := f.settings.values["seat.manager.background-what"]; got != "sleep 600" {
		t.Fatalf("background-what = %q, want %q", got, "sleep 600")
	}
}

// TestForkedShellIsOneJob: a pipe forks the Bash-tool shell; the fork carries the
// same command and is not a second job, so 30 minutes give one notice, about the
// outer shell.
func TestForkedShellIsOneJob(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	tree := func() {
		outer := f.shellOf(950, "find ~ -name x | head -5")
		fork := outer
		fork.pid, fork.ppid = 951, 950
		f.setTree(outer, fork, f.childOf(952, 951, "head -5"))
	}
	tree()
	f.tick(t)
	if len(f.obs.jobs) != 1 {
		t.Fatalf("marks = %d, want 1", len(f.obs.jobs))
	}
	f.at(30 * time.Minute)
	tree()
	f.tick(t)
	if len(f.jp.prompted) != 1 || f.jp.prompted[0].text != noticeText(950, f.shellOf(950, "find ~ -name x | head -5").cmd) {
		t.Fatalf("typed = %+v, want one notice about 950", f.jp.prompted)
	}
}

// TestStuckJobStopsHoldingSeat: a job with no progress holds the seat until
// jobNoticeAfter; at 30 minutes the background time is cleared as its notice is
// typed, and progress makes the seat wait for it again.
func TestStuckJobStopsHoldingSeat(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	f.setTree(f.job(950, 0))
	f.tick(t)

	f.at(29 * time.Minute)
	f.setTree(f.job(950, 0))
	f.tick(t)
	if got, want := f.settings.values["seat.manager.background"], f.clock.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("background at 29 min = %q, want %q", got, want)
	}

	f.at(30 * time.Minute)
	f.setTree(f.job(950, 0))
	res := f.tick(t)
	if got := f.settings.values["seat.manager.background"]; got != "" {
		t.Fatalf("background at 30 min = %q, want empty", got)
	}
	if got := f.settings.values["seat.manager.background-what"]; got != "" {
		t.Fatalf("background-what at 30 min = %q, want empty", got)
	}
	if !res.ManagerBackground || len(f.jp.prompted) != 1 {
		t.Fatalf("ManagerBackground = %v, typed = %v; want true and one notice", res.ManagerBackground, f.jp.prompted)
	}

	f.at(31 * time.Minute)
	f.setTree(f.job(950, time.Second))
	f.tick(t)
	if got, want := f.settings.values["seat.manager.background"], f.clock.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("background after progress = %q, want %q", got, want)
	}
}

// TestProgressingJobKeepsHoldingSeat: a job whose CPU grows every tick keeps the
// seat waiting past 30 minutes.
func TestProgressingJobKeepsHoldingSeat(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	for m := 0; m <= 45; m += 15 {
		f.at(time.Duration(m) * time.Minute)
		f.setTree(f.job(950, time.Duration(m+1)*time.Second))
		f.tick(t)
	}
	if got, want := f.settings.values["seat.manager.background"], f.clock.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("background at 45 min = %q, want %q", got, want)
	}
}

// observe runs ObserveJobs once and returns its exact count.
func (f *jobFixture) observe() int {
	var warnings []string
	return f.obs.ObserveJobs(context.Background(), f.clock.Now(), &warnings)
}

// TestCPUDropThenGrowthIsProgress: a child that exits lowers the subtree CPU
// (100 s to 1 s); growth from there (2 s) is progress, so the seat still waits
// and no notice is typed.
func TestCPUDropThenGrowthIsProgress(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	for _, step := range []struct {
		at  time.Duration
		cpu time.Duration
	}{{0, 100 * time.Second}, {20 * time.Minute, time.Second}, {40 * time.Minute, 2 * time.Second}} {
		f.at(step.at)
		f.setTree(f.job(950, step.cpu))
		f.tick(t)
	}
	if got, want := f.settings.values["seat.manager.background"], f.clock.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("background at 40 min = %q, want %q", got, want)
	}
	if len(f.jp.prompted) != 0 {
		t.Fatalf("typed = %v, want nothing", f.jp.prompted)
	}
}

// TestIsClaudeWindows checks that the Windows reading sees claude.exe in Argv0
// or as the first word of Cmdline, with a quoted program path, while near
// names and the Unix reading of the same line are refused.
func TestIsClaudeWindows(t *testing.T) {
	cases := []struct {
		name    string
		proc    herdr.ForegroundProc
		reading cmdline.Reading
		want    bool
	}{
		{"argv0 claude.exe", herdr.ForegroundProc{Argv0: `C:\Users\u\claude.exe`}, cmdline.Windows, true},
		{"argv0 upper case", herdr.ForegroundProc{Argv0: `C:\Users\u\CLAUDE.EXE`}, cmdline.Windows, true},
		{"argv0 bare claude.exe", herdr.ForegroundProc{Argv0: `claude.exe`}, cmdline.Windows, true},
		{"cmdline quoted program", herdr.ForegroundProc{Cmdline: `"C:\Program Files\Claude\claude.exe" --model sonnet`}, cmdline.Windows, true},
		{"cmdline plain program", herdr.ForegroundProc{Cmdline: `claude.exe --model sonnet`}, cmdline.Windows, true},
		{"cmdline bare claude", herdr.ForegroundProc{Cmdline: `claude`}, cmdline.Windows, true},
		{"argv0 near name", herdr.ForegroundProc{Argv0: `C:\Users\u\claude-old.exe`}, cmdline.Windows, false},
		{"argv0 contained name", herdr.ForegroundProc{Argv0: `C:\Users\u\notclaude.exe`}, cmdline.Windows, false},
		{"cmdline near name", herdr.ForegroundProc{Cmdline: `claude-old.exe --model sonnet`}, cmdline.Windows, false},
		{"cmdline node with script", herdr.ForegroundProc{Cmdline: `node.exe C:\Users\u\claude\cli.js`}, cmdline.Windows, false},
		{"cmdline unterminated quote", herdr.ForegroundProc{Cmdline: `"C:\Program Files\Claude\claude.exe --model sonnet`}, cmdline.Windows, false},
		{"unix reading of claude.exe", herdr.ForegroundProc{Argv0: `C:\Users\u\claude.exe`}, cmdline.Unix, false},
		{"unix reading of quoted cmdline", herdr.ForegroundProc{Cmdline: `"C:\Program Files\Claude\claude.exe" --model sonnet`}, cmdline.Unix, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isClaudeReading(tc.proc, tc.reading); got != tc.want {
				t.Fatalf("isClaudeReading(%+v, %v) = %v, want %v", tc.proc, tc.reading, got, tc.want)
			}
		})
	}
}

// TestOwnDaemonWindows checks that the Windows reading counts an anjir2.exe
// watchdog, board or wait hold as this program's own daemon, quoted or plain,
// while near names stay jobs and the Unix reading of the same line does not.
func TestOwnDaemonWindows(t *testing.T) {
	setSelfPID(t, 0)
	cases := []struct {
		name    string
		command string
		reading cmdline.Reading
		want    bool
	}{
		{"quoted program watchdog", `"C:\Program Files\anjir2\anjir2.exe" watchdog`, cmdline.Windows, true},
		{"plain program watchdog", `anjir2.exe watchdog`, cmdline.Windows, true},
		{"plain program board", `anjir2.exe board --repo "C:\repo dir"`, cmdline.Windows, true},
		{"plain program wait", `anjir2.exe wait --hold T-1 go`, cmdline.Windows, true},
		{"upper case program", `ANJIR2.EXE watchdog`, cmdline.Windows, true},
		{"near name", `anjir2-old.exe watchdog`, cmdline.Windows, false},
		{"contained name", `notanjir2.exe watchdog`, cmdline.Windows, false},
		{"command word not second", `anjir2.exe -x watchdog`, cmdline.Windows, false},
		{"unterminated quote", `"C:\Program Files\anjir2\anjir2.exe watchdog`, cmdline.Windows, false},
		{"unix reading of anjir2.exe", `anjir2.exe watchdog`, cmdline.Unix, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			job := proc.Proc{PID: 950, PPID: 900, Command: tc.command}
			all := []proc.Proc{job}
			if got := ownDaemonReading(all, job, tc.reading); got != tc.want {
				t.Fatalf("ownDaemonReading(%q, %v) = %v, want %v", tc.command, tc.reading, got, tc.want)
			}
		})
	}
}

// TestJobShellWindows checks that the Windows reading finds the shell-snapshots
// marker with backslashes as well as with slashes, and that the Unix reading
// finds it with slashes only.
func TestJobShellWindows(t *testing.T) {
	cases := []struct {
		name    string
		command string
		reading cmdline.Reading
		want    bool
	}{
		{"windows marker with backslashes", `C:\Users\u\.claude\shell-snapshots\snapshot-zsh-1.sh`, cmdline.Windows, true},
		{"windows marker with slashes", `/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh`, cmdline.Windows, true},
		{"unix marker with slashes", `/bin/zsh -c source /Users/u/.claude/shell-snapshots/snapshot-zsh-1.sh`, cmdline.Unix, true},
		{"unix reading of backslash marker", `C:\Users\u\.claude\shell-snapshots\snapshot-zsh-1.sh`, cmdline.Unix, false},
		{"no marker", `sleep 600`, cmdline.Windows, false},
		{"marker without slashes", `grep shell-snapshots log.txt`, cmdline.Windows, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := proc.Proc{PID: 950, PPID: 900, Command: tc.command}
			if got := isJobShellReading(p, tc.reading); got != tc.want {
				t.Fatalf("isJobShellReading(%q, %v) = %v, want %v", tc.command, tc.reading, got, tc.want)
			}
		})
	}
}

// TestMixedStuckAndProgressingJobs: with one stuck job and one progressing job
// both count (2), and at 30 minutes the seat waits for the progressing one only.
func TestMixedStuckAndProgressingJobs(t *testing.T) {
	setSelfPID(t, 0)
	f := newJobFixture(t)
	tree := func(cpu time.Duration) {
		moving := f.shellOf(960, "make build")
		moving.cpu = cpu
		f.setTree(f.job(950, 0), moving)
	}
	tree(time.Second)
	if n := f.observe(); n != 2 {
		t.Fatalf("count = %d, want 2", n)
	}
	f.at(30 * time.Minute)
	tree(2 * time.Second)
	if n := f.observe(); n != 2 {
		t.Fatalf("count at 30 min = %d, want 2", n)
	}
	if got, want := f.settings.values["seat.manager.background"], f.clock.now.UTC().Format(time.RFC3339); got != want {
		t.Fatalf("background at 30 min = %q, want %q", got, want)
	}
	if got := f.settings.values["seat.manager.background-what"]; got != "make build" {
		t.Fatalf("background-what = %q, want %q", got, "make build")
	}
}
