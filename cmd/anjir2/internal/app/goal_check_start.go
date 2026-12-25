package app

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// startGoalCheck starts one detached check of the active goal after task lands.
// It returns silently when the task is not done, when no goal is active, or
// when the goal names no evidence. Any failure is one warning on stderr and
// never changes the landing.
func (a *App) startGoalCheck(l *ledger.Ledger, repo, task string) {
	t, err := l.Task(task)
	if err != nil {
		a.warnGoalCheckStart(task, err)
		return
	}
	if t.Status != "done" {
		return
	}
	g, ok, err := l.ActiveGoal()
	if err != nil {
		a.warnGoalCheckStart(task, err)
		return
	}
	if !ok || g.Evidence == "" {
		return
	}
	logDir, err := repoLogPath(repo, "goals")
	if err != nil {
		a.warnGoalCheckStart(task, err)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		a.warnGoalCheckStart(task, err)
		return
	}
	_, err = a.gateStarter().StartGate(StartSpec{
		Argv: []string{exe, "goal", "check", "--after", task},
		Dir:  repo,
		Env:  os.Environ(),
		Log:  filepath.Join(logDir, "check.log"),
	})
	if err != nil {
		a.warnGoalCheckStart(task, err)
	}
}

// warnGoalCheckStart prints the one warning that says a goal check did not
// start after task.
func (a *App) warnGoalCheckStart(task string, err error) {
	fmt.Fprintf(a.stderr(), "anjir2: goal check after %s did not start: %v\n", task, err)
}
