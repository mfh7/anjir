package loop

import (
	"testing"
	"time"
)

// TestHeartbeatStale checks the pure staleness rule: fresh is not stale, an
// old stamp is, unknown (zero) is not, exactly the bound is not, and a zero or
// negative bound means 10 minutes.
func TestHeartbeatStale(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		last       time.Time
		stallAfter time.Duration
		want       bool
	}{
		{"fresh", now.Add(-time.Minute), 10 * time.Minute, false},
		{"stale", now.Add(-11 * time.Minute), 10 * time.Minute, true},
		{"zero is unknown", time.Time{}, 10 * time.Minute, false},
		{"exactly equal is not stale", now.Add(-10 * time.Minute), 10 * time.Minute, false},
		{"one nanosecond over is stale", now.Add(-10*time.Minute - time.Nanosecond), 10 * time.Minute, true},
		{"negative bound means 10 minutes", now.Add(-9 * time.Minute), -time.Minute, false},
		{"negative bound stale", now.Add(-11 * time.Minute), -time.Minute, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := HeartbeatStale(now, tt.last, tt.stallAfter); got != tt.want {
				t.Errorf("HeartbeatStale(%v, %v, %v) = %v, want %v", now, tt.last, tt.stallAfter, got, tt.want)
			}
		})
	}
}

// TestFormatDuration checks the row rendering never shows a negative duration.
func TestFormatDuration(t *testing.T) {
	if got := formatDuration(30 * time.Minute); got != "30m0s" {
		t.Errorf("formatDuration(30m) = %q, want 30m0s", got)
	}
	if got := formatDuration(-time.Minute); got != "0s" {
		t.Errorf("formatDuration(-1m) = %q, want 0s", got)
	}
}
