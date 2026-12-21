package app

import (
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/tier"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// forcedReason is the tier reason recorded when --tier names the tier.
const forcedReason = "set with --tier"

// specTierCure is the cure sentence of the refusal of the spec tier when the
// project has not turned it on.
const specTierCure = "set spec_tier = true in .anjir2/project.toml to use the spec tier"

// specTierOff refuses the spec tier in a project that has not set
// spec_tier = true. subject names what asked for the spec tier; the refusal
// adds the cure after it.
func specTierOff(p config.Project, tier, subject string) error {
	if tier != flow.TierSpec || p.SpecTier {
		return nil
	}
	return fmt.Errorf("%s; %s", subject, specTierCure)
}

// refuseSpecTierRun refuses a run whose tier is the spec tier in a project
// that has not set spec_tier = true. The trigger is --tier spec, the
// multi-session fact, or the minimum tier of the writer seat the run picks,
// which raises the tier later in the run; a seat choice that fails is left to
// the run's own refusal.
func refuseSpecTierRun(p config.Project, req flow.Request) error {
	if p.SpecTier {
		return nil
	}
	subject := "run: the multi-session fact asks for the spec tier, which is off"
	if req.TierForced || req.TierReason == forcedReason {
		subject = "run: --tier spec asks for the spec tier, which is off"
	}
	if err := specTierOff(p, req.Tier, subject); err != nil {
		return err
	}
	_, raised, err := pickWriterSeat(p, req)
	if err != nil || raised.Tier == req.Tier {
		return nil
	}
	subject = fmt.Sprintf("run: seat %s needs at least the spec tier, which is off", raised.Seat)
	return specTierOff(p, raised.Tier, subject)
}

// refuseSpecTierTask refuses a continue or resume of a stored spec-tier task
// in a project that has not set spec_tier = true. A task that cannot be read
// is left to the command's own refusal.
func refuseSpecTierTask(l *ledger.Ledger, p config.Project, id, command string) error {
	if p.SpecTier {
		return nil
	}
	task, err := l.Task(id)
	if err != nil || task.Tier != flow.TierSpec {
		return nil
	}
	return fmt.Errorf("%s: task %s is on the spec tier, which is off; %s", command, id, specTierCure)
}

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
