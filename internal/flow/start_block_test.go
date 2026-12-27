package flow

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// TestConfirmStartEndsOldBlock: an agent that is alive ends the api-block of
// the task's earlier agent once; one that never shows up leaves it open.
func TestConfirmStartEndsOldBlock(t *testing.T) {
	for _, c := range []struct {
		name  string
		kinds []string // the task's events before the start
		alive int      // the Wait call that sees the agent, 0 for none
		want  int      // api-clear events after the start
	}{
		{"open block", []string{"api-block", "lane", "dispatch"}, 1, 1},
		{"open block, alive after the relaunch", []string{"api-block"}, 2, 1},
		{"open block, agent never starts", []string{"api-block", "dispatch"}, 0, 0},
		{"cleared block", []string{"api-block", "api-clear"}, 1, 1},
		{"second block", []string{"api-block", "api-clear", "api-block"}, 1, 2},
		{"no block", []string{"dispatch"}, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			id, dir := seedStopped(t, e, reviewedReq())
			for _, k := range c.kinds {
				if err := e.led.AddEvent(id, k, k+" line"); err != nil {
					t.Fatal(err)
				}
			}
			e.herdr.waitFails = func(n int) error {
				if n == c.alive {
					return nil
				}
				return errors.New("herdr: agent_not_found")
			}
			note := func(kind, line string) error { return e.led.AddEvent(id, kind, line) }
			_, exit := e.deps.confirmStart(context.Background(), id, dir, []string{"fake-agent"}, "pane-1", "label", note)
			if (exit == nil) != (c.alive > 0) {
				t.Fatalf("exit = %+v with alive = %d", exit, c.alive)
			}
			if got := len(eventLines(t, e.led, id, "api-clear")); got != c.want {
				t.Errorf("api-clear events = %d, want %d", got, c.want)
			}
		})
	}
}

// TestLaneMoveEndsBlock: a review that moves to the next lane after a provider
// block writes the api-clear after the new reviewer's dispatch.
func TestLaneMoveEndsBlock(t *testing.T) {
	e := blockEnv(t, &blockLanes{blocked: map[string]bool{"alpha": true}})
	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	evs, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, ev := range evs {
		kinds = append(kinds, ev.Kind)
	}
	i := slices.Index(kinds, "api-block")
	want := []string{"api-block", "lane", "dispatch", "api-clear"}
	if i < 0 || len(kinds) < i+len(want) || !slices.Equal(kinds[i:i+len(want)], want) {
		t.Fatalf("event kinds = %q, want %q in a row", kinds, want)
	}
}
