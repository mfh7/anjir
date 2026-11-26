package flow

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/scratch"
)

// ScratchStore creates and removes the scratch folder of a task: the TMPDIR of
// every agent the task starts, so the agents' temp files land in one folder the
// flow removes when the task ends. The default is the scratch package.
type ScratchStore interface {
	Create(repo, id string) (string, error)
	Remove(repo, id string) error
}

// scratchFolders is the ScratchStore of the scratch package.
type scratchFolders struct{}

func (scratchFolders) Create(repo, id string) (string, error) { return scratch.Create(repo, id) }
func (scratchFolders) Remove(repo, id string) error           { return scratch.Remove(repo, id) }

// scratchStore returns d's ScratchStore, or the scratch package when none is set.
func (d Deps) scratchStore() ScratchStore {
	if d.Scratch != nil {
		return d.Scratch
	}
	return scratchFolders{}
}

// withScratch returns the command that starts argv with TMPDIR set to dir.
func withScratch(argv []string, dir string) []string {
	return scratch.WithEnv(argv, dir)
}

// writerClaudeConfigEnv is the variable that points a claude agent at its profile.
const writerClaudeConfigEnv = "CLAUDE_CONFIG_DIR"

// withWriterScratch is withScratch for a seat with a Claude profile: a claude
// pane with a home also sets CLAUDE_CONFIG_DIR to it, for the writer's pane and
// the reviewer's alike.
func withWriterScratch(argv []string, dir, harnessName, claudeHome string) []string {
	out := withScratch(argv, dir)
	if harnessName != "claude" || claudeHome == "" {
		return out
	}
	env := []string{"env", "TMPDIR=" + dir, writerClaudeConfigEnv + "=" + claudeHome}
	return append(env, argv...)
}

// removeScratch removes the scratch folder of the task once it has ended. The
// caller has already recorded the end (the escalate of a stop, the done status),
// so a removal failure is one warning on the task and never changes its state.
func (d Deps) removeScratch(repo, id string) {
	if err := d.scratchStore().Remove(repo, id); err != nil {
		_ = d.Ledger.AddEvent(id, "watchdog", fmt.Sprintf("warning: scratch dir not removed: %v", err))
	}
}
