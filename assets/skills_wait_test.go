package assets

import (
	"path/filepath"
	"testing"
)

const waitSentence = `End every turn that waits on a ticket with ` + "`" + `anjir2 wait T-n "<next step>"` + "`" + `; a turn that announces work does that work in the same turn (D-180).`

// TestManagerSkillTellsToRecordTheWait: the manager skill carries the one
// sentence that makes every waiting turn record its reason.
func TestManagerSkillTellsToRecordTheWait(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", waitSentence)
}
