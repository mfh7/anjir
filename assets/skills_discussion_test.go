package assets

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

const discussionSentence = `When you start a discussion with the user that waits on the user, record it with ` + "`" + `anjir2 decision add "<topic>: waiting for the user" --open` + "`" + `; when the user closes or withdraws it (for example "diskusi selesai"), run ` + "`" + `anjir2 decision answer D-n "<the user's words verbatim>" --by user` + "`" + `.`

// TestManagerSkillRecordsDiscussions: the manager skill tells the manager to
// record a discussion that waits on the user as an open decision.
func TestManagerSkillRecordsDiscussions(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	assertHasPhrases(t, "manager", discussionSentence)
}
