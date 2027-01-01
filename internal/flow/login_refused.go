package flow

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// LoginRefusedKey is the ledger setting of the last refused login of a lane:
// one record per harness, model and Claude home, with the home used only for
// the claude harness. An empty Claude home is the user's ~/.claude, and the
// path is cleaned, so flow and view name one home the same way.
func LoginRefusedKey(harnessName, model, home string) string {
	if harnessName == "claude" {
		home = claudeHomeKey(home)
	} else {
		home = ""
	}
	return "login-refused:" + harnessName + ":" + model + ":" + home
}

// claudeHomeKey is the canonical key of a Claude home: empty means ~/.claude
// and the path is cleaned.
func claudeHomeKey(home string) string {
	userHome, _ := os.UserHomeDir()
	switch {
	case home == "":
		if userHome != "" {
			home = filepath.Join(userHome, ".claude")
		} else {
			home = "~/.claude"
		}
	case userHome != "" && (home == "~" || strings.HasPrefix(home, "~/")):
		home = filepath.Join(userHome, home[1:])
	}
	return filepath.Clean(home)
}

// recordLoginRefused stores the flow clock's time as the refused login record
// of the task's newest running run: its harness, model and Claude home. A
// failed read or write is ignored and never stops or changes a run.
func (d Deps) recordLoginRefused(task string, now time.Time) {
	if d.Ledger == nil {
		return
	}
	runs, err := d.Ledger.Runs(task)
	if err != nil {
		return
	}
	var newest *ledger.Run
	for i := len(runs) - 1; i >= 0; i-- {
		if runs[i].Status == "running" {
			newest = &runs[i]
			break
		}
	}
	if newest == nil {
		return
	}
	home := ""
	if newest.Harness == "claude" {
		if v, ok, err := d.Ledger.Setting(ledger.RunClaudeHomeKey(newest.ID)); err == nil && ok {
			home = v
		}
	}
	_ = d.Ledger.SetSetting(LoginRefusedKey(newest.Harness, newest.Model, home), now.UTC().Format(time.RFC3339))
}

// removeLoginRefused removes the refused login record of a run that ended
// done, named by its harness, model and Claude home. It reads the run and its
// home before EndRun deletes the home setting; a failed read or delete is
// ignored and never stops or changes a run.
func (b *runBook) removeLoginRefused(id int64) {
	if b.l == nil {
		return
	}
	harnessName, model, home, ok := b.runLaneHome(id)
	if !ok {
		return
	}
	_ = b.l.DeleteSetting(LoginRefusedKey(harnessName, model, home))
}

// runLaneHome reads a running run's harness, model and Claude home from the
// ledger. A missing run or home setting is not an error: ok is false only when
// the run cannot be found.
func (b *runBook) runLaneHome(id int64) (harnessName, model, home string, ok bool) {
	running, err := b.l.RunningRuns()
	if err != nil {
		return "", "", "", false
	}
	task := ""
	for _, r := range running {
		if r.ID == id {
			task = r.Task
			break
		}
	}
	if task == "" {
		return "", "", "", false
	}
	runs, err := b.l.Runs(task)
	if err != nil {
		return "", "", "", false
	}
	for _, r := range runs {
		if r.ID != id {
			continue
		}
		harnessName, model = r.Harness, r.Model
		if harnessName == "claude" {
			if v, set, err := b.l.Setting(ledger.RunClaudeHomeKey(id)); err == nil && set {
				home = v
			}
		}
		return harnessName, model, home, true
	}
	return "", "", "", false
}
