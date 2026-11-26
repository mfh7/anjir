package assets

import "testing"

func TestManagerSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "manager",
		"## Size",
		"Estimate: N changed lines",
		"max_changed_lines",
	)
}

func TestArchitectSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "architect",
		"## Size",
		"testable behaviour",
		"85%",
	)
}
