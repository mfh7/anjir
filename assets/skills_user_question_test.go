package assets

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const userQuestionSentence = `When you need an action only the user can do, record it with anjir2 decision add "<question>" --open: the user gets one desktop notification and the question shows on the board and in anjir2 status.`

// TestSkillsTellSeatsToRecordUserOnlyActions: every seat skill carries the one
// sentence that sends a user-only action through an open decision.
func TestSkillsTellSeatsToRecordUserOnlyActions(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	for _, seat := range []string{"architect", "code-reviewer", "code-writer", "doc-reviewer", "doc-writer", "manager"} {
		assertHasPhrases(t, seat, userQuestionSentence)
	}
}
