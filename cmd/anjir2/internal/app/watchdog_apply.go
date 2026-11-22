package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// This file wires the apply trigger of the loop to the real watchdog: a
// project whose [land] mode is "apply" starts the detached `anjir2 continue
// <task>` of its oldest ready task when the main checkout is clean (D-564 A2).
// The started continue keeps its own checks: it takes the apply lock and runs
// flow's clean check under it, and again before it writes. The probe here only
// keeps a start away from a checkout the trigger already sees dirty.

// ApplyStarter starts the detached continue of the watchdog's apply trigger.
type ApplyStarter interface {
	StartApply(StartSpec) error
}

// ExecApplyStarter is the real apply starter: the same detached process as the
// watchdog's starter, without the pid.
type ExecApplyStarter struct{}

// StartApply starts the process of spec and returns without waiting for it; a
// goroutine reaps the child and closes its log.
func (ExecApplyStarter) StartApply(spec StartSpec) error {
	if err := guardProcessStart(); err != nil {
		return err
	}
	cmd, log, err := startCommand(spec)
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		log.Close()
		return fmt.Errorf("start apply: %w", err)
	}
	go func() {
		_ = cmd.Wait()
		_ = log.Close()
	}()
	return nil
}

// applyStarter is the injected starter, or the real one.
func (a *App) applyStarter() ApplyStarter {
	if a.opts.ApplyStarter != nil {
		return a.opts.ApplyStarter
	}
	return ExecApplyStarter{}
}

// applyTriggerStarter starts the continue of one ready task: the binary's own
// `continue <task>`, in the main checkout, with its log under the user's home.
type applyTriggerStarter struct {
	app  *App
	repo string
	// manager is the ledger's manager pane: the child's HERDR_PANE_ID, so the
	// continue's result line goes to the manager and not to whatever pane
	// started the watchdog. Empty leaves the watchdog's environment as it is.
	manager string
}

// StartApply starts the continue of task. The task's repository is the
// continue's working directory, so no --repo is passed.
func (s applyTriggerStarter) StartApply(_ context.Context, task string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("apply: find executable: %w", err)
	}
	log, err := applyLogPath(s.repo, task)
	if err != nil {
		return err
	}
	env := os.Environ()
	if s.manager != "" {
		kept := make([]string, 0, len(env)+1)
		for _, entry := range env {
			if strings.HasPrefix(entry, "HERDR_PANE_ID=") {
				continue
			}
			kept = append(kept, entry)
		}
		env = append(kept, "HERDR_PANE_ID="+s.manager)
	}
	return s.app.applyStarter().StartApply(StartSpec{
		Argv: []string{exe, "continue", task},
		Dir:  s.repo,
		Env:  env,
		Log:  log,
	})
}

// checkoutProbe reports whether the main checkout has no change, by gitx.Clean:
// the rule flow's own clean check uses, so probe and continue judge the
// checkout the same way. gitx takes no context, so ctx is unused.
type checkoutProbe struct {
	repo string
}

// Clean reports whether the checkout has no tracked change and no untracked
// file.
func (p checkoutProbe) Clean(context.Context) (bool, error) {
	return gitx.Clean(p.repo)
}

// applyLogPath is the log of the continue that applies task: under the user's
// home, beside the watchdog's log, never inside the repository.
func applyLogPath(repo, task string) (string, error) {
	dir, err := repoLogPath(repo, "apply")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, task+".log"), nil
}
