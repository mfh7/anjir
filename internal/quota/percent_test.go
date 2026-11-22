package quota

import (
	"strings"
	"testing"
	"time"
)

func pctLine(window string, pct float64) Line {
	return Line{Lane: "claude", Account: "a", Window: window, UsedPct: pct, HasUsedPct: true, Source: "api", State: "ok"}
}

func TestLeftPercent(t *testing.T) {
	early := utc(2026, 11, 22, 5, 0, 0)
	late := utc(2026, 11, 22, 9, 0, 0)
	cases := []struct {
		name      string
		lines     []Line
		percent   int
		reset     time.Time
		hasReset  bool
		stale     bool
		wantError string
	}{
		{
			name:     "highest used percent decides",
			lines:    []Line{pctLine("5h", 40), withReset(pctLine("1wk", 70.2), early)},
			percent:  30,
			reset:    early,
			hasReset: true,
		},
		{
			name: "used out of limit",
			lines: []Line{{Lane: "zai", Account: "-", Window: "5h", Used: 12, Limit: 100, HasUsed: true,
				Source: "api", State: "ok"}},
			percent: 88,
		},
		{
			name:    "ceiling keeps a partly used window",
			lines:   []Line{pctLine("5h", 99.5)},
			percent: 1,
		},
		{
			name:    "fully used is zero",
			lines:   []Line{pctLine("5h", 100)},
			percent: 0,
		},
		{
			name:    "over used clamps to zero",
			lines:   []Line{pctLine("5h", 120)},
			percent: 0,
		},
		{
			name:      "unknown state is unreadable",
			lines:     []Line{{Lane: "claude", Window: "5h", State: "unknown"}},
			wantError: "quota window 5h is unknown",
		},
		{
			name:      "expired state is unreadable",
			lines:     []Line{pctLine("5h", 10), {Lane: "claude", Window: "1wk", State: "expired"}},
			wantError: "quota window 1wk is expired",
		},
		{
			name:      "used without limit has no percent",
			lines:     []Line{{Lane: "zai", Window: "5h", Used: 5, HasUsed: true, Source: "api", State: "ok"}},
			wantError: "quota window 5h has no used percent",
		},
		{
			name:      "no lines",
			wantError: "no quota window",
		},
		{
			name:    "stale line counts and flags",
			lines:   []Line{withState(pctLine("1wk", 70), "stale")},
			percent: 30,
			stale:   true,
		},
		{
			name:     "tie takes the later reset",
			lines:    []Line{withReset(pctLine("5h", 100), early), withReset(pctLine("1wk", 100), late)},
			percent:  0,
			reset:    late,
			hasReset: true,
		},
		{
			name:    "tie with an unknown reset has none",
			lines:   []Line{pctLine("5h", 100), withReset(pctLine("1wk", 100), late)},
			percent: 0,
		},
		{
			name:    "tie with an unknown reset has none in the other order",
			lines:   []Line{withReset(pctLine("1wk", 100), late), pctLine("5h", 100)},
			percent: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, stale, err := Left(tc.lines)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got error %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Percent != tc.percent {
				t.Errorf("percent = %d, want %d", got.Percent, tc.percent)
			}
			if got.HasReset != tc.hasReset {
				t.Errorf("HasReset = %v, want %v", got.HasReset, tc.hasReset)
			}
			if tc.hasReset && !got.Reset.Equal(tc.reset) {
				t.Errorf("reset = %v, want %v", got.Reset, tc.reset)
			}
			if stale != tc.stale {
				t.Errorf("stale = %v, want %v", stale, tc.stale)
			}
		})
	}
}

func withReset(l Line, r time.Time) Line {
	l.Resets = r
	return l
}

func withState(l Line, state string) Line {
	l.State = state
	return l
}
