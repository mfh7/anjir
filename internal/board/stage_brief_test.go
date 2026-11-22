package board

import (
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestBriefStage: the brief round is its own stage, built from the
// "brief-reviewer " dispatch and the "brief: " verdicts of the task.
func TestBriefStage(t *testing.T) {
	dispatch := timed{"dispatch", "brief-reviewer ", 0}
	ok := timed{"verdict", "brief: OK", 259} // the mockup's 4m19

	tests := []struct {
		name   string
		status string
		events []ledger.Event
		found  bool
		want   Stage
	}{
		{
			name:   "no brief event",
			status: "working",
			events: timeline(t,
				timed{"tier", "default: ", 0},
				timed{"dispatch", "worker ", 10},
				timed{"report", "", 500},
			),
		},
		{
			name:   "running",
			status: "working",
			events: timeline(t, dispatch),
			found:  true,
			want:   Stage{Name: "brief", State: StateActive, Start: secs(0)},
		},
		{
			name:   "OK after 4m19",
			status: "working",
			events: timeline(t, dispatch, ok),
			found:  true,
			want:   Stage{Name: "brief", State: StateDone, Start: secs(0), End: secs(259)},
		},
		{
			name:   "blocking",
			status: "working",
			events: timeline(t, dispatch, timed{"verdict", "brief: blocking: ", 100}),
			found:  true,
			want:   Stage{Name: "brief", State: StateFailed, Note: "blocking", Start: secs(0), End: secs(100)},
		},
		{
			name:   "skipped",
			status: "working",
			events: timeline(t, timed{"verdict", "brief: skipped", 0}),
			found:  true,
			want:   Stage{Name: "brief", State: StateDone, Note: "skipped", Start: secs(0), End: secs(0)},
		},
		{
			name:   "reused",
			status: "working",
			events: timeline(t, timed{"verdict", "brief: gaps of ", 0}),
			found:  true,
			want:   Stage{Name: "brief", State: StateDone, Note: NoteReused, Start: secs(0), End: secs(0)},
		},
		{
			name:   "second lane keeps the first start",
			status: "working",
			events: timeline(t,
				timed{"dispatch", "brief-reviewer ", 0},
				timed{"dispatch", "brief-reviewer ", 60},
				timed{"verdict", "brief: OK", 300},
			),
			found: true,
			want:  Stage{Name: "brief", State: StateDone, Start: secs(0), End: secs(300)},
		},
		{
			name:   "stopped while running",
			status: "stopped",
			events: timeline(t, dispatch),
			found:  true,
			want:   Stage{Name: "brief", State: StateFailed, Start: secs(0)},
		},
		{
			name:   "closed while running",
			status: "closed",
			events: timeline(t, dispatch),
			found:  true,
			want:   Stage{Name: "brief", State: StateFailed, Start: secs(0)},
		},
		{
			name:   "stopped after OK stays done",
			status: "stopped",
			events: timeline(t, dispatch, ok),
			found:  true,
			want:   Stage{Name: "brief", State: StateDone, Start: secs(0), End: secs(259)},
		},
		{
			name:   "no event time",
			status: "working",
			events: withoutTimes(timeline(t, dispatch, ok), ""),
			found:  true,
			want:   Stage{Name: "brief", State: StateDone},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := BriefStage(tc.status, tc.events)
			if ok != tc.found {
				t.Fatalf("found %v, want %v", ok, tc.found)
			}
			if got.Name != tc.want.Name || got.State != tc.want.State || got.Note != tc.want.Note {
				t.Errorf("stage %q %v note %q, want %q %v note %q",
					got.Name, got.State, got.Note, tc.want.Name, tc.want.State, tc.want.Note)
			}
			if !got.Start.Equal(tc.want.Start) || !got.End.Equal(tc.want.End) {
				t.Errorf("stage starts %v ends %v, want starts %v ends %v",
					got.Start, got.End, tc.want.Start, tc.want.End)
			}
		})
	}

	// Stages reads neither the brief dispatch nor the brief verdicts, so no grid
	// column appears beside today's stages.
	t.Run("Stages ignores brief lines", func(t *testing.T) {
		withBrief := timeline(t,
			timed{"dispatch", "brief-reviewer ", 0},
			timed{"verdict", "brief: OK", 259},
			timed{"dispatch", "worker ", 300},
			timed{"report", "", 400},
		)
		plain := slices.Delete(slices.Clone(withBrief), 0, 2)

		got := Stages("reviewed", "working", withBrief)
		if want := Stages("reviewed", "working", plain); !slices.Equal(got, want) {
			t.Errorf("Stages with brief lines %v, want %v", got, want)
		}
		if hasStage(got, "brief") {
			t.Errorf("Stages holds a brief stage: %v", got)
		}
	})
}
