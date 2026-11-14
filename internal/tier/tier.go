// Package tier provides the tier rule: request facts -> one-shot | reviewed | spec, with one reason.
package tier

import (
	"fmt"
)

// Tier names
const (
	TierOneShot  = "one-shot"
	TierReviewed = "reviewed"
	TierSpec     = "spec"
)

// Facts represents the input facts for tier decision.
type Facts struct {
	MultiSession          bool
	TouchesSeveralModules bool
	PublicInterface       bool
	DataOrMigration       bool
	Security              bool
	UserAsksReview        bool
}

// Decision represents the tier decision with a one-line reason.
type Decision struct {
	Tier   string
	Reason string
}

// Decide determines the tier and reason based on the provided facts.
// Rules:
//   - MultiSession -> spec
//   - Else if any of the other five facts is true -> reviewed (in priority order: Security, DataOrMigration, PublicInterface, TouchesSeveralModules, UserAsksReview)
//   - Else -> one-shot
func Decide(f Facts) Decision {
	if f.MultiSession {
		return Decision{
			Tier:   TierSpec,
			Reason: "multi-session build: spec, tickets, each ticket one-shot or reviewed",
		}
	}

	// Check reviewed conditions in priority order
	if f.Security {
		return Decision{
			Tier:   TierReviewed,
			Reason: "security",
		}
	}
	if f.DataOrMigration {
		return Decision{
			Tier:   TierReviewed,
			Reason: "data or migration",
		}
	}
	if f.PublicInterface {
		return Decision{
			Tier:   TierReviewed,
			Reason: "public interface",
		}
	}
	if f.TouchesSeveralModules {
		return Decision{
			Tier:   TierReviewed,
			Reason: "touches several modules",
		}
	}
	if f.UserAsksReview {
		return Decision{
			Tier:   TierReviewed,
			Reason: "user asks review",
		}
	}

	// Default: one-shot
	return Decision{
		Tier:   TierOneShot,
		Reason: "default: one session, requirement clear",
	}
}

// FactsFromFlags maps CLI flag words to Facts.
// Known flags: multi-session, several-modules, public-interface, data, security, review
// Unknown flags return an error.
func FactsFromFlags(flags []string) (Facts, error) {
	f := Facts{}
	for _, flag := range flags {
		switch flag {
		case "multi-session":
			f.MultiSession = true
		case "several-modules":
			f.TouchesSeveralModules = true
		case "public-interface":
			f.PublicInterface = true
		case "data":
			f.DataOrMigration = true
		case "security":
			f.Security = true
		case "review":
			f.UserAsksReview = true
		default:
			return Facts{}, fmt.Errorf("unknown flag: %s", flag)
		}
	}
	return f, nil
}
