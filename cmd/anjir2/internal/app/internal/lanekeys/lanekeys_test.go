package lanekeys

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The seat names of the built-in roles, as the tests pin them.
const (
	seatWriter   = "code-writer"
	seatReviewer = "code-reviewer"
)

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories, so no test
// of this package can reach a real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// TestSameModelTruthTable pins the rule of SameModel row by row: the model
// decides when both lanes name one, and the harness decides otherwise. Effort
// never matters.
func TestSameModelTruthTable(t *testing.T) {
	isolateHome(t)
	cases := []struct {
		name     string
		writer   flow.Lane
		reviewer flow.Lane
		want     bool
	}{
		{"same harness and same model", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "claude", Model: "sonnet"}, true},
		{"same harness, both models empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "claude"}, true},
		{"same harness, writer model empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "claude", Model: "sonnet"}, true},
		{"same harness, writer model set, reviewer empty", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "claude"}, true},
		{"different harness, same model string", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi", Model: "sonnet"}, true},
		{"different harness, different models", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi", Model: "opus"}, false},
		{"different harness, reviewer model empty", flow.Lane{Harness: "claude", Model: "sonnet"}, flow.Lane{Harness: "pi"}, false},
		{"different harness, writer model empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "pi", Model: "sonnet"}, false},
		{"different harness, both models empty", flow.Lane{Harness: "claude"}, flow.Lane{Harness: "pi"}, false},
		{"effort does not matter", flow.Lane{Harness: "claude", Model: "sonnet", Effort: "high"}, flow.Lane{Harness: "claude", Model: "sonnet", Effort: "low"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SameModel(c.writer, c.reviewer); got != c.want {
				t.Fatalf("SameModel(%+v, %+v) = %v, want %v", c.writer, c.reviewer, got, c.want)
			}
		})
	}
}

// TestKeysOfTier: only the code writer has tier keys, first in the lookup order.
func TestKeysOfTier(t *testing.T) {
	got := KeysOf(config.Project{}, seatWriter, "spec").Model
	want := []string{"seat.code-writer.model.spec", "seat.code-writer.model", "worker.model"}
	if len(got) != 3 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Errorf("writer model keys = %v, want %v", got, want)
	}
	if got := KeysOf(config.Project{}, seatReviewer, "spec").Model; len(got) != 2 {
		t.Errorf("reviewer model keys = %v, want no tier key", got)
	}
}
