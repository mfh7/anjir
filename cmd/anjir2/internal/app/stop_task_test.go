package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
)

type taskStopEnv struct {
	repo           string
	ledger         *ledger.Ledger
	id             string
	procs          []proc.Proc
	signals        []string
	out            bytes.Buffer
	now            time.Time
	onSignal       func(pid int, sig os.Signal) error
	eventsAtSignal []ledger.Event
}

// newTaskStopEnv makes a temp repository with one open task and a ledger.
func newTaskStopEnv(t *testing.T) *taskStopEnv {
	t.Helper()
	e := &taskStopEnv{repo: t.TempDir()}
	l, err := ledger.Open(filepath.Join(e.repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	e.ledger = l
	id, err := l.NewTask("stop me", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatal(err)
	}
	e.id = id
	e.now = time.Now()
	return e
}

func (e *taskStopEnv) opts() TaskStopOpts {
	return TaskStopOpts{
		Out:     &e.out,
		Now:     func() time.Time { return e.now },
		Poll:    time.Millisecond,
		Timeout: 100 * time.Millisecond,
		List:    func(context.Context) ([]proc.Proc, error) { return e.procs, nil },
		Signal: func(pid int, sig os.Signal) error {
			e.signals = append(e.signals, fmt.Sprintf("%d %v", pid, sig))
			if evs, err := e.ledger.Events(e.id); err == nil {
				e.eventsAtSignal = evs
			}
			if e.onSignal != nil {
				return e.onSignal(pid, sig)
			}
			return e.ledger.SetStatus(e.id, "stopped")
		},
	}
}

func (e *taskStopEnv) stop(t *testing.T) error {
	t.Helper()
	return New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", e.opts())
}

func (e *taskStopEnv) events(t *testing.T) []ledger.Event {
	t.Helper()
	evs, err := e.ledger.Events(e.id)
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func (e *taskStopEnv) stopEvents(t *testing.T) []ledger.Event {
	t.Helper()
	var out []ledger.Event
	for _, ev := range e.events(t) {
		if ev.Kind == "stop" {
			out = append(out, ev)
		}
	}
	return out
}

func (e *taskStopEnv) workingClient(t *testing.T) {
	t.Helper()
	if err := e.ledger.SetStatus(e.id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := e.ledger.SetClientPID(e.id, 1234); err != nil {
		t.Fatal(err)
	}
	e.procs = []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: "/usr/local/bin/anjir2 run --repo " + e.repo}}
}

func TestStopTaskSignalsRunClient(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if len(e.signals) != 1 || !strings.Contains(e.signals[0], "1234") || !strings.Contains(e.signals[0], "terminated") {
		t.Fatalf("signals = %v, want one SIGTERM to 1234", e.signals)
	}
	if got, want := e.out.String(), "anjir2: stopped T-1 (status stopped)\n"; got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	var before *ledger.Event
	for i := range e.eventsAtSignal {
		if e.eventsAtSignal[i].Kind == "stop" {
			before = &e.eventsAtSignal[i]
		}
	}
	if before == nil {
		t.Fatal("no stop event was written before the signal")
	}
	wantLine := "SIGTERM to client pid 1234"
	if runtime.GOOS == "windows" {
		wantLine = "stop request to client pid 1234"
	}
	if !strings.Contains(before.Line, wantLine) || !strings.Contains(before.Line, "user asked") {
		t.Errorf("stop event before the signal = %q", before.Line)
	}
	if evs := e.stopEvents(t); len(evs) != 1 {
		t.Errorf("stop events = %d, want 1", len(evs))
	}
}

// TestStopTaskRefusesBriefTask: a working brief-writing task is refused by its
// stored kind even when its pid is listed as an anjir2 run that started inside
// the start tolerance, the worst case of a reused pid: nothing is signalled and
// no event is written.
func TestStopTaskRefusesBriefTask(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	if err := e.ledger.SetTaskRequest(e.id, `{"kind":"brief-write","mode":"new","out":"/x/out.md"}`, ""); err != nil {
		t.Fatal(err)
	}
	// Started at the test clock's now: after the task row, inside the tolerance.
	e.procs[0].Elapsed = 0
	err := e.stop(t)
	want := `stop: T-1 is a brief-writing task; it has no stop: end the call with Ctrl-C in its terminal, or close a task its client left with anjir2 close T-1 "<reason>"`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if len(e.signals) != 0 || len(e.events(t)) != 0 {
		t.Fatalf("signals %v, events %+v; want none", e.signals, e.events(t))
	}
}

func TestStopTaskFinishedNothingToStop(t *testing.T) {
	for _, status := range []string{"done", "stopped", "closed"} {
		t.Run(status, func(t *testing.T) {
			e := newTaskStopEnv(t)
			if err := e.ledger.SetStatus(e.id, status); err != nil {
				t.Fatal(err)
			}
			if err := e.stop(t); err != nil {
				t.Fatal(err)
			}
			if len(e.signals) != 0 {
				t.Errorf("signals = %v, want none", e.signals)
			}
			if got, want := e.out.String(), fmt.Sprintf("anjir2: %s is %s: nothing to stop\n", e.id, status); got != want {
				t.Errorf("out = %q, want %q", got, want)
			}
			if evs := e.stopEvents(t); len(evs) != 0 {
				t.Errorf("stop events = %d, want none", len(evs))
			}
		})
	}
}

func TestStopTaskNoClientPIDRefuses(t *testing.T) {
	e := newTaskStopEnv(t)
	if err := e.ledger.SetStatus(e.id, "working"); err != nil {
		t.Fatal(err)
	}
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), "has no client pid recorded") {
		t.Fatalf("error = %v, want the no-client-pid refusal", err)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals = %v, want none", e.signals)
	}
	if evs := e.stopEvents(t); len(evs) != 0 {
		t.Errorf("stop events = %d, want none", len(evs))
	}
}

