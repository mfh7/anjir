package flow

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// TestReportFailureTimeoutNamesKey pins the whole worker-timeout line: it
// names the project.toml key and its range, so a stopped run tells the user
// where the limit is set.
func TestReportFailureTimeoutNamesKey(t *testing.T) {
	err := fmt.Errorf("wait: %w", context.DeadlineExceeded)
	for _, tc := range []struct {
		timeout time.Duration
		want    string
	}{
		{30 * time.Minute, "worker timeout after 30m0s (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)"},
		{90 * time.Minute, "worker timeout after 1h30m0s (set worker_timeout_minutes in .anjir2/project.toml, 1 to 240)"},
	} {
		if got := reportFailure(context.Background(), tc.timeout, err); got != tc.want {
			t.Errorf("reportFailure(%s) = %q, want %q", tc.timeout, got, tc.want)
		}
	}
}

// TestReportFailureOtherCausesUnchanged keeps the hint off the other causes.
func TestReportFailureOtherCausesUnchanged(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if got, want := reportFailure(cancelled, time.Minute, context.Canceled), "cancelled while waiting for the worker report"; got != want {
		t.Errorf("cancelled: got %q, want %q", got, want)
	}
	if got, want := reportFailure(context.Background(), time.Minute, fmt.Errorf("disk full")), "waiting for the worker report failed: disk full"; got != want {
		t.Errorf("other: got %q, want %q", got, want)
	}
}
