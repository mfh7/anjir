package assets

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const waitUntilSentence = `A turn whose next step waits on a time or on an outside event (another system, a quota reset, a long job) ends with ` + "`" + `anjir2 wait --until HH:MM "<step>"` + "`" + `; at that time anjir2 types one line naming the step into this pane.`

// TestManagerSkillTellsToWaitUntil: the manager skill carries the one sentence
// that makes a step waiting on a time or an outside event end with a wait-until
// mark, which wakes the manager at that time.
func TestManagerSkillTellsToWaitUntil(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", waitUntilSentence, waitSentence)
}
