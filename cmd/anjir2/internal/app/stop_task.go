package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/proccheck"
	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/cmdline"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/stopreq"
)

// TaskStopOpts is the injectable part of StopTask. Zero fields mean the real
// thing, except Out, which must be set.
type TaskStopOpts struct {
	// Out receives the one status line of a stop that is not an error.
	Out io.Writer
	// Outside marks a stop that is not the work's fault: the client records
	// cause outside, so anjir2 continue can pick the task up.
	Outside bool
	// List returns the process list; nil means the real one through loop.ProcessList.
	List func(ctx context.Context) ([]proc.Proc, error)
	// Signal sends sig to pid; nil means the real signal.
	Signal func(pid int, sig os.Signal) error
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Poll and Timeout bound the wait after the signal; zero means 200ms and 60s.
	Poll, Timeout time.Duration
}

// StopTask stops a running task by sending the stop request to the client pid
// recorded in its ledger row. The pid is checked against one process list
// first: it must be listed, run the anjir2 binary with run, continue or resume
// as its first argument, and have started no later than the task's client was
// recorded. Any failed check signals nothing and writes nothing. On success it
// writes a stop event with the reason, sends the stop request once, and waits a
// bounded time for the task to leave open, working or review. It never sends
// any other signal. A brief-writing task that is open, working or review is
// refused by its stored kind before its pid is read, and nothing is signalled
// or written. With
// Outside the stop event starts with flow.StopOutsidePrefix, so the flow records
// the stop as an outside cause. A client pid missing from a process list that
// lists other processes is a gone client: its stop is recorded without a signal
// (stopGoneClient). A stopped task signals nothing; its running hand runs, if
// any, end as stopped (endStoppedHandRuns).
func (a *App) StopTask(ctx context.Context, repo, id, reason string, o TaskStopOpts) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("stop: reason is empty")
	}
	if strings.TrimSpace(id) == "" {
		return errors.New("stop: task id is empty")
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	defer l.Close()

	task, err := l.Task(id)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	switch task.Status {
	case "stopped":
		return endStoppedHandRuns(l, id, o.Out)
	case "done", "closed":
		fmt.Fprintf(o.Out, "anjir2: %s is %s: nothing to stop\n", id, task.Status)
		return nil
	case "open", "working", "review":
	default:
		return fmt.Errorf("stop: %s has status %q: nothing signalled", id, task.Status)
	}
	// A brief-writing call is never signalled: its pid is only its detached
	// start's registration, and a pid reused by a run would pass the checks.
	if _, brief, err := briefwrite.TaskOut(l, id); err != nil {
		return fmt.Errorf("stop: %w", err)
	} else if brief {
		return fmt.Errorf("stop: %s is a brief-writing task; it has no stop: end the call with Ctrl-C in its terminal, or close a task its client left with anjir2 close %s \"<reason>\"", id, id)
	}

	pid, ok, err := l.ClientPID(id)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if !ok {
		return fmt.Errorf("stop: %s has no client pid recorded (older ledger or never run): nothing signalled", id)
	}

	ref, err := stopReference(l, task)
	if err != nil {
		return err
	}

	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	list := o.List
	if list == nil {
		list = loop.ProcessList
	}
	procs, err := list(ctx)
	if err != nil {
		return fmt.Errorf("stop: process list: %w", err)
	}
	if len(procs) > 0 && !proccheck.Listed(procs, pid) {
		return stopGoneClient(l, id, pid, reason, o)
	}
	if err := checkStopProc(procs, pid, ref, now()); err != nil {
		return err
	}

	word := stopreq.Word(runtime.GOOS, "SIGTERM")
	line := fmt.Sprintf("%s to client pid %d: %s", word, pid, reason)
	if o.Outside {
		line = flow.StopOutsidePrefix + line
	} else {
		line = "stop: " + line
	}
	if err := l.AddEvent(id, "stop", line); err != nil {
		return fmt.Errorf("stop: %w", err)
	}

	signal := o.Signal
	if signal == nil {
		signal = stopreq.Send
	}
	if err := signal(pid, syscall.SIGTERM); err != nil {
		_ = l.AddEvent(id, "stop", fmt.Sprintf("stop: not sent to pid %d: %v", pid, err))
		return fmt.Errorf("stop: signal pid %d: %w", pid, err)
	}

	poll, timeout := o.Poll, o.Timeout
	if poll <= 0 {
		poll = 200 * time.Millisecond
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		select {
		case <-waitCtx.Done():
		case <-time.After(poll):
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("stop: cancelled while waiting for pid %d: %w", pid, err)
		}
		cur, err := l.Task(id)
		if err != nil {
			return fmt.Errorf("stop: %w", err)
		}
		if !stoppableStatus(cur.Status) {
			fmt.Fprintf(o.Out, "anjir2: stopped %s (status %s)\n", id, cur.Status)
			return nil
		}
		if procs, err := list(waitCtx); err == nil && !proccheck.Listed(procs, pid) {
			return fmt.Errorf("stop: client pid %d exited but %s is still %s: the client did not finish its stop; run anjir2 stop %s again to record it", pid, id, cur.Status, id)
		}
		if waitCtx.Err() != nil {
			return fmt.Errorf("stop: sent %s to pid %d but %s is still %s after %s", word, pid, id, cur.Status, timeout)
		}
	}
}

// stoppableStatus reports whether a task in status can still be stopped.
func stoppableStatus(status string) bool {
	return status == "open" || status == "working" || status == "review"
}

