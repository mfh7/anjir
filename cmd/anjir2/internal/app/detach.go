package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// This file starts the detached child of `run --detach` and `continue
// --detach`: the same command as the one the user typed, started in its own
// session, with the parent waiting only until the child has registered or
// claimed its task. The child then runs the ordinary flow; the parent never
// kills it. On Windows detachedAttr gives the child a console of its own
// without a window, so closing the console of the pane does not end it.

// DetachStarter starts the detached child of a --detach command. The real
// starter execs the process; tests inject a fake that records the start.
type DetachStarter interface {
	StartDetached(spec StartSpec) (DetachedChild, error)
}

// DetachedChild is a started child. ExitCode is read only after Done is
// closed.
type DetachedChild interface {
	Pid() int
	Done() <-chan struct{}
	ExitCode() int
}

// ChildExitError carries the exit code of a detached child that stopped
// before it registered its task. The parent returns that code, so a refusal
// with --detach looks the same as one without it.
type ChildExitError struct{ Code int }

// Error names the code the child exited with.
func (e *ChildExitError) Error() string { return fmt.Sprintf("exit code %d", e.Code) }

// ExecDetachStarter is the real starter: os/exec, detached from the run's
// terminal and session, with its output in the log file.
type ExecDetachStarter struct{}

// StartDetached starts the process of spec and returns without waiting for it.
// A goroutine reaps the child, records its exit code and closes Done.
func (ExecDetachStarter) StartDetached(spec StartSpec) (DetachedChild, error) {
	if err := guardProcessStart(); err != nil {
		return nil, err
	}
	cmd, log, err := startCommand(spec)
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		log.Close()
		return nil, fmt.Errorf("start detached: %w", err)
	}
	child := &execDetachedChild{pid: cmd.Process.Pid, done: make(chan struct{})}
	go func() {
		if err := cmd.Wait(); err != nil {
			child.code = 1
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				child.code = exit.ExitCode()
			}
		}
		// A code below 1 (a signal gives -1) is a failure like any other.
		if child.code < 1 {
			child.code = 1
		}
		_ = log.Close()
		close(child.done)
	}()
	return child, nil
}

// execDetachedChild is the child ExecDetachStarter started. code is written
// once, before done is closed, so a reader of Done sees it.
type execDetachedChild struct {
	pid  int
	done chan struct{}
	code int
}

// Pid is the child's process id.
func (c *execDetachedChild) Pid() int { return c.pid }

// Done is closed when the child exits.
func (c *execDetachedChild) Done() <-chan struct{} { return c.done }

// ExitCode is the child's exit code; 1 when it failed or was killed.
func (c *execDetachedChild) ExitCode() int { return c.code }

// detachStarter is the injected starter, or the real one.
func (a *App) detachStarter() DetachStarter {
	if a.opts.DetachStarter != nil {
		return a.opts.DetachStarter
	}
	return ExecDetachStarter{}
}

// detachRegistration reports the task the child of pid registered, if any.
type detachRegistration func(pid int) (string, bool, error)

