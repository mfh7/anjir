package flow

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// TestStartRecordsLaunchLanes: the launch-lane lines of a request become
// dispatch events after the tier line, once, in the order of the list; with
// Supersedes and a required test named they come after the required and
// supersedes lines; a continue of a stopped task whose stored request carries
// lines writes none.
func TestStartRecordsLaunchLanes(t *testing.T) {
	lines := []string{
		"launch lane: claude/m1 -> pi/m2: 0 percent left",
		"launch lane: seat spec-writer -> codex/m3: no workstation of its actor passes its quota check",
	}
	for _, tc := range []struct {
		name       string
		mode       string
		lines      []string
		supersedes string
		required   []string
		wantKinds  []string
		wantLaunch []string
	}{
		{
			name: "launch records them after the tier line, once, in order", mode: "run", lines: lines,
			wantKinds:  []string{"tier", "dispatch", "dispatch", "dispatch", "report", "test", "merge"},
			wantLaunch: lines,
		},
		{
			name: "required and supersedes come before the launch lines", mode: "note", lines: lines,
			supersedes: "T-0", required: []string{"TestStartRecordsLaunchLanes"},
			wantKinds:  []string{"tier", "required", "supersedes", "dispatch", "dispatch"},
			wantLaunch: lines,
		},
		{
			name: "a continue of a stored request writes none", mode: "continue", lines: lines,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gotKinds, gotLaunch []string
			switch tc.mode {
			case "run":
				e := newEnv(t)
				e.herdr.onRun = e.workerReports("did it")
				r := scoped()
				r.LaunchLanes = tc.lines
				id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				for _, kind := range kinds(t, e.led, id) {
					if kind != "checkpoint" && kind != "cause" {
						gotKinds = append(gotKinds, kind)
					}
				}
				for _, line := range eventLines(t, e.led, id, "dispatch") {
					if strings.HasPrefix(line, "launch lane: ") {
						gotLaunch = append(gotLaunch, line)
					}
				}
			case "note":
				note := func(kind, line string) error {
					gotKinds = append(gotKinds, kind)
					if kind == "dispatch" {
						gotLaunch = append(gotLaunch, line)
					}
					return nil
				}
				r := Request{Title: "T", Supersedes: tc.supersedes, RequiredTests: tc.required, LaunchLanes: tc.lines}
				if err := noteStart(note, r); err != nil {
					t.Fatalf("noteStart: %v", err)
				}
			case "continue":
				e := newEnv(t)
				withOther(&e)
				r := reviewedReq()
				r.LaunchLanes = tc.lines
				id, _ := seedStopped(t, e, r)
				addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
				addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
				e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
				if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
					t.Fatalf("Continue: %v", err)
				}
				dispatches := eventLines(t, e.led, id, "dispatch")
				if len(dispatches) != 2 {
					t.Fatalf("dispatch events = %q, want the continue's two", dispatches)
				}
				for _, line := range dispatches {
					if strings.HasPrefix(line, "launch lane: ") {
						gotLaunch = append(gotLaunch, line)
					}
				}
			}
			if len(tc.wantKinds) > 0 && !slices.Equal(gotKinds, tc.wantKinds) {
				t.Errorf("event kinds = %q, want %q", gotKinds, tc.wantKinds)
			}
			if !slices.Equal(gotLaunch, tc.wantLaunch) {
				t.Errorf("launch lane events = %q, want %q", gotLaunch, tc.wantLaunch)
			}
		})
	}
}
