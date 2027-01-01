package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// GateRun runs the project's gate command against sha in a temporary worktree,
// records the result and sends one line to the manager.
func (a *App) GateRun(repo, sha string) error {
	if err := guardRepo(repo); err != nil {
		return err
	}
	p, err := config.Load(repo)
	if err != nil {
		return err
	}
	if p.Gate.Command == "" {
		return errors.New("no [gate] command in project.toml")
	}
	sha7 := gateShortSHA(sha)
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	id, err := a.gateRow(l, sha, sha7)
	if err != nil {
		return err
	}

	logPath, err := gateLogPath(repo, sha7)
	if err != nil {
		return fmt.Errorf("gate: log path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("gate: create log directory: %w", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("gate: open log: %w", err)
	}
	defer logFile.Close()

	scratchDir, err := scratch.Create(repo, "gate-"+sha7)
	if err != nil {
		scratchDir = ""
		fmt.Fprintf(logFile, "gate: warning: no scratch dir: %v\n", err)
	}

	started := time.Now()
	dir := filepath.Join(p.WorktreesDir, "gate-"+sha7)
	branch := "anjir2/gate-" + sha7
	status, reason := ledger.GatePass, ""
	if err := gitx.RemoveLandWorktree(repo, dir, branch); err != nil {
		status, reason = ledger.GateFail, fmt.Sprintf("remove the crashed gate's leftover: %v", err)
	} else if err := gitx.AddLandWorktree(repo, dir, branch, sha); err != nil {
		status, reason = ledger.GateFail, fmt.Sprintf("add the gate worktree: %v", err)
	} else {
		status, reason = a.runGateCommand(p, logFile, dir, scratchDir)
	}
	if scratchDir != "" {
		if err := scratch.Remove(repo, "gate-"+sha7); err != nil {
			fmt.Fprintf(logFile, "gate: warning: scratch dir not removed: %v\n", err)
		}
	}
	if err := gitx.RemoveLandWorktree(repo, dir, branch); err != nil {
		fmt.Fprintf(logFile, "gate: warning: worktree not removed: %v\n", err)
	}
	if status == ledger.GateFail {
		fmt.Fprintf(logFile, "gate: %s\n", reason)
	}

	if err := l.EndGate(id, status, reason); err != nil {
		return err
	}
	line := fmt.Sprintf("gate pass %s (%s)", sha7, time.Since(started).Round(time.Second))
	if status != ledger.GatePass {
		line = fmt.Sprintf("gate FAIL %s: %s (log %s)", sha7, reason, logPath)
	}
	_, _ = a.Say(context.Background(), repo, "manager", "gate", line)
	return nil
}

// gateRow takes the claimed row from the starter, retires a lost row, or
// starts a new row with this process's pid.
func (a *App) gateRow(l *ledger.Ledger, sha, sha7 string) (int64, error) {
	if id, err := strconv.ParseInt(os.Getenv(gateRowEnv), 10, 64); err == nil && id > 0 {
		latest, found, err := l.LatestGate(sha)
		if err != nil {
			return 0, err
		}
		if found && latest.ID == id && latest.Status == ledger.GateRunning {
			if err := l.TakeGate(id, os.Getpid()); err != nil {
				return 0, err
			}
			return id, nil
		}
	}
	latest, found, err := l.LatestGate(sha)
	if err != nil {
		return 0, err
	}
	if found && latest.Status == ledger.GateRunning {
		switch {
		case latest.Pid == os.Getpid():
			return latest.ID, nil
		case a.gateAlive(latest.Pid):
			return 0, fmt.Errorf("gate %s is running (pid %d)", sha7, latest.Pid)
		default:
			if err := l.EndGate(latest.ID, ledger.GateFail, fmt.Sprintf("lost: pid %d gone", latest.Pid)); err != nil {
				return 0, err
			}
		}
	}
	return l.StartGate(sha, os.Getpid())
}

// runGateCommand runs the project's command in dir under the gate timeout with
// the project's [env] table and TMPDIR set to scratchDir when there is one, and
// stops its whole process tree on timeout.
func (a *App) runGateCommand(p config.Project, log *os.File, dir, scratchDir string) (string, string) {
	timeout := a.opts.GateTimeout
	if timeout <= 0 {
		timeout = time.Duration(p.Gate.TimeoutMinutes) * time.Minute
	}
	cmd := gitx.ShellCommand(context.Background(), p.Gate.Command)
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = gateProcAttr()
	if scratchDir != "" || len(p.Env) > 0 {
		var own []string
		if scratchDir != "" {
			own = append(own, "TMPDIR="+scratchDir)
		}
		cmd.Env = p.Environ(os.Environ(), own...)
	}
	timedOut, err := runTree(cmd, timeout)
	switch {
	case timedOut:
		return ledger.GateFail, fmt.Sprintf("timeout after %s", timeout)
	case err != nil:
		return ledger.GateFail, err.Error()
	}
	return ledger.GatePass, ""
}

// runTree starts cmd and waits for it under timeout without a context.
func runTree(cmd *exec.Cmd, timeout time.Duration) (timedOut bool, err error) {
	return runTreeCtx(context.Background(), cmd, timeout)
}

// runTreeCtx starts cmd and waits for it under timeout. On timeout it stops
// the whole process tree, waits up to 5 seconds more for it to end, and reports
// timedOut with no error. On Windows the tree is the job object that
// joinGateTree puts cmd in; when no job can be made or ended, only the first
// process is killed. A canceled context stops the tree the same way and
// returns the context error. Otherwise err is the start or the exit error.
func runTreeCtx(ctx context.Context, cmd *exec.Cmd, timeout time.Duration) (timedOut bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	kill, release := joinGateTree(cmd.Process)
	defer release()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return false, err
	case <-timer.C:
		kill()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return true, nil
	case <-ctx.Done():
		kill()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
		return false, ctx.Err()
	}
}

