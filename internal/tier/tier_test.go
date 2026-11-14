package tier

import (
	"testing"
)

func TestDecide(t *testing.T) {
	tests := []struct {
		name       string
		facts      Facts
		wantTier   string
		wantReason string
	}{
		// Default: one-shot
		{
			name:       "all false -> one-shot",
			facts:      Facts{},
			wantTier:   TierOneShot,
			wantReason: "default: one session, requirement clear",
		},

		// MultiSession -> spec (beats everything)
		{
			name:       "multi-session alone -> spec",
			facts:      Facts{MultiSession: true},
			wantTier:   TierSpec,
			wantReason: "multi-session build: spec, tickets, each ticket one-shot or reviewed",
		},
		{
			name:       "multi-session with security -> spec (spec beats reviewed)",
			facts:      Facts{MultiSession: true, Security: true},
			wantTier:   TierSpec,
			wantReason: "multi-session build: spec, tickets, each ticket one-shot or reviewed",
		},
		{
			name:       "multi-session with all flags -> spec",
			facts:      Facts{MultiSession: true, TouchesSeveralModules: true, PublicInterface: true, DataOrMigration: true, Security: true, UserAsksReview: true},
			wantTier:   TierSpec,
			wantReason: "multi-session build: spec, tickets, each ticket one-shot or reviewed",
		},

		// Security -> reviewed (highest priority among reviewed)
		{
			name:       "security alone -> reviewed",
			facts:      Facts{Security: true},
			wantTier:   TierReviewed,
			wantReason: "security",
		},
		{
			name:       "security with data -> reviewed (security priority)",
			facts:      Facts{Security: true, DataOrMigration: true},
			wantTier:   TierReviewed,
			wantReason: "security",
		},
		{
			name:       "security with all reviewed flags -> reviewed (security priority)",
			facts:      Facts{Security: true, DataOrMigration: true, PublicInterface: true, TouchesSeveralModules: true, UserAsksReview: true},
			wantTier:   TierReviewed,
			wantReason: "security",
		},

		// DataOrMigration -> reviewed (second priority)
		{
			name:       "data alone -> reviewed",
			facts:      Facts{DataOrMigration: true},
			wantTier:   TierReviewed,
			wantReason: "data or migration",
		},
		{
			name:       "data with public-interface -> reviewed (data priority)",
			facts:      Facts{DataOrMigration: true, PublicInterface: true},
			wantTier:   TierReviewed,
			wantReason: "data or migration",
		},
		{
			name:       "data with several-modules and review -> reviewed (data priority)",
			facts:      Facts{DataOrMigration: true, TouchesSeveralModules: true, UserAsksReview: true},
			wantTier:   TierReviewed,
			wantReason: "data or migration",
		},

		// PublicInterface -> reviewed (third priority)
		{
			name:       "public-interface alone -> reviewed",
			facts:      Facts{PublicInterface: true},
			wantTier:   TierReviewed,
			wantReason: "public interface",
		},
		{
			name:       "public-interface with several-modules -> reviewed (public-interface priority)",
			facts:      Facts{PublicInterface: true, TouchesSeveralModules: true},
			wantTier:   TierReviewed,
			wantReason: "public interface",
		},
		{
			name:       "public-interface with review -> reviewed (public-interface priority)",
			facts:      Facts{PublicInterface: true, UserAsksReview: true},
			wantTier:   TierReviewed,
			wantReason: "public interface",
		},

		// TouchesSeveralModules -> reviewed (fourth priority)
		{
			name:       "several-modules alone -> reviewed",
			facts:      Facts{TouchesSeveralModules: true},
			wantTier:   TierReviewed,
			wantReason: "touches several modules",
		},
		{
			name:       "several-modules with review -> reviewed (several-modules priority)",
			facts:      Facts{TouchesSeveralModules: true, UserAsksReview: true},
			wantTier:   TierReviewed,
			wantReason: "touches several modules",
		},

		// UserAsksReview -> reviewed (lowest priority among reviewed)
		{
			name:       "review alone -> reviewed",
			facts:      Facts{UserAsksReview: true},
			wantTier:   TierReviewed,
			wantReason: "user asks review",
		},

		// Combinations without multi-session: priority order
		{
			name:       "review with several-modules -> reviewed (several-modules priority)",
			facts:      Facts{UserAsksReview: true, TouchesSeveralModules: true},
			wantTier:   TierReviewed,
			wantReason: "touches several modules",
		},
		{
			name:       "review with public-interface -> reviewed (public-interface priority)",
			facts:      Facts{UserAsksReview: true, PublicInterface: true},
			wantTier:   TierReviewed,
			wantReason: "public interface",
		},
		{
			name:       "review with data -> reviewed (data priority)",
			facts:      Facts{UserAsksReview: true, DataOrMigration: true},
			wantTier:   TierReviewed,
			wantReason: "data or migration",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Decide(tt.facts)
			if got.Tier != tt.wantTier {
				t.Errorf("Decide(%+v).Tier = %q, want %q", tt.facts, got.Tier, tt.wantTier)
			}
			if got.Reason != tt.wantReason {
				t.Errorf("Decide(%+v).Reason = %q, want %q", tt.facts, got.Reason, tt.wantReason)
			}
		})
	}
}

