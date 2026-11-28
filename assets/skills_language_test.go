package assets

import (
	"strings"
	"testing"
)

// TestSkillsHaveLanguageSection: each skill has one Language section, and the
// manager's names the user language key, the user's first own message, /clear
// and the handoff line.
func TestSkillsHaveLanguageSection(t *testing.T) {
	for _, seat := range Seats() {
		text := skillText(t, seat)
		if n := strings.Count(text, "\n## Language\n"); n != 1 {
			t.Errorf("%s skill has %d \"## Language\" headings, want 1", seat, n)
		}
		assertHasPhrases(t, seat,
			"seat language of this repository",
			"`[language] seats` in `.anjir2/project.toml`",
			"default English",
			"every run prompt and the /clear line name it",
		)
	}
	assertHasPhrases(t, "manager",
		"`[language] user` in `.anjir2/project.toml`",
		"language of the user's first own message",
		"first line of every handoff",
		"the /clear line and other text anjir2 injects are not the user's message",
		"Change it only when the user asks",
		"quoted verbatim",
	)
	for _, seat := range []string{"architect", "code-writer", "code-reviewer", "doc-writer", "doc-reviewer"} {
		assertHasPhrases(t, seat,
			"Write in the seat language in every message and file",
			"The ledger keeps the user's words verbatim; in briefs, prompts and messages to other seats, give a user decision in the seat language and name its decision id.",
			"through the manager",
		)
	}
}

// TestSkillsLanguageNamesVisibleLines: the manager and the architect skills name
// every line the user can see, the status lines between tool calls and the
// handoff's first line included, so the language rule covers what the user
// reads and not only the final answer.
func TestSkillsLanguageNamesVisibleLines(t *testing.T) {
	const phrase = "every line the user can see, the status lines between tool calls and the handoff's first line included"
	for _, seat := range []string{"manager", "architect"} {
		assertHasPhrases(t, seat, phrase)
	}
}