func TestStopTaskRefusesForeignProcess(t *testing.T) {
	cases := []struct {
		name  string
		procs []proc.Proc
	}{
		{"not listed", nil},
		{"another program", []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: "/usr/bin/python3 worker.py"}}},
		{"anjir2 board", []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: "/usr/local/bin/anjir2 board"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTaskStopEnv(t)
			e.workingClient(t)
			e.procs = tc.procs
			err := e.stop(t)
			if err == nil || !strings.Contains(err.Error(), "not signalled") {
				t.Fatalf("error = %v, want a refusal ending in not signalled", err)
			}
			if len(e.signals) != 0 {
				t.Errorf("signals = %v, want none", e.signals)
			}
			if evs := e.stopEvents(t); len(evs) != 0 {
				t.Errorf("stop events = %d, want none", len(evs))
			}
		})
	}
}

func TestStopTaskRefusesReusedPID(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	e.procs = []proc.Proc{{PID: 1234, Elapsed: 0, Command: "/usr/local/bin/anjir2 run --repo " + e.repo}}
	e.now = time.Now().Add(time.Hour)
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), "reused pid") {
		t.Fatalf("error = %v, want the reused-pid refusal", err)
	}
	if !strings.Contains(err.Error(), "anjir2 run") {
		t.Errorf("error = %v, want the command line named", err)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals = %v, want none", e.signals)
	}
	if evs := e.stopEvents(t); len(evs) != 0 {
		t.Errorf("stop events = %d, want none", len(evs))
	}
}

func TestStopTaskSignalsContinueClient(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	if err := e.ledger.AddEvent(e.id, "dispatch", "continue: at review after an outside stop (1 of 3)"); err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	e.setTaskTimes(t, created, created.Add(10*time.Second))
	e.now = created.Add(7 * time.Second)
	e.procs = []proc.Proc{{PID: 1234, Elapsed: 0, Command: "/usr/local/bin/anjir2 continue --repo " + e.repo}}
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if len(e.signals) != 1 || !strings.Contains(e.signals[0], "1234") || !strings.Contains(e.signals[0], "terminated") {
		t.Fatalf("signals = %v, want one SIGTERM to 1234", e.signals)
	}
}

