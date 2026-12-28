package flow

import (
	"fmt"
	"os"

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

// withWriterScratch is withScratch for a claude pane with a home: it sets
// CLAUDE_CONFIG_DIR to the caller's resolved home in the command itself, so the
// pane runs there whatever its shell carries - herdr's RunCommand sends only a
// command string (internal/herdr/herdr.go), and the pane's inherited environment
// is not a fact the client can rely on. Writers, reviewers and the spec and
// plan agents go through it alike; the caller resolves once (runClaudeHome) and
// records the same value (runBook.startHome).
func withWriterScratch(argv []string, dir, harnessName, home string) []string {
	out := withScratch(argv, dir)
	if harnessName != "claude" || home == "" {
		return out
	}
	env := []string{"env", "TMPDIR=" + dir, writerClaudeConfigEnv + "=" + home}
	return append(env, argv...)
}

// runClaudeHome resolves the Claude home a claude pane runs with: the seat
// profile when it is set, else the CLAUDE_CONFIG_DIR of this process when set -
// the fallback for seats the settings can never name, the brief reviewer and
// the spec and plan seats, and for a seat profile that was not set. A caller
// resolves once and passes the answer to withWriterScratch (injection) and to
// runBook.startHome (record), so the pane and the record hold one value and no
// shell inheritance is assumed. "" means no home to name: a non-claude harness,
// or a claude pane with neither profile nor this process's variable, which
// runs in its shell's default home - the case the gate's fallbacks search.
func runClaudeHome(harnessName, home string) string {
	if harnessName != "claude" {
		return ""
	}
	if home != "" {
		return home
	}
	return os.Getenv(writerClaudeConfigEnv)
}

// removeScratch removes the scratch folder of the task once it has ended. The
// caller has already recorded the end (the escalate of a stop, the done status),
// so a removal failure is one warning on the task and never changes its state.
func (d Deps) removeScratch(repo, id string) {
	if err := d.scratchStore().Remove(repo, id); err != nil {
		_ = d.Ledger.AddEvent(id, "watchdog", fmt.Sprintf("warning: scratch dir not removed: %v", err))
	}
}

// roundScratch makes the TMPDIR of one review round. A reviewer copies and
// builds the project there, which can take gigabytes, so the copy lives as long
// as the round and not as long as the task.
func (d Deps) roundScratch(repo, id string) (string, error) {
	if _, err := d.scratchStore().Create(repo, id); err != nil {
		return "", err
	}
	d.removeRoundScratch(repo, id)
	return scratch.CreateRound(repo, id)
}

// removeRoundScratch removes the folder of a review round. With KeepPanes the
// reviewer's session stays open in its pane and keeps its folder. A failure is
// one warning on the task: the verdict does not depend on it.
func (d Deps) removeRoundScratch(repo, id string) {
	if d.KeepPanes {
		return
	}
	if err := scratch.RemoveRound(repo, id); err != nil {
		_ = d.Ledger.AddEvent(id, "watchdog", fmt.Sprintf("warning: review scratch dir not removed: %v", err))
	}
}
