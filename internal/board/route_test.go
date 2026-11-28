package board

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestBuildRoutedStop: a stopped task whose newest event is a route is in
// WORKING with its route line; any later event puts it back in NEEDS YOU; a
// route on a task that is not stopped changes nothing.
func TestBuildRoutedStop(t *testing.T) {
	ev := func(kind, line string) ledger.Event { return ledger.Event{Task: "T-1", Kind: kind, Line: line} }
	for _, tt := range []struct {
		name      string
		status    string
		events    []ledger.Event
		group     string
		wantRoute string
	}{
		{"stop without route", "stopped", []ledger.Event{ev("escalate", "tests fail")}, GroupNeeds, ""},
		{"routed stop", "stopped", []ledger.Event{ev("escalate", "tests fail"), ev("route", "D-7: continue after T-9")}, GroupWorking, "D-7: continue after T-9"},
		{"event after the route", "stopped", []ledger.Event{ev("route", "D-7: continue after T-9"), ev("escalate", "refused again")}, GroupNeeds, ""},
		{"route on a working task", "working", []ledger.Event{ev("route", "D-7: x")}, GroupWorking, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tasks := []ledger.Task{{ID: "T-1", Title: "A task", Tier: "one-shot", Status: tt.status}}
			s := Build("/repo", tasks, nil, map[string][]ledger.Event{"T-1": tt.events})
			var got string
			var it Item
			for _, g := range s.Groups {
				for _, i := range g.Items {
					if i.ID == "T-1" {
						got, it = g.Name, i
					}
				}
			}
			if got != tt.group {
				t.Errorf("group = %q, want %q", got, tt.group)
			}
			if it.Route != tt.wantRoute {
				t.Errorf("Route = %q, want %q", it.Route, tt.wantRoute)
			}
		})
	}
}
