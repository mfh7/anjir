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

// TestBriefWriterAndManagerSizeGuidance: both the manager and the brief-writer
// skills state the three new size guidance points: count generated and
// lockfile churn, split at brief time over about half the cap when the cap is
// enabled, and name the project's [size] exclude path globs.
func TestBriefWriterAndManagerSizeGuidance(t *testing.T) {
	phrases := []string{
		"Count generated and lockfile churn in the estimate, from a scratch dry-run or a prior measured diff.",
		"When the ticket cap is enabled, split the ticket at brief time if the estimate exceeds about half the cap.",
		"Name the project's `[size] exclude` path globs as the way to keep a repository's generated files out of the count.",
	}
	for _, seat := range []string{"manager", "brief-writer"} {
		assertHasPhrases(t, seat, phrases...)
	}
}
