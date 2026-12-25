package assets

import (
	"strings"
	"testing"
)

// managerDetailsSentence is the sentence that sends a long question's options
// and recommendation to --details.
const managerDetailsSentence = `When the options do not fit in one or two sentences, keep the question short and put them, each with its pro and con, and your recommendation in ` + "`--details \"<text>\"`" + `; a permission question still shows its yes option in the question itself.`

// TestManagerSkillNamesDetails: the manager skill carries the details sentence
// once, after the sentence that sends a user question to an open decision.
func TestManagerSkillNamesDetails(t *testing.T) {
	text := skillText(t, "manager")
	if got := strings.Count(text, managerDetailsSentence); got != 1 {
		t.Errorf("manager skill carries the details sentence %d times, want 1", got)
	}
	anchor := "does not hang on the answer."
	at := strings.Index(text, anchor)
	which := strings.Index(text, managerDetailsSentence)
	if at < 0 || which < 0 {
		t.Fatalf("manager skill lacks the anchor (%d) or the details sentence (%d)", at, which)
	}
	if which < at+len(anchor) {
		t.Errorf("the details sentence at %d does not stand after %q at %d", which, anchor, at)
	}
}
