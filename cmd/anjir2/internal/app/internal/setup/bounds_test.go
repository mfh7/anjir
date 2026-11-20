package setup

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/harness"
)

// TestHarnessVersionAtMaxRunes: an 80-rune version is kept whole and an
// 81-rune one is cut to 80.
func TestHarnessVersionAtMaxRunes(t *testing.T) {
	h := harness.Harness{Name: "x", Cmd: "x", VersionArgs: []string{"--version"}}
	for _, n := range []int{maxVersionRunes, maxVersionRunes + 1} {
		line := strings.Repeat("v", n)
		run := func(context.Context, string, ...string) (string, error) {
			return line + "\n", nil
		}
		got := harnessVersion(context.Background(), h, run)
		if want := strings.Repeat("v", maxVersionRunes); got != want {
			t.Errorf("%d runes: version = %q, want %d runes", n, got, maxVersionRunes)
		}
	}
}

// TestActorLaneNoWorkstations: an actor without workstations falls back to
// the seat lane's harness, and with workstations the first one is used.
func TestActorLaneNoWorkstations(t *testing.T) {
	p := config.Project{
		Seats:  map[string]config.SeatOverride{"code-writer": {Actor: "A", Harness: "seat-harness"}},
		Actors: []config.Actor{{Name: "A", Model: "am"}},
	}
	value := func([]string) string { return "" }
	got := actorLane("code-writer", value, p, flow.Lane{Harness: "fallback"})
	if got.Harness != "seat-harness" || got.Model != "am" {
		t.Fatalf("lane = %+v, want the seat harness and the actor model", got)
	}

	p.Actors[0].Workstations = []string{"pi", "claude"}
	got = actorLane("code-writer", value, p, flow.Lane{Harness: "fallback"})
	if got.Harness != "pi" {
		t.Fatalf("lane = %+v, want the actor's first workstation pi", got)
	}
}
