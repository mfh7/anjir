package app_test

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

func TestResolveTierForcedOverridesFacts(t *testing.T) {
	tier, reason, err := app.ResolveTier("one-shot", "security,data")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || reason != "set with --tier" {
		t.Fatalf("forced one-shot with security facts = %q, %q; want one-shot, set with --tier", tier, reason)
	}
}

func TestResolveTierSecurityFactIsReviewed(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "reviewed" || reason != "security" {
		t.Fatalf("security fact = %q, %q; want reviewed, security", tier, reason)
	}
}

func TestResolveTierNoFactsIsOneShot(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || !strings.HasPrefix(reason, "default:") {
		t.Fatalf("no facts = %q, %q; want one-shot with the default reason", tier, reason)
	}
}

func TestResolveTierRejectsBadInput(t *testing.T) {
	cases := map[string][2]string{
		"unknown fact": {"", "securty"},
		"unknown tier": {"fast", ""},
	}
	for name, c := range cases {
		if _, _, err := app.ResolveTier(c[0], c[1]); err == nil {
			t.Errorf("%s: ResolveTier(%q, %q) accepted", name, c[0], c[1])
		}
	}
}

// TestResolveTierUnknownValueNamesTheThreeTiers: an unknown --tier is refused
// with a message listing all three tiers, so the user knows spec is possible.
func TestResolveTierUnknownValueNamesTheThreeTiers(t *testing.T) {
	_, _, err := app.ResolveTier("fast", "")
	if err == nil {
		t.Fatal(`ResolveTier("fast", "") accepted`)
	}
	for _, want := range []string{"one-shot", "reviewed", "spec"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to name %q", err, want)
		}
	}
}

// TestResolveTierSpecForced: --tier spec is a forced tier, and it wins over the
// facts like the other forced tiers.
func TestResolveTierSpecForced(t *testing.T) {
	tier, reason, err := app.ResolveTier("spec", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "spec" || reason != "set with --tier" {
		t.Fatalf("forced spec with security fact = %q, %q; want spec, set with --tier", tier, reason)
	}
}

// TestResolveTierSpecFromTheMultiSessionFact: the multi-session fact decides the
// spec tier through tier.Decide, with its reason, and no error.
func TestResolveTierSpecFromTheMultiSessionFact(t *testing.T) {
	tier, reason, err := app.ResolveTier("", "multi-session")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "spec" {
		t.Fatalf("multi-session fact = %q, want spec", tier)
	}
	if reason == "" {
		t.Fatal("multi-session fact: empty reason")
	}
}

// TestResolveTierForcedReasonIsNeutral: a tier given with --tier records the
// neutral reason "set with --tier" (how the tier was chosen, not who chose it),
// even when a fact would raise the tier. A tier from facts alone keeps its
// facts-based reason: TestResolveTierSecurityFactIsReviewed pins "security".
func TestResolveTierForcedReasonIsNeutral(t *testing.T) {
	tier, reason, err := app.ResolveTier("one-shot", "security")
	if err != nil {
		t.Fatalf("ResolveTier: %v", err)
	}
	if tier != "one-shot" || reason != "set with --tier" {
		t.Fatalf("forced one-shot with security fact = %q, %q; want one-shot, set with --tier", tier, reason)
	}
}
