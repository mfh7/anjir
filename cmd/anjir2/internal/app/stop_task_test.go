package app

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if !strings.Contains(before.Line, "SIGTERM to client pid 1234") || !strings.Contains(before.Line, "user asked") {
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
	if err == nil || !strings.Contains(err.Error(), "did not finish its stop") {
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
