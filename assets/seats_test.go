package assets

import (
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isolateHome keeps the test away from any real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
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
	want := []string{"manager", "code-writer", "code-reviewer", "spec-writer", "plan-writer", "architect", "doc-writer", "doc-reviewer", "brief-reviewer", "brief-writer"}
	if !slices.Equal(names, want) {
		t.Errorf("seats = %v, want %v", names, want)
	}
	if got := Seats(); !slices.Equal(got, []string{"manager", "code-writer", "code-reviewer", "architect", "doc-writer", "doc-reviewer", "brief-writer"}) {
		t.Errorf("Seats() = %v", got)
	}
}

// TestBriefWriterSeat: the seat parses with does = write and its embedded
// skill, and it has no built-in lane: the brief model is the user's choice.
func TestBriefWriterSeat(t *testing.T) {
	isolateHome(t)
	all, err := BuiltinSeats()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(s BuiltinSeat) bool { return s.Name == "brief-writer" })
	if i < 0 {
		t.Fatal("the brief-writer seat is not built in")
	}
	s := all[i]
	if s.Position != "Brief Writer" || s.Duties == "" {
		t.Errorf("brief-writer = %+v, want a position and duties", s)
	}
	if s.Does != "write" || s.Skill != "brief-writer.md" {
		t.Errorf("brief-writer does = %q, skill = %q", s.Does, s.Skill)
	}
	if s.Harness != "" || s.Model != "" || s.Effort != "" || s.Actor != "" || len(s.Models) != 0 {
		t.Errorf("brief-writer has a built-in lane or models: %+v", s)
	}
	text, err := Skill("brief-writer")
	if err != nil {
		t.Fatalf("Skill(brief-writer): %v", err)
	}
	if !strings.Contains(text, "name: anjir2-brief-writer") {
		t.Errorf("brief-writer skill looks wrong: %.60q", text)
	}
}

// TestBriefReviewerSeatText: the brief-reviewer seat says the brief round
// blocks only on a concrete gap and is the only review of a brief.
func TestBriefReviewerSeatText(t *testing.T) {
	isolateHome(t)
	all, err := BuiltinSeats()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(s BuiltinSeat) bool { return s.Name == "brief-reviewer" })
	if i < 0 {
		t.Fatal("the brief-reviewer seat is not built in")
	}
	s := all[i]
	for _, want := range []string{"blocks only on a concrete gap", "is not the writer"} {
		if !strings.Contains(s.Duties, want) {
			t.Errorf("brief-reviewer duties lack %q: %q", want, s.Duties)
		}
	}
	for _, want := range []string{"the only review of a brief", "decided by the model"} {
		if !strings.Contains(s.Profile, want) {
			t.Errorf("brief-reviewer profile lacks %q: %q", want, s.Profile)
		}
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

// TestBuiltinSeatsTakeNoLanes: seat lane orders live only in .anjir2/project.toml.
func TestBuiltinSeatsTakeNoLanes(t *testing.T) {
	_, err := parseSeats("[seats.x]\nposition = \"X\"\nduties = \"d\"\nlanes = [{ harness = \"pi\", model = \"m1\" }]\n")
	if err == nil || !strings.Contains(err.Error(), `unknown key "seats.x.lanes`) {
		t.Fatalf("parseSeats with lanes: error = %v, want an unknown key", err)
	}
}