func TestStopTaskRefusesContinueStartWithoutDispatch(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	e.setTaskTimes(t, created, time.Time{})
	e.now = created.Add(7 * time.Second)
	e.procs = []proc.Proc{{PID: 1234, Elapsed: 0, Command: "/usr/local/bin/anjir2 continue --repo " + e.repo}}
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), "reused pid") || !strings.Contains(err.Error(), "not signalled") {
		t.Fatalf("error = %v, want the reused-pid refusal ending in not signalled", err)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals = %v, want none", e.signals)
	}
	if evs := e.stopEvents(t); len(evs) != 0 {
		t.Errorf("stop events = %d, want none", len(evs))
	}
}

// setTaskTimes stamps the task row and its dispatch event from fixed times, so
// a test never depends on the real clock. A zero dispatch leaves events alone.
func (e *taskStopEnv) setTaskTimes(t *testing.T, created, dispatch time.Time) {
	t.Helper()
	raw, err := sql.Open("sqlite", filepath.Join(e.repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec("UPDATE tasks SET created_at = ? WHERE id = ?", created.Format(time.RFC3339), e.id); err != nil {
		t.Fatal(err)
	}
	if dispatch.IsZero() {
		return
	}
	if _, err := raw.Exec("UPDATE events SET time = ? WHERE task = ? AND kind = 'dispatch'", dispatch.Format(time.RFC3339), e.id); err != nil {
		t.Fatal(err)
	}
}

func TestStopTaskSignalError(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	e.onSignal = func(int, os.Signal) error { return errors.New("no such process") }
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), "no such process") {
		t.Fatalf("error = %v, want the signal error", err)
	}
	evs := e.stopEvents(t)
	if len(evs) != 2 {
		t.Fatalf("stop events = %d, want 2", len(evs))
	}
	if !strings.Contains(evs[1].Line, "not sent to pid 1234") {
		t.Errorf("second stop event = %q", evs[1].Line)
	}
}

func TestStopTaskClientGoneStillWorking(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	e.onSignal = func(int, os.Signal) error {
		e.procs = nil
		return nil
	}
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), "did not finish its stop; run anjir2 stop T-1 again to record it") {
		t.Fatalf("error = %v, want the did-not-finish error", err)
	}
}

func TestStopTaskTimeout(t *testing.T) {
	cases := []struct {
		name    string
		poll    time.Duration
		timeout time.Duration
	}{
		{"poll shorter than timeout", time.Millisecond, 50 * time.Millisecond},
		{"poll longer than timeout", 150 * time.Millisecond, 5 * time.Millisecond},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTaskStopEnv(t)
			e.workingClient(t)
			e.onSignal = func(int, os.Signal) error { return nil }
			o := e.opts()
			o.Poll = tc.poll
			o.Timeout = tc.timeout
			calls := 0
			o.List = func(ctx context.Context) ([]proc.Proc, error) {
				calls++
				if calls > 1 {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("post-signal process list has no deadline")
					}
				}
				return e.procs, nil
			}
			err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o)
			if err == nil || !strings.Contains(err.Error(), "still working after") {
				t.Fatalf("error = %v, want the timeout error", err)
			}
		})
	}
}

// goneClient makes the task a review task whose client pid 1234 is missing from
// a process list that lists another process, with a running brief-reviewer run
// (GitHub #41).
func (e *taskStopEnv) goneClient(t *testing.T) int64 {
	t.Helper()
	e.workingClient(t)
	if err := e.ledger.SetStatus(e.id, "review"); err != nil {
		t.Fatal(err)
	}
	run, err := e.ledger.StartRun(e.id, "brief-reviewer", "pi", "m1", "p9", "")
	if err != nil {
		t.Fatal(err)
	}
	e.procs = []proc.Proc{{PID: 1, Elapsed: time.Hour, Command: "/sbin/launchd"}}
	return run
}

