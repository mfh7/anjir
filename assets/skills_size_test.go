package assets

import "testing"

func TestManagerSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "manager",
		"## Size",
		"Estimate: N changed lines",
		"max_changed_lines",
		"answered its question",
	)
}

func TestArchitectSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "architect",
		"## Size",
		"testable behaviour",
		"85%",
		"never to the architect",
	)
}
