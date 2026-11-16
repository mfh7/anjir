package app

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestRosterEffortNoMatchStaysEmpty: rosterEffort keeps a set effort, and
// returns empty for an empty model or a lane no roster entry matches.
func TestRosterEffortNoMatchStaysEmpty(t *testing.T) {
	roster := []config.Lane{
		{Harness: "pi", Model: "m1", Effort: "first"},
		{Harness: "pi", Model: "m1", Effort: "second"},
		{Harness: "pi", Model: "m2", Effort: "other"},
	}
	cases := []struct {
		name string
		lane flow.Lane
		want string
	}{
		{"no matching harness and model", flow.Lane{Harness: "claude", Model: "m1"}, ""},
		{"empty model", flow.Lane{Harness: "pi"}, ""},
		{"set effort", flow.Lane{Harness: "pi", Model: "m2", Effort: "flag"}, "flag"},
		{"first matching lane", flow.Lane{Harness: "pi", Model: "m1"}, "first"},
	}
	for _, c := range cases {
		if got := rosterEffort(roster, c.lane); got != c.want {
			t.Errorf("%s: rosterEffort = %q, want %q", c.name, got, c.want)
		}
	}
}
