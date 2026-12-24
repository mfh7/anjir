package assets

import (
	"strings"
	"testing"
)

func TestManagerSkillBriefReview(t *testing.T) {
	assertHasPhrases(t, "manager",
		"Its `unlisted:` heading line is ok, and the use lines under it are warnings",
		"`OK. sha256 <sha256 of the brief file>`",
		"The OK is the architect's answered decision in the ledger",
		"where an architect pane is configured",
		"send the brief file and the brief check output to the architect",
		"a patched brief needs a new OK",
		"The flow's brief round at launch is the only review of a brief",
		"launch it with `--brief-fixed T-n`, which skips the flow's own brief round",
		"the run corrects the brief itself, once, and has the correction checked once",
		"the correction needs no new OK",
		"`anjir2 brief check <file>` (check a brief file before its launch)",
	)
	text := skillText(t, "manager")
	for _, old := range []string{
		"(its item 17)",
		"one paid review",
		"`anjir2 brief check [--review] <file>`",
		"An OK review lets a launch",
	} {
		if strings.Contains(text, old) {
			t.Errorf("manager skill still holds %q", old)
		}
	}
}

func TestArchitectSkillNoBriefReviewRun(t *testing.T) {
	assertHasPhrases(t, "architect",
		"you never run `anjir2 run`, `anjir2 brief check --review` or `anjir2 brief check`",
		"Read the brief check output the manager sends",
		"OK. sha256 <sha256>",
		"as an answered decision of yours",
		"a reply alone is not an OK",
		"Where the project has an architect pane",
		"the run corrected your brief once after a blocking brief round",
	)
	text := skillText(t, "architect")
	for _, old := range []string{
		"You may run `anjir2 brief check <brief>`",
		"The one run you start is the brief-only review",
		"(item 17) also writes to the ledger",
	} {
		if strings.Contains(text, old) {
			t.Errorf("architect skill still holds %q", old)
		}
	}
}
