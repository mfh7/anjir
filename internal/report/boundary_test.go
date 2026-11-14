package report

import "testing"

// A stamp of 0 is a valid stamp: stampOf accepts "0.txt" and "0.read" for the
// worker and "0.reviewer.txt" for the reviewer, and it still refuses a negative
// stamp.
func TestStampOfAcceptsZeroAndRefusesNegative(t *testing.T) {
	cases := []struct {
		name string
		file string
		role string
		want int64
		ok   bool
	}{
		{"zero worker", "0.txt", "", 0, true},
		{"zero consumed worker", "0.read", "", 0, true},
		{"zero reviewer", "0.reviewer.txt", "reviewer", 0, true},
		{"negative worker", "-1.txt", "", 0, false},
		{"negative reviewer", "-1.reviewer.txt", "reviewer", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := stampOf(tc.file, tc.role)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("stampOf(%q, %q) = %d, %v; want %d, %v", tc.file, tc.role, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// A worker report is named by digits only. A bare ".txt" has an empty stamp and
// is not a worker report; a name of digits is.
func TestMatchesRoleWorkerNeedsDigits(t *testing.T) {
	if matchesRole(".txt", "") {
		t.Fatal(`matchesRole(".txt", "") = true; an empty stamp is not a worker report`)
	}
	for _, name := range []string{"0.txt", "7.txt", "1700000000000000000.txt"} {
		if !matchesRole(name, "") {
			t.Fatalf("matchesRole(%q, \"\") = false; want true", name)
		}
	}
}
