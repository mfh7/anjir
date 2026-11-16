package watchdog

import "testing"

// TestStripMarkers proves the bookkeeping markers of a stored row are removed
// and nothing a person wrote is.
func TestStripMarkers(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{name: "plain", line: "escalate w8:p5: no output", want: "escalate w8:p5: no output"},
		{name: "run marker", line: "T-1 w8:p5: no output [run:7]", want: "T-1 w8:p5: no output"},
		{name: "run and dry-run", line: "T-1 w8:p5: no output [run:7] [dry-run]", want: "T-1 w8:p5: no output"},
		{name: "fingerprint", line: "decide w8:p5: allow? [fp:00ff12ab]", want: "decide w8:p5: allow?"},
		{name: "fingerprint dry-run", line: "decide w8:p5: allow? [fp:00ff12ab] [dry-run]", want: "decide w8:p5: allow?"},
		{name: "marker in the middle", line: "a [run:2] b", want: "a b"},
		{name: "no marker", line: "nudge w8:p5: you went idle", want: "nudge w8:p5: you went idle"},
		{name: "brackets kept", line: "T-1 w8:p5: see [a] and [tag] [run:1]", want: "T-1 w8:p5: see [a] and [tag]"},
		{name: "unterminated marker kept", line: "T-1 w8:p5: a [run:1", want: "T-1 w8:p5: a [run:1"},
		{name: "empty", line: "", want: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := StripMarkers(tc.line); got != tc.want {
				t.Errorf("StripMarkers(%q) = %q, want %q", tc.line, got, tc.want)
			}
		})
	}
}

// TestRunMarker proves a row that belongs to no run carries no marker.
func TestRunMarker(t *testing.T) {
	if got := RunMarker(0); got != "" {
		t.Errorf("RunMarker(0) = %q, want empty", got)
	}
	if got := RunMarker(12); got != " [run:12]" {
		t.Errorf("RunMarker(12) = %q, want %q", got, " [run:12]")
	}
}
