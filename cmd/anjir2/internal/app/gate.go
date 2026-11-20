package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/push"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// gateLost is the derived status of a running row whose process is gone.
const gateLost = "lost"

// gateRowEnv carries the claimed gate row id from the starter to its child.
const gateRowEnv = "ANJIR_GATE_ROW"

// GateStarter starts the detached gate process and returns its pid. The real
// one execs the binary; tests inject a fake that records the start.
type GateStarter interface {
	StartGate(StartSpec) (int, error)
}

// ExecGateStarter is the real gate starter: the same detached process as the
// watchdog's starter, with the child's pid returned for the ledger row.
type ExecGateStarter struct{}

// StartGate starts the process of spec and returns its pid without waiting.
func (ExecGateStarter) StartGate(spec StartSpec) (int, error) {
	if err := guardProcessStart(); err != nil {
		return 0, err
	}
	cmd, log, err := startCommand(spec)
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		log.Close()
		return 0, fmt.Errorf("start gate: %w", err)
	}
	pid := cmd.Process.Pid
	go func() {
		_ = cmd.Wait()
		_ = log.Close()
	}()
	return pid, nil
}

// gateStarter is the injected starter, or the real one.
func (a *App) gateStarter() GateStarter {
	if a.opts.GateStarter != nil {
		return a.opts.GateStarter
	}
	return ExecGateStarter{}
}

// gateAlive reports whether pid names a live process: the injected Alive seam
// when a test sets one, the kernel check otherwise.
func (a *App) gateAlive(pid int) bool {
	if a.opts.Alive != nil {
		return a.opts.Alive(pid)
	}
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// gateStatus is the stored status of g, with a running row whose pid is gone
// read as lost.
func (a *App) gateStatus(g ledger.Gate) string {
	if g.Status == ledger.GateRunning && !a.gateAlive(g.Pid) {
		return gateLost
	}
	return g.Status
}

// gateShortSHA is the first seven characters of sha, or all of a short sha.
func gateShortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// gateLogPath returns the absolute path of the gate log of sha7, under the
// user's home and never inside the repository.
func gateLogPath(repo, sha7 string) (string, error) {
	dir, err := repoLogPath(repo, "gates")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, sha7+".log"), nil
}

// Gate claims one row for the base tip, starts its background run and returns
// the one line that says what it did.
func (a *App) Gate(repo string, again bool) (string, error) {
	if err := guardRepo(repo); err != nil {
		return "", err
	}
	p, err := config.Load(repo)
	if err != nil {
		return "", err
	}
	if p.Gate.Command == "" {
		return "", errors.New("no [gate] command in project.toml")
	}
	current, err := gitx.CurrentBranch(repo)
	if err != nil {
		return "", fmt.Errorf("gate: %w", err)
	}
	base := p.BaseBranch
	if base == "" {
		base = current
	}
	if err := push.RequireMainWorktree(repo); err != nil {
		return "", err
	}
	if err := push.Preconditions(repo, base, current); err != nil {
		return "", err
	}
	head, err := gitx.Head(repo, base)
	if err != nil {
		return "", fmt.Errorf("gate: %w", err)
	}
	sha7 := gateShortSHA(head)

	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	if latest, found, err := l.LatestGate(head); err != nil {
		return "", err
	} else if found {
		switch a.gateStatus(latest) {
		case ledger.GateRunning:
			return fmt.Sprintf("gate %s is running since %s", sha7, latest.StartedAt.Local().Format("15:04")), nil
		case ledger.GatePass:
			if !again {
				return fmt.Sprintf("gate %s passed at %s", sha7, latest.EndedAt.Local().Format("15:04")), nil
			}
		case gateLost:
			if err := l.EndGate(latest.ID, ledger.GateFail, fmt.Sprintf("lost: pid %d gone", latest.Pid)); err != nil {
				return "", err
			}
		}
	}

	id, err := l.StartGate(head, os.Getpid())
	if err != nil {
		if errors.Is(err, ledger.ErrGateRunning) {
			return a.gateRunningLine(l, head, sha7)
		}
		return "", err
	}

	logPath, err := gateLogPath(repo, sha7)
	if err != nil {
		_ = l.EndGate(id, ledger.GateFail, "start: log path")
		return "", fmt.Errorf("gate: log path: %w", err)
	}
	exe, err := os.Executable()
	if err != nil {
		_ = l.EndGate(id, ledger.GateFail, "start: find executable")
		return "", fmt.Errorf("gate: find executable: %w", err)
	}
	env := append(os.Environ(), fmt.Sprintf("%s=%d", gateRowEnv, id))
	pid, err := a.gateStarter().StartGate(StartSpec{
		Argv: []string{exe, "gate", "--run", head},
		Dir:  repo,
		Env:  env,
		Log:  logPath,
	})
	if err != nil {
		_ = l.EndGate(id, ledger.GateFail, fmt.Sprintf("start: %v", err))
		return "", fmt.Errorf("gate: %w", err)
	}
	_ = l.TakeGate(id, pid)
	return fmt.Sprintf("gate %s started (log %s)", sha7, logPath), nil
}

// gateRunningLine reads the claimed row again for its start time.
func (a *App) gateRunningLine(l *ledger.Ledger, sha, sha7 string) (string, error) {
	latest, ok, err := l.LatestGate(sha)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("gate: the running row is gone")
	}
	return fmt.Sprintf("gate %s is running since %s", sha7, latest.StartedAt.Local().Format("15:04")), nil
}

// Gates returns the recorded gate runs, oldest first, with a running row whose
// pid is gone read as lost. It reads the ledger read-only and creates nothing.
func (a *App) Gates(repo string) ([]ledger.Gate, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return []ledger.Gate{}, nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer l.Close()
	gates, err := l.Gates()
	if err != nil {
		return nil, err
	}
	for i := range gates {
		gates[i].Status = a.gateStatus(gates[i])
	}
	return gates, nil
}
