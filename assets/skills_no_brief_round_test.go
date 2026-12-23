package assets

import "testing"

// TestManagerSkillNoBriefRound pins the --no-brief-round bullet of the
// manager skill: the one-file, 10-line limit and the words for a task that has
// no brief file.
func TestManagerSkillNoBriefRound(t *testing.T) {
	assertHasPhrases(t, "manager",
		"`--no-brief-round` for a change of at most 10 lines in one file whose exact text is known, with no public interface, data or security in it",
		"anjir2 stops the task when the change is bigger",
		`When a task has no brief file, call the round "the check of the task text" to the user, not "the brief"`,
	)
}
