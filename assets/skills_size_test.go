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
		"it is split by testable behaviour or, when it cannot be split that way, goes to the `--size-ok` question.",
		"a `size:` FAIL of an estimate over the cap is the one FAIL a launch may carry",
		"(a missing estimate never)",
		"`[size] architect_ok = true`, the architect's answer counts as that yes",
	)
}

func TestArchitectSkillSizeRule(t *testing.T) {
	assertHasPhrases(t, "architect",
		"## Size",
		"testable behaviour",
		"An estimate over the cap with no yes for `--size-ok` is blocking when the cap is enabled (0 turns it off).",
		"With the cap enabled, a brief that holds more than one separately testable behaviour, or whose non-test lines, generated and lockfile churn included, exceed half the cap, is split before its OK.",
		"to the architect only where the project sets `[size] architect_ok = true`",
	)
}

// TestBriefWriterAndManagerSizeGuidance: both the manager and the brief-writer
// skills state the size guidance: count generated and lockfile churn, split at
// brief time when a ticket holds more than one separately testable behaviour
// or its non-test lines exceed half the cap, name the project's [size] exclude
// path globs, and waive the cap when a yes for --size-ok covers it.
func TestBriefWriterAndManagerSizeGuidance(t *testing.T) {
	phrases := []string{
		"Count generated and lockfile churn in the estimate, from a scratch dry-run or a prior measured diff.",
		"When the ticket cap is enabled, split the ticket at brief time if it holds more than one separately testable behaviour, whatever its size, or if its non-test lines, generated and lockfile churn included, exceed half the cap.",
		"Test lines do not count toward that half, but the total estimate includes them: a total over the cap is decided before the launch, by a split or by a yes for `--size-ok`.",
		"(default 600) unless a yes for `--size-ok` covers it.",
		"Name the project's `[size] exclude` path globs as the way to keep a repository's generated files out of the count.",
	}
	for _, seat := range []string{"manager", "brief-writer"} {
		assertHasPhrases(t, seat, phrases...)
	}
}