func TestFactsFromFlags(t *testing.T) {
	tests := []struct {
		name        string
		flags       []string
		wantFacts   Facts
		wantErr     bool
		errContains string
	}{
		// Empty flags
		{
			name:      "empty flags -> all false",
			flags:     []string{},
			wantFacts: Facts{},
			wantErr:   false,
		},

		// Single flags
		{
			name:      "multi-session flag",
			flags:     []string{"multi-session"},
			wantFacts: Facts{MultiSession: true},
			wantErr:   false,
		},
		{
			name:      "several-modules flag",
			flags:     []string{"several-modules"},
			wantFacts: Facts{TouchesSeveralModules: true},
			wantErr:   false,
		},
		{
			name:      "public-interface flag",
			flags:     []string{"public-interface"},
			wantFacts: Facts{PublicInterface: true},
			wantErr:   false,
		},
		{
			name:      "data flag",
			flags:     []string{"data"},
			wantFacts: Facts{DataOrMigration: true},
			wantErr:   false,
		},
		{
			name:      "security flag",
			flags:     []string{"security"},
			wantFacts: Facts{Security: true},
			wantErr:   false,
		},
		{
			name:      "review flag",
			flags:     []string{"review"},
			wantFacts: Facts{UserAsksReview: true},
			wantErr:   false,
		},

		// Multiple flags
		{
			name:      "all flags",
			flags:     []string{"multi-session", "several-modules", "public-interface", "data", "security", "review"},
			wantFacts: Facts{MultiSession: true, TouchesSeveralModules: true, PublicInterface: true, DataOrMigration: true, Security: true, UserAsksReview: true},
			wantErr:   false,
		},
		{
			name:      "some flags",
			flags:     []string{"security", "data"},
			wantFacts: Facts{Security: true, DataOrMigration: true},
			wantErr:   false,
		},

		// Unknown flags
		{
			name:        "unknown flag",
			flags:       []string{"unknown"},
			wantFacts:   Facts{},
			wantErr:     true,
			errContains: "unknown flag: unknown",
		},
		{
			name:        "unknown flag in middle",
			flags:       []string{"security", "badflag", "data"},
			wantFacts:   Facts{},
			wantErr:     true,
			errContains: "unknown flag: badflag",
		},
		{
			name:        "multiple unknown flags (first error)",
			flags:       []string{"bad1", "bad2"},
			wantFacts:   Facts{},
			wantErr:     true,
			errContains: "unknown flag: bad1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FactsFromFlags(tt.flags)
			if (err != nil) != tt.wantErr {
				t.Errorf("FactsFromFlags(%v) error = %v, wantErr %v", tt.flags, err, tt.wantErr)
				return
			}
			if tt.wantErr {
				if tt.errContains != "" && err.Error() != tt.errContains {
					t.Errorf("FactsFromFlags(%v) error = %q, want to contain %q", tt.flags, err.Error(), tt.errContains)
				}
				return
			}
			if got != tt.wantFacts {
				t.Errorf("FactsFromFlags(%v) = %+v, want %+v", tt.flags, got, tt.wantFacts)
			}
		})
	}
}