// TestStopTaskGoneClientRecordsStop: a stop of a review task whose client pid is
// gone signals nothing, records what a flow stop records and drops the apply
// lock the gone client held for the task. A continue then plans the brief round
// after an outside stop and refuses any other stop, as on every stopped task,
// and the task can be closed (GitHub #40, #41).
func TestStopTaskGoneClientRecordsStop(t *testing.T) {
	for _, outside := range []bool{false, true} {
		t.Run(fmt.Sprint("outside=", outside), func(t *testing.T) {
			e := newTaskStopEnv(t)
			run := e.goneClient(t)
			if err := e.ledger.SetSetting(ledger.RunClaudeHomeKey(run), "/profiles/gone"); err != nil {
				t.Fatal(err)
			}
			wt := t.TempDir()
			if err := e.ledger.SetTaskRequest(e.id, "{}", wt); err != nil {
				t.Fatal(err)
			}
			if ok, err := e.ledger.Claim(applyLockSettingKey, e.id, time.Hour); err != nil || !ok {
				t.Fatalf("apply lock claim = %v, %v", ok, err)
			}
			o := e.opts()
			o.Outside = outside
			if err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o); err != nil {
				t.Fatal(err)
			}
			if len(e.signals) != 0 {
				t.Errorf("signals = %v, want none", e.signals)
			}
			if got, want := e.out.String(), "anjir2: stopped T-1 (client pid 1234 was gone; nothing signalled)\n"; got != want {
				t.Errorf("out = %q, want %q", got, want)
			}
			// WATCHHOME, D-2813: the gone-client stop ends the run through
			// Ledger.EndRun, which clears the run's home record too.
			if _, ok, err := e.ledger.Setting(ledger.RunClaudeHomeKey(run)); err != nil || ok {
				t.Errorf("the gone-client stop left the run home record: ok %v err %v", ok, err)
			}
			stop, cause := "stop: client pid 1234 is gone: user asked", "unset"
			if outside {
				stop, cause = "stop (outside): client pid 1234 is gone: user asked", "outside"
			}
			events := e.events(t)
			var got []string
			for _, ev := range events {
				got = append(got, ev.Kind+" "+ev.Line)
			}
			want := []string{"stop " + stop, "cause " + cause, "escalate the client is gone: user asked; worktree kept at " + wt}
			if strings.Join(got, "\n") != strings.Join(want, "\n") {
				t.Errorf("events =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
			runs, err := e.ledger.Runs(e.id)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 1 || runs[0].ID != run || runs[0].Status != "stopped" || runs[0].Reason.String != "client gone" {
				t.Errorf("runs = %+v, want run %d stopped with reason client gone", runs, run)
			}
			if pid, _, err := e.ledger.ClientPID(e.id); err != nil || pid != os.Getpid() {
				t.Errorf("client pid = %d, %v, want this process %d", pid, err, os.Getpid())
			}
			if v, ok, err := e.ledger.Setting(applyLockSettingKey); err != nil || ok {
				t.Errorf("apply lock = %q, %v, %v, want released", v, ok, err)
			}
			task, err := e.ledger.Task(e.id)
			if err != nil || task.Status != "stopped" {
				t.Fatalf("task = %+v, %v, want stopped", task, err)
			}
			plan := flow.PlanContinue(flow.ContinueInput{Task: task, HasRequest: true, Worktree: wt, Events: events,
				Runs: runs, WorktreeExists: true, WorktreeClean: true, TipOnBase: true})
			wantPlan := flow.ContinuePlan{Reason: "the last stop was not an outside cause (cause: unset)"}
			if outside {
				wantPlan = flow.ContinuePlan{Next: flow.NextBrief}
			}
			if plan.Next != wantPlan.Next || plan.Reason != wantPlan.Reason || plan.AfterCrash || plan.ApplyCrash {
				t.Errorf("continue plan = %+v, want %+v", plan, wantPlan)
			}
			if err := e.ledger.CloseTask(e.id, "replaced"); err != nil {
				t.Errorf("close after the stop: %v", err)
			}
		})
	}
}

// TestStopTaskGoneClientClosedMeanwhile: the claim compares the pid only, so a
// close of the open task before it still lets it win; the status read after the
// claim then refuses, and the stop writes no event, run or status.
func TestStopTaskGoneClientClosedMeanwhile(t *testing.T) {
	e := newTaskStopEnv(t)
	run := e.goneClient(t)
	if err := e.ledger.SetStatus(e.id, "open"); err != nil {
		t.Fatal(err)
	}
	o := e.opts()
	o.List = func(context.Context) ([]proc.Proc, error) {
		if err := e.ledger.CloseTask(e.id, "by hand"); err != nil {
			t.Fatal(err)
		}
		return e.procs, nil
	}
	err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o)
	if want := "stop: client pid 1234 is gone but T-1 is now closed: no stop recorded"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if evs := e.events(t); len(evs) != 1 || evs[0].Kind != "close" {
		t.Errorf("events = %+v, want only the close", evs)
	}
	if runs, err := e.ledger.Runs(e.id); err != nil || len(runs) != 1 || runs[0].ID != run || runs[0].Status != "running" {
		t.Errorf("runs = %+v, %v, want run %d still running", runs, err, run)
	}
	if task, err := e.ledger.Task(e.id); err != nil || task.Status != "closed" {
		t.Errorf("task = %+v, %v, want closed", task, err)
	}
}

