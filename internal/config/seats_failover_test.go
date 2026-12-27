package config_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestSeatFailoverFromProject: no seat has a failover list of its own in the
// binary, and an empty one stays unset, on a seat that reviews too; a list
// becomes the seat's Failover and leaves its Order alone, and any model passes
// while no models list applies; a list on a seat that does not write, a bad
// entry and a model the seat's own or inherited models list refuses are load
// errors.
func TestSeatFailoverFromProject(t *testing.T) {
	isolateHome(t)
	for _, text := range []string{"", "[seats.code-writer]\nfailover = []\n[seats.code-reviewer]\nfailover = []\n"} {
		p, err := loadSeats(t, text)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range p.SeatNames() {
			if s, _ := p.Seat(name); len(s.Failover) != 0 {
				t.Errorf("%q: Seat(%q).Failover = %+v, want none", text, name, s.Failover)
			}
		}
	}
	p, err := loadSeats(t, "[seats.code-writer]\nmodels = [\"m1\", \"m2\"]\nfailover = [{ harness = \"pi\", model = \"m2\", effort = \"low\" }, { harness = \"claude\", model = \"m1\" }]\n")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := p.Seat("code-writer")
	if want := []config.Lane{{Harness: "pi", Model: "m2", Effort: "low"}, {Harness: "claude", Model: "m1"}}; !slices.Equal(s.Failover, want) {
		t.Errorf("Failover = %+v, want %+v", s.Failover, want)
	}
	if len(s.Order) != 0 {
		t.Errorf("Order = %+v, want none: failover is no launch order", s.Order)
	}
	if _, err := loadSeats(t, "[seats.code-writer]\nfailover = [{ harness = \"pi\", model = \"m9\" }]\n"); err != nil {
		t.Errorf("no models list: %v", err)
	}
	for _, tc := range []struct{ name, extra, want string }{
		{"no model", "[seats.code-writer]\nfailover = [{ harness = \"pi\" }]\n", "failover entry at index 0 needs a harness and a model"},
		{"no harness", "[seats.code-writer]\nfailover = [{ model = \"m1\" }]\n", "failover entry at index 0 needs a harness and a model"},
		{"unknown entry key", "[seats.code-writer]\nfailover = [{ harness = \"pi\", model = \"m1\", actor = \"a\" }]\n", `unknown key "actor" in a failover entry of seat "code-writer"`},
		{"model not allowed", "[seats.code-writer]\nmodels = [\"m1\"]\nfailover = [{ harness = \"pi\", model = \"m1\" }, { harness = \"pi\", model = \"m2\" }]\n", "failover entry at index 1 has the model m2, which the seat's models list does not allow"},
		{"inherited models", "[seat_defaults.write]\nmodels = [\"m1\"]\n[seats.code-writer]\nmodels = []\nfailover = [{ harness = \"pi\", model = \"m2\" }]\n", "failover entry at index 0 has the model m2, which the seat's models list does not allow"},
		{"a seat with no does", "[seats.manager]\nfailover = [{ harness = \"pi\", model = \"m1\" }]\n", "failover is only for a seat that writes"},
		{"a seat that reviews", "[seats.code-reviewer]\nfailover = [{ harness = \"pi\", model = \"m1\" }]\n", "failover is only for a seat that writes"},
	} {
		if _, err := loadSeats(t, tc.extra); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
	}
}
