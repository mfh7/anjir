package app

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// writerModelFor resolves a request with no model of its own and returns the
// writer model, with the given ledger settings and tier.
func writerModelFor(t *testing.T, tier string, settings map[string]string) string {
	t.Helper()
	e := newSpecResolveEnv(t)
	e.req.Model = ""
	e.req.Tier = tier
	if tier != flow.TierReviewed && tier != flow.TierSpec {
		e.req.Reviewer = flow.Lane{}
	}
	for k, v := range settings {
		if err := e.l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	return got.Model
}

// TestWriterModelTierKeyWins: seat.code-writer.model.<tier> overrides
// seat.code-writer.model for a run of that tier only, and the old key is the
// last resort.
func TestWriterModelTierKeyWins(t *testing.T) {
	all := map[string]string{
		"seat.code-writer.model.reviewed": "tier-model",
		"seat.code-writer.model":          "seat-model",
		"worker.model":                    "old-model",
	}
	if got := writerModelFor(t, flow.TierReviewed, all); got != "tier-model" {
		t.Errorf("reviewed run model = %q, want tier-model", got)
	}
	if got := writerModelFor(t, flow.TierSpec, all); got != "seat-model" {
		t.Errorf("spec run (another tier's key set) model = %q, want seat-model", got)
	}
	if got := writerModelFor(t, flow.TierSpec, map[string]string{"worker.model": "old-model"}); got != "old-model" {
		t.Errorf("old key model = %q, want old-model", got)
	}
}

// TestWriterModelEmptyTierIsOneShot: a request with no tier looks up the
// one-shot key.
func TestWriterModelEmptyTierIsOneShot(t *testing.T) {
	s := map[string]string{"seat.code-writer.model.one-shot": "quick", "seat.code-writer.model": "seat-model"}
	if got := writerModelFor(t, "", s); got != "quick" {
		t.Errorf("model = %q, want quick", got)
	}
}

// TestKeysOfTier: only the code writer has tier keys, first in the lookup order.
func TestKeysOfTier(t *testing.T) {
	got := keysOf(config.Project{}, seatWriter, "spec").model
	want := []string{"seat.code-writer.model.spec", "seat.code-writer.model", "worker.model"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("writer model keys = %v, want %v", got, want)
	}
	if got := keysOf(config.Project{}, seatReviewer, "spec").model; len(got) != 2 {
		t.Errorf("reviewer model keys = %v, want no tier key", got)
	}
}

// TestSetGetTierModelKey: set and get accept the tier key and refuse other
// four-part keys.
func TestSetGetTierModelKey(t *testing.T) {
	repo := filepath.Join(t.TempDir())
	a := New(Opts{})
	for _, tier := range []string{"one-shot", "reviewed", "spec"} {
		key := "seat.code-writer.model." + tier
		if err := a.Set(repo, key, "m-"+tier); err != nil {
			t.Fatalf("Set %s: %v", key, err)
		}
		if v, ok, err := a.Get(repo, key); err != nil || !ok || v != "m-"+tier {
			t.Errorf("Get %s = %q, %v, %v", key, v, ok, err)
		}
	}
	for _, key := range []string{"seat.code-writer.model.huge", "seat.code-reviewer.model.spec", "seat.code-writer.harness.spec", "seat.code-writer.model.spec.x"} {
		if err := a.Set(repo, key, "x"); err == nil {
			t.Errorf("Set %s: no error", key)
		}
	}
}
