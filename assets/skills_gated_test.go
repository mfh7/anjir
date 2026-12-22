package assets

import "testing"

// TestSkillsForbidProbingGatedCommands: the seats that only read or write a
// brief never run a gated command to inspect it (GitHub issue #58).
func TestSkillsForbidProbingGatedCommands(t *testing.T) {
	for _, seat := range []string{"architect", "code-reviewer", "doc-reviewer", "brief-writer"} {
		assertHasPhrases(t, seat, "Never run a command the user gates (merge, tag, push, pull request, release, install) only to inspect it, not even with `--help`: the permission prompt stops this pane until a person answers. Read the script's source instead.")
	}
}