// TestStopTaskGoneClientLosesClaim: when another client claims the task between
// the pid read and the stop's claim, the stop writes nothing.
func TestStopTaskGoneClientLosesClaim(t *testing.T) {
	e := newTaskStopEnv(t)
	e.goneClient(t)
	o := e.opts()
	o.List = func(context.Context) ([]proc.Proc, error) {
		if err := e.ledger.SetClientPID(e.id, 555); err != nil {
			t.Fatal(err)
		}
		return e.procs, nil
	}
	err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o)
	if want := "stop: client pid 1234 is gone but another client took T-1 first: nothing written"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if evs := e.events(t); len(evs) != 0 {
		t.Errorf("events = %+v, want none", evs)
	}
	if task, err := e.ledger.Task(e.id); err != nil || task.Status != "review" {
		t.Errorf("task = %+v, %v, want review", task, err)
	}
}

// TestCheckStopProcWindows checks the stop identity check with the Windows
// reading: a quoted program path and a quoted --repo folder with a space are
// accepted, near misses and a command word not second are refused, and the
// Unix reading of the same quoted line refuses it.
func TestCheckStopProcWindows(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo dir")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	quoted := `"C:\Program Files\x\anjir2.exe" run --repo "` + repo + `"`
	cases := []struct {
		name    string
		command string
		reading cmdline.Reading
		wantErr bool
	}{
		{"quoted program with space", quoted, cmdline.Windows, false},
		{"plain program continue", `anjir2.exe continue --repo "` + repo + `"`, cmdline.Windows, false},
		{"plain program resume", `anjir2.exe resume --repo "` + repo + `"`, cmdline.Windows, false},
		{"upper case program", `ANJIR2.EXE run --repo "` + repo + `"`, cmdline.Windows, false},
		{"unix reading of quoted program", quoted, cmdline.Unix, true},
		{"near name", `"C:\Program Files\x\anjir2-old.exe" run --repo "` + repo + `"`, cmdline.Windows, true},
		{"contained name", `C:\x\notanjir2.exe run --repo "` + repo + `"`, cmdline.Windows, true},
		{"command word not second", `anjir2.exe -x run`, cmdline.Windows, true},
		{"wrong command word", `anjir2.exe board --repo "` + repo + `"`, cmdline.Windows, true},
		{"command word case counts", `anjir2.exe RUN`, cmdline.Windows, true},
		{"unterminated quote", `anjir2.exe run --repo "` + repo, cmdline.Windows, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			procs := []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: tc.command}}
			err := checkStopProcReading(procs, 1234, now, now, tc.reading)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "not signalled") {
					t.Fatalf("err = %v, want a refusal ending in not signalled", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("err = %v, want accepted", err)
			}
		})
	}
}

// TestStopTaskEmptyProcessListRefuses: an empty process list proves no client
// gone, so the stop refuses as before and writes nothing.
func TestStopTaskEmptyProcessListRefuses(t *testing.T) {
	e := newTaskStopEnv(t)
	e.goneClient(t)
	e.procs = nil
	err := e.stop(t)
	if want := "stop: client pid 1234 is not in the process list: not signalled"; err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if evs := e.events(t); len(evs) != 0 {
		t.Errorf("events = %+v, want none", evs)
	}
}
