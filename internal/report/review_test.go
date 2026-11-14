package report

import "testing"

// TestWaitingForReview covers all four combinations of the shared rule: only a
// filed report together with an active reviewer is a wait for the review.
func TestWaitingForReview(t *testing.T) {
	tests := []struct {
		name           string
		reportFiled    bool
		reviewerActive bool
		want           bool
	}{
		{"no report, no reviewer", false, false, false},
		{"no report, reviewer active", false, true, false},
		{"report filed, no reviewer", true, false, false},
		{"report filed, reviewer active", true, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WaitingForReview(tt.reportFiled, tt.reviewerActive); got != tt.want {
				t.Fatalf("WaitingForReview(%v, %v) = %v, want %v", tt.reportFiled, tt.reviewerActive, got, tt.want)
			}
		})
	}
}