// DetachRun starts argv detached in repo and waits until the child has
// registered a new task with its pid. It prints the log the child wrote so
// far, then the task id on stdout and one line on stderr, and returns without
// waiting for the child. A child that stops before registering returns its
// exit code as a ChildExitError.
func (a *App) DetachRun(ctx context.Context, repo string, argv []string, stdout, stderr io.Writer) error {
	// Refuse a held run in apply mode before the ledger opens or a child starts.
	if slices.Contains(argv, "--hold=true") || slices.Contains(argv, "--hold") {
		p, err := config.Load(repo)
		if err != nil {
			return err
		}
		if p.Land.Mode == config.LandApply {
			return errors.New(flow.HoldInApplyRefusal)
		}
	}
	// The identity refusal comes here, before the ledger opens and before any
	// child starts; a brief-only run (childArgv's "--brief-only=true") commits nothing.
	if !slices.Contains(argv, "--brief-only=true") {
		if err := checkGitIdentity(repo); err != nil {
			return err
		}
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	known, err := taskIDs(l)
	if err != nil {
		return err
	}
	return a.detachStart(ctx, repo, repo, "run", "runs", argv, stdout, stderr,
		func(pid int) (string, bool, error) {
			return findRegisteredTask(l, known, pid)
		})
}

// DetachContinue starts argv detached in repo and waits until the child has
// claimed the task with its pid. It prints the log the child wrote so far,
// then the task id on stdout and one line on stderr, and returns without
// waiting for the child. A child that refuses before the claim returns its
// exit code as a ChildExitError.
func (a *App) DetachContinue(ctx context.Context, repo, id string, argv []string, stdout, stderr io.Writer) error {
	// continue refuses --dry-run with --detach, so a detached continue always commits.
	if err := checkGitIdentity(repo); err != nil {
		return err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	return a.detachStart(ctx, repo, repo, "continue", "continues", argv, stdout, stderr,
		func(pid int) (string, bool, error) {
			got, ok, err := l.ClientPID(id)
			if err != nil {
				return "", false, err
			}
			if ok && got == pid {
				return id, true, nil
			}
			return "", false, nil
		})
}

// detachStart runs the start and wait a detached command needs. The child
// starts in dir. name and verb only shape the messages ("run", "runs").
func (a *App) detachStart(ctx context.Context, repo, dir, name, verb string, argv []string, stdout, stderr io.Writer, registered detachRegistration) error {
	logPath, err := detachLogPath(repo)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("detach: find executable: %w", err)
	}
	child, err := a.detachStarter().StartDetached(StartSpec{
		Argv: append([]string{exe}, argv...),
		Dir:  dir,
		Env:  os.Environ(),
		Log:  logPath,
	})
	if err != nil {
		return err
	}
	wait := a.opts.DetachWait
	if wait <= 0 {
		wait = 30 * time.Second
	}
	poll := a.opts.DetachPoll
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}

	// report writes the registration: the log so far, the id, one line.
	report := func(id string) {
		copyLog(logPath, stderr)
		fmt.Fprintln(stdout, id)
		fmt.Fprintf(stderr, "anjir2: %s %s detached; log %s\n", id, verb, logPath)
	}

	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		if id, ok, err := registered(child.Pid()); err != nil {
			return err
		} else if ok {
			report(id)
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-child.Done():
			// A child that registered and exited inside one poll interval
			// still counts as registered: one last read decides, before its
			// exit code is reported.
			if id, ok, err := registered(child.Pid()); err != nil {
				return err
			} else if ok {
				report(id)
				return nil
			}
			copyLog(logPath, stderr)
			code := child.ExitCode()
			if code < 1 {
				code = 1
			}
			return &ChildExitError{Code: code}
		case <-deadline.C:
			copyLog(logPath, stderr)
			msg := fmt.Sprintf("anjir2: %s not registered after %s; it may still start: check anjir2 ls", name, wait)
			fmt.Fprintln(stderr, msg)
			return errors.New(msg)
		case <-ticker.C:
		}
	}
}

// detachLogPath reserves a new log file for a detached start: under the
// user's log directory, never inside the repository, a UTC stamp and a number
// that is unique within the directory.
func detachLogPath(repo string) (string, error) {
	dir, err := repoLogPath(repo, "run")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("detach log directory: %w", err)
	}
	stamp := time.Now().UTC().Format("20060102T150405Z")
	for n := 0; ; n++ {
		path := filepath.Join(dir, fmt.Sprintf("%s-%d.log", stamp, n))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return path, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("detach log: %w", err)
		}
	}
}

// taskIDs is the set of task ids in the ledger, without any ordering: the id
// is text, so its order says nothing about which task is new.
func taskIDs(l *ledger.Ledger) (map[string]bool, error) {
	tasks, err := l.Tasks()
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		known[t.ID] = true
	}
	return known, nil
}

// findRegisteredTask reports the first task that is not in known and whose
// client pid is pid: the child's own registration.
func findRegisteredTask(l *ledger.Ledger, known map[string]bool, pid int) (string, bool, error) {
	tasks, err := l.Tasks()
	if err != nil {
		return "", false, err
	}
	for _, t := range tasks {
		if known[t.ID] {
			continue
		}
		got, ok, err := l.ClientPID(t.ID)
		if err != nil {
			return "", false, err
		}
		if ok && got == pid {
			return t.ID, true, nil
		}
	}
	return "", false, nil
}

// copyLog writes the bytes the child has written so far. A log that does not
// exist yet is no error: the child may have written nothing.
func copyLog(path string, w io.Writer) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = io.Copy(w, f)
}
