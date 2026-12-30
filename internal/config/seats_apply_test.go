package config

import (
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// An inherited models list survives a table that sets no list or an empty one,
// and a non-empty list replaces it.
func TestApplyOverrideModelsInheritance(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	inherited := Seat{Models: []string{"a", "b"}}
	for name, o := range map[string]SeatOverride{
		"nil":   {},
		"empty": {Models: []string{}},
	} {
		if got := applyOverride(inherited, o).Models; !slices.Equal(got, []string{"a", "b"}) {
			t.Errorf("%s override: models = %v, want the inherited list", name, got)
		}
	}
	if got := applyOverride(inherited, SeatOverride{Models: []string{"c"}}).Models; !slices.Equal(got, []string{"c"}) {
		t.Errorf("non-empty override: models = %v, want [c]", got)
	}
}
