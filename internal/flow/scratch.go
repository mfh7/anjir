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

// withScratch returns the command that starts argv with TMPDIR set to dir. The
// shell reads the assignment through env, so the agent and everything it starts
// use dir as their temp directory.
func withScratch(argv []string, dir string) []string {
	return append([]string{"env", "TMPDIR=" + dir}, argv...)
}

// writerClaudeConfigEnv is the variable that points a claude agent at its profile.
const writerClaudeConfigEnv = "CLAUDE_CONFIG_DIR"

// withWriterScratch is withScratch for the code writer: when the writer's
// harness is claude and claudeHome is not empty, the command also sets
// CLAUDE_CONFIG_DIR to claudeHome. The value is one argument of env, never part
// of a shell string, so a path with spaces stays whole. Any other harness, or an
// empty claudeHome, gives exactly what withScratch gives.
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