// gateFreezeRounds bounds the stop-and-list rounds of killGateTree.
const gateFreezeRounds = 5

// gateSignals are the signals killGateTree sends; a test records them.
type gateSignals struct {
	stopGroup, killGroup func(pid int) // to the process group pid leads
	stop, kill           func(pid int) // to one process
}

// killGateTree stops the gate command's tree at its timeout, then kills it.
func killGateTree(pid int) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	freezeAndKill(ctx, pid, func(ctx context.Context) ([]proc.Proc, error) { return proc.List(ctx, proc.ExecRunner) }, realGateSignals)
}

// freezeAndKill first freezes the tree of pid with SIGSTOP: pid, its process
// group, then each descendant a listing shows, round after round until a
// listing shows no new one (at most gateFreezeRounds). A stopped process can
// neither fork nor exit, so a child forked while the group stop landed, or one
// that left the group, still hangs under a live parent and the next listing
// finds it. Then it kills the group, each descendant it stopped, deepest
// first, and pid. A listing that fails ends the freeze; the kills still run.
func freezeAndKill(ctx context.Context, pid int, list func(context.Context) ([]proc.Proc, error), sig gateSignals) {
	sig.stop(pid)
	seen := map[int]bool{}
	var stopped []int
	for range gateFreezeRounds {
		sig.stopGroup(pid)
		all, err := list(ctx)
		if err != nil {
			break
		}
		fresh := false
		for _, p := range proc.Descendants(all, pid) {
			if !seen[p.PID] {
				seen[p.PID] = true
				stopped = append(stopped, p.PID)
				sig.stop(p.PID)
				fresh = true
			}
		}
		if !fresh {
			break
		}
	}
	sig.killGroup(pid)
	for i := len(stopped) - 1; i >= 0; i-- {
		sig.kill(stopped[i])
	}
	sig.kill(pid)
}
