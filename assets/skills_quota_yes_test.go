package assets

import (
	"strings"
	"testing"
)

// TestManagerSkillQuotaYes: the manager skill records the user's words with
// --quota-yes and no longer says --quota-ok reads only the first word.
func TestManagerSkillQuotaYes(t *testing.T) {
	assertHasPhrases(t, "manager",
		"--by user --quota-yes",
		"never after a prefix such as `user, verbatim:`",
	)
	if text := skillText(t, "manager"); strings.Contains(text, "reads only the answer's first word") {
		t.Error("manager skill still says --quota-ok reads only the answer's first word")
	}
}