// stopReference is the newest of the task's creation time and the time of every
// dispatch event that records a continue or resume client.
func stopReference(l *ledger.Ledger, task ledger.Task) (time.Time, error) {
	ref, err := time.Parse(time.RFC3339, task.CreatedAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("stop: task created time %q: %w", task.CreatedAt, err)
	}
	events, err := l.Events(task.ID)
	if err != nil {
		return time.Time{}, fmt.Errorf("stop: %w", err)
	}
	for _, e := range events {
		if e.Kind != "dispatch" {
			continue
		}
		if !strings.HasPrefix(e.Line, "continue:") && !strings.HasPrefix(e.Line, "resume:") {
			continue
		}
		t, err := time.Parse(time.RFC3339, e.Time)
		if err != nil {
			return time.Time{}, fmt.Errorf("stop: dispatch time %q: %w", e.Time, err)
		}
		if t.After(ref) {
			ref = t
		}
	}
	return ref, nil
}

// stopGoneClient records the stop of a task whose client pid is gone (GitHub
// #40, #41), signalling nothing. It first moves the stored client pid from the
// gone one to this process, the compare-and-swap a resume or continue takes, so
// when one of them took the task first nothing is written. That claim compares
// the pid only, and a close does not change the pid, so the status is read
// again after it.
func stopGoneClient(l *ledger.Ledger, id string, pid int, reason string, o TaskStopOpts) error {
	won, err := l.ClaimClientPID(id, pid, os.Getpid())
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if !won {
		return fmt.Errorf("stop: client pid %d is gone but another client took %s first: nothing written", pid, id)
	}
	task, err := l.Task(id)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	switch task.Status {
	case "open", "working", "review":
	default:
		return fmt.Errorf("stop: client pid %d is gone but %s is now %s: no stop recorded", pid, id, task.Status)
	}
	stop, cause := fmt.Sprintf("client pid %d is gone: %s", pid, reason), "unset"
	if o.Outside {
		stop, cause = flow.StopOutsidePrefix+stop, "outside"
	} else {
		stop = "stop: " + stop
	}
	line := "the client is gone: " + reason
	if _, wt, _, err := l.TaskRequest(id); err == nil && wt != "" {
		if _, err := os.Stat(wt); err == nil {
			line = fmt.Sprintf("%s; worktree kept at %s", line, wt)
		}
	}
	for _, ev := range [][2]string{{"stop", stop}, {"cause", cause}, {"escalate", line}} {
		if err := l.AddEvent(id, ev[0], ev[1]); err != nil {
			return fmt.Errorf("stop: %w", err)
		}
	}
	runs, err := l.Runs(id)
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	for _, r := range runs {
		if r.Status == "running" {
			if err := l.EndRun(r.ID, "stopped", "client gone"); err != nil {
				return fmt.Errorf("stop: %w", err)
			}
		}
	}
	// Only the task's own client takes the apply lock for it, and that client
	// is gone: a continue of the stopped task no longer drops it as a crash.
	_, _ = l.ReleaseClaim(applyLockSettingKey, id)
	if err := l.SetStatus(id, "stopped"); err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	fmt.Fprintf(o.Out, "anjir2: stopped %s (client pid %d was gone; nothing signalled)\n", id, pid)
	return nil
}

// checkStopProc is the identity check of the task's client pid. The pid is
// looked up by number only.
func checkStopProc(procs []proc.Proc, pid int, ref, now time.Time) error {
	return checkStopProcReading(procs, pid, ref, now, cmdline.System())
}

// checkStopProcReading is checkStopProc with an explicit command-line reading,
// so tests can pass the Windows reading anywhere.
func checkStopProcReading(procs []proc.Proc, pid int, ref, now time.Time, reading cmdline.Reading) error {
	var p *proc.Proc
	for i := range procs {
		if procs[i].PID == pid {
			p = &procs[i]
			break
		}
	}
	if p == nil {
		return fmt.Errorf("stop: client pid %d is not in the process list: not signalled", pid)
	}
	refuse := func(why string) error {
		return fmt.Errorf("stop: client pid %d but %s: not signalled", pid, why)
	}
	words, err := cmdline.Words(reading, p.Command)
	if err != nil || len(words) < 2 || cmdline.ProgramName(reading, words[0]) != "anjir2" ||
		(words[1] != "run" && words[1] != "continue" && words[1] != "resume") {
		return refuse(fmt.Sprintf("its command line is %q", proccheck.Cut(p.Command, proccheck.CommandCut)))
	}
	if started := now.Add(-p.Elapsed); started.After(ref.Add(proccheck.StartTolerance)) {
		return refuse(fmt.Sprintf("it started after the task's client was recorded (a reused pid); its command line is %q", proccheck.Cut(p.Command, proccheck.CommandCut)))
	}
	return nil
}

// endStoppedHandRuns ends the running hand runs of a stopped task: a hand run
// whose seat died stays running and blocks continue (GitHub #10).
func endStoppedHandRuns(l *ledger.Ledger, id string, out io.Writer) error {
	panes, err := l.EndHandRuns(id, "", "stopped")
	if err != nil {
		return fmt.Errorf("stop: %w", err)
	}
	if len(panes) == 0 {
		fmt.Fprintf(out, "anjir2: %s is stopped: nothing to stop\n", id)
		return nil
	}
	names := make([]string, len(panes))
	for i, p := range panes {
		names[i] = p
		if p == "" {
			names[i] = "none"
		}
	}
	fmt.Fprintf(out, "anjir2: %s is stopped: ended %d hand run(s) as stopped (panes: %s); the task stays stopped\n",
		id, len(panes), strings.Join(names, ", "))
	return nil
}
