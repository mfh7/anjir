package seathold

import (
	"testing"
	"time"
)

// mapSettings is an in-memory Settings.
type mapSettings map[string]string

func (m mapSettings) Setting(key string) (string, bool, error) {
	v, ok := m[key]
	return v, ok, nil
}

var testNow = time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC)

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func TestHeldStates(t *testing.T) {
	since := testNow.Add(-time.Minute)
	tests := []struct {
		name   string
		values map[string]string
		want   bool
	}{
		{
			name:   "wrap-requested",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): stamp(since)},
			want:   true,
		},
		{
			name: "cleared with resumed different from since",
			values: map[string]string{
				StateKey("manager"): StateCleared, SinceKey("manager"): stamp(since),
				ResumedKey("manager"): stamp(since.Add(-time.Minute)),
			},
			want: true,
		},
		{
			name: "cleared with resumed equal to since",
			values: map[string]string{
				StateKey("manager"): StateCleared, SinceKey("manager"): stamp(since),
				ResumedKey("manager"): stamp(since),
			},
			want: false,
		},
		{
			name:   "stuck",
			values: map[string]string{StateKey("manager"): "stuck", SinceKey("manager"): stamp(since)},
			want:   false,
		},
		{
			name:   "normal",
			values: map[string]string{StateKey("manager"): "normal", SinceKey("manager"): stamp(since)},
			want:   false,
		},
		{
			name:   "unset",
			values: map[string]string{},
			want:   false,
		},
		{
			name:   "garbage since",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): "yesterday"},
			want:   false,
		},
		{
			name:   "held state older than HoldMax",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): stamp(testNow.Add(-HoldMax))},
			want:   false,
		},
		{
			name: "postponed clear past HoldMax",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): stamp(testNow.Add(-HoldMax)),
				HoldUntilKey("manager"): stamp(testNow.Add(time.Second))},
			want: true,
		},
		{
			name: "postponed hold lapsed",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): stamp(testNow.Add(-HoldMax)),
				HoldUntilKey("manager"): stamp(testNow)},
			want: false,
		},
		{
			name: "postponed hold of a cleared seat",
			values: map[string]string{StateKey("manager"): StateCleared, SinceKey("manager"): stamp(testNow.Add(-HoldMax)),
				HoldUntilKey("manager"): stamp(testNow.Add(time.Minute))},
			want: false,
		},
		{
			name: "garbage hold-until",
			values: map[string]string{StateKey("manager"): StateWrapRequested, SinceKey("manager"): stamp(testNow.Add(-HoldMax)),
				HoldUntilKey("manager"): "soon"},
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Held(mapSettings(tt.values), "manager", testNow)
			if err != nil {
				t.Fatalf("Held: %v", err)
			}
			if got != tt.want {
				t.Errorf("Held = %v, want %v", got, tt.want)
			}
			if from := HeldFrom(tt.values, "manager", testNow); from != tt.want {
				t.Errorf("HeldFrom = %v, want %v", from, tt.want)
			}
		})
	}
}

// TestWrapGraceOutlastsSend pins the ordering: a send that read the hold before
// the state write ends within MaxSend, before the wrap text at WrapGrace.
func TestWrapGraceOutlastsSend(t *testing.T) {
	if WrapGrace <= MaxSend {
		t.Fatalf("WrapGrace = %v, want more than MaxSend %v", WrapGrace, MaxSend)
	}
}
