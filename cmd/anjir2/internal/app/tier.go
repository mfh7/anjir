package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/tier"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// forcedReason is the tier reason recorded when --tier names the tier.
const forcedReason = "set with --tier"

// ResolveTier returns the tier a run uses and the reason recorded for it.
// facts is the comma-separated --facts value; forced is the --tier value.
// A forced tier (one-shot, reviewed or spec) wins over the facts; the facts
// are still parsed, so a misspelt word is an error either way. Without a
// forced tier, tier.Decide decides from the facts, and no facts give one-shot;
// the multi-session fact decides the spec tier without an error.
func ResolveTier(forced, facts string) (string, string, error) {
	f, err := tier.FactsFromFlags(splitWords(facts))
	if err != nil {
		return "", "", err
	}
	if forced != "" {
		switch forced {
		case flow.TierOneShot, flow.TierReviewed, flow.TierSpec:
			return forced, forcedReason, nil
		}
		return "", "", fmt.Errorf("unknown --tier %q: use one-shot, reviewed or spec", forced)
	}
	d := tier.Decide(f)
	return d.Tier, d.Reason, nil
}

// splitWords splits a comma-separated list, trimming blanks and dropping
// empty words.
func splitWords(s string) []string {
	var out []string
	for w := range strings.SplitSeq(s, ",") {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}
