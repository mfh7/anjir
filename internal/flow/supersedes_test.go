package flow

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

// TestSupersedesRecorded: a request that replaces a stopped task records the
// task once as its supersedes event, right after the tier line, and keeps it in
// the stored request that continue and resume read; a request without it
// records no such event.
func TestSupersedesRecorded(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := briefReq()
	r.Supersedes = "T-0"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := eventLines(t, e.led, id, "supersedes"); !slices.Equal(got, []string{"T-0"}) {
		t.Fatalf("supersedes events = %q, want [T-0]", got)
	}
	evs, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, ev := range evs {
		kinds = append(kinds, ev.Kind)
	}
	if i := slices.Index(kinds, "tier"); i < 0 || i+1 >= len(kinds) || kinds[i+1] != "supersedes" {
		t.Fatalf("event kinds = %q, want supersedes right after tier", kinds)
	}
	encoded, _, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: ok=%v err=%v", ok, err)
	}
	var stored Request
	if err := json.Unmarshal([]byte(encoded), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Supersedes != "T-0" {
		t.Fatalf("stored Supersedes = %q, want T-0", stored.Supersedes)
	}

	plain, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err != nil {
		t.Fatalf("plain Run: %v", err)
	}
	if got := eventLines(t, e.led, plain, "supersedes"); len(got) != 0 {
		t.Fatalf("supersedes events without the link = %q, want none", got)
	}
}
