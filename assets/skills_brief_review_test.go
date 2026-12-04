package assets

import "testing"

func TestManagerSkillBriefReview(t *testing.T) {
	assertHasPhrases(t, "manager",
		"`anjir2 brief check --review <file>`",
		"carries `--decision D-n` of its lanes itself",
		"The review runs only on a brief with no other finding",
		"is a warning, not a finding",
		"An OK review lets a launch of the same brief text skip its own brief round",
		"A blocking review that stopped its task T-n",
		"launch it with `--brief-fixed T-n`, which skips the flow's own brief round",
		"launch it without `--brief-fixed`",
		"Its `unlisted:` heading line is ok, and the use lines under it are warnings",
		"`anjir2 brief check [--review] <file>`",
	)
}
