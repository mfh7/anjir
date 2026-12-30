package assets

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const holdSentence = "When a Claude Code /goal is active in this session, end every waiting turn with the hold form instead: " +
	"`anjir2 wait --hold T-n \"<step>\"`, `anjir2 wait --hold --until HH:MM \"<step>\"` or `anjir2 wait --hold D-n \"<step>\"`, " +
	"started as ONE background command (Bash with run_in_background set to true), because Claude Code does not check its /goal while a background command runs. " +
	"The end of that command and anjir2's own result line are one event: act on the first and answer the second with one short line."

// TestManagerSkillTellsToHoldWithGoal: under a Claude Code /goal the manager
// ends a waiting turn with a hold command started in the background.
func TestManagerSkillTellsToHoldWithGoal(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", holdSentence, waitUntilSentence, waitSentence)
}
