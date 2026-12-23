package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

const (
	noBriefOnlyRefusal     = "run: --no-brief-round and --brief-only do not go together: --brief-only runs only the brief round this flag skips"
	noBriefFixedRefusal    = "run: --no-brief-round and --brief-fixed do not go together: --brief-fixed already skips the brief round"
	noBriefMergeRefusal    = "run: --no-brief-round and --merge do not go together: a merge is not a one-file change"
	noBriefReviewerRefusal = "run: --no-brief-round and --%s do not go together: on the one-shot tier that flag names only the brief round's lane"
	noBriefTierRefusal     = "run: --no-brief-round needs the one-shot tier: the resolved tier is %s"
	noBriefScopeRefusal    = "run: --no-brief-round takes exactly one --scope path: the one file the change touches"
)

// flagGiven reports whether the flag set holds name.
func flagGiven(fs *flag.FlagSet, name string) bool {
	given := false
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == name {
			given = true
		}
	})
	return given
}

// noBriefRoundRefusal reports run's repo-free refusal of --no-brief-round and
// nil when it is off or every check passes. A brief check reports the same
// text. An error of ResolveTier is left to the later call, as mergeRefusal
// leaves it.
func noBriefRoundRefusal(r runArgs) error {
	f := r.f
	if f == nil || !*f.noBriefRound {
		return nil
	}
	switch {
	case *f.briefOnly:
		return errors.New(noBriefOnlyRefusal)
	case strings.TrimSpace(*f.briefFixed) != "":
		return errors.New(noBriefFixedRefusal)
	case flagGiven(r.fs, "merge"):
		return errors.New(noBriefMergeRefusal)
	}
	for _, name := range []string{"reviewer-harness", "reviewer-model", "reviewer-effort"} {
		if flagGiven(r.fs, name) {
			return fmt.Errorf(noBriefReviewerRefusal, name)
		}
	}
	tier, _, err := app.ResolveTier(*f.tier, *f.facts)
	if err != nil {
		return nil
	}
	if tier != flow.TierOneShot {
		return fmt.Errorf(noBriefTierRefusal, tier)
	}
	if len(r.scope) != 1 {
		return errors.New(noBriefScopeRefusal)
	}
	return nil
}
