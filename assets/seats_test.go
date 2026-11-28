package assets

import (
	"slices"
	"strings"
	"testing"
)

// isolateHome keeps the test away from any real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// TestBuiltinSeatsFile: the embedded file parses, lists the seats in order,
// and every skill key names an embedded file.
func TestBuiltinSeatsFile(t *testing.T) {
	isolateHome(t)
	all, err := BuiltinSeats()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range all {
		names = append(names, s.Name)
		if s.Position == "" || s.Duties == "" {
			t.Errorf("seat %s lacks a position or duties", s.Name)
		}
		if s.Harness != "" || s.Model != "" || s.Effort != "" || s.Actor != "" {
			t.Errorf("seat %s has a built-in lane; a lane is the user's choice", s.Name)
		}
		if s.Skill != "" {
			if _, err := Files.ReadFile("skills/" + s.Skill); err != nil {
				t.Errorf("seat %s: skill %s: %v", s.Name, s.Skill, err)
			}
		}
	}
	want := []string{"manager", "code-writer", "code-reviewer", "spec-writer", "plan-writer", "architect", "doc-writer", "doc-reviewer", "brief-reviewer"}
	if !slices.Equal(names, want) {
		t.Errorf("seats = %v, want %v", names, want)
	}
	if got := Seats(); !slices.Equal(got, []string{"manager", "code-writer", "code-reviewer", "architect", "doc-writer", "doc-reviewer"}) {
		t.Errorf("Seats() = %v", got)
	}
}

// TestBuiltinSeatsReturnsACopy: a caller that changes the result does not
// change the next one.
func TestBuiltinSeatsReturnsACopy(t *testing.T) {
	isolateHome(t)
	a, _ := BuiltinSeats()
	i := slices.IndexFunc(a, func(s BuiltinSeat) bool { return s.Name == "doc-writer" })
	a[i].Paths[0] = "changed"
	b, _ := BuiltinSeats()
	if b[i].Paths[0] == "changed" {
		t.Error("BuiltinSeats shares its paths with the caller")
	}
}

// TestParseSeatsRefusesAnUnknownKey: a key a seat does not take is an error.
func TestParseSeatsRefusesAnUnknownKey(t *testing.T) {
	isolateHome(t)
	_, err := parseSeats("[seats.x]\nposition = \"X\"\ncolor = \"red\"\n")
	if err == nil || !strings.Contains(err.Error(), "color") {
		t.Fatalf("parseSeats error = %v, want it to name the key color", err)
	}
}
