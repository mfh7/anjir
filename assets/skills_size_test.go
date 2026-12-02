package assets

import "testing"

func TestManagerSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "manager",
		"## Size",
		"Estimate: N changed lines",
		"max_changed_lines",
		"answered its question",
		"`size: run \"<title>\":`",
		"passes `--size-ok D-n` to `anjir2 run`",
		"a `size:` FAIL of an estimate over the cap is the one FAIL a launch may carry",
		"(a missing estimate never)",
		"`[size] architect_ok = true`, the architect's answer counts as that yes",
	)
}

func TestArchitectSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "architect",
		"## Size",
		"testable behaviour",
		"85%",
		"to the architect only where the project sets `[size] architect_ok = true`",
	)
}
