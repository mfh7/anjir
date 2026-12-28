package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadSeats writes a project.toml with the given extra lines and loads it.
func loadSeats(t *testing.T, extra string) (config.Project, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"go test ./...\"\n" + extra
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

func TestBuiltinSeatsCarryTheV1Definitions(t *testing.T) {
	want := map[string]struct{ position, duties string }{
		"manager":       {"Project Manager", "coordination, state, routing, closing work; writes no work artifacts"},
		"code-writer":   {"Code Writer", "writes code, configuration and tests to plan; does not judge own work"},
		"code-reviewer": {"Code Reviewer", "independent review against the spec; is not the change's author"},
		"spec-writer":   {"Spec Writer", "needs and evidence into a normative spec; takes no user decision"},
		"plan-writer":   {"Plan Writer", "spec and system state into a work plan; changes no spec decision"},
		"architect":     {"Architect", "checks design notes and specs against the goal, reads a ticket's diff only for security or data work or after a blocking review, decides reversible choices, sends irreversible ones to the user; writes no work artifacts"},
	}
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, w := range want {
		s, ok := p.Seat(name)
		if !ok {
			t.Fatalf("Seat(%q) is missing", name)
		}
		if s.Name != name || s.Position != w.position || s.Duties != w.duties {
			t.Errorf("Seat(%q) = name %q position %q duties %q, want position %q duties %q",
				name, s.Name, s.Position, s.Duties, w.position, w.duties)
		}
		if !strings.HasSuffix(s.PromptProfile(), s.Profile) || !strings.HasPrefix(s.PromptProfile(), "You are "+w.position+" on this team. Your duties: "+w.duties+".") {
			t.Errorf("Seat(%q) prompt profile = %q", name, s.PromptProfile())
		}
	}
	if _, ok := p.Seat("worker"); ok {
		t.Error("Seat(worker) exists; the old slot names are not seats")
	}
	if _, ok := p.Seat("senior-advisor"); ok {
		t.Error("a v1 seat that is not built exists")
	}
}

func TestSeatOverrideChangesOnlyTheKeysItSets(t *testing.T) {
	base, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	def, _ := base.Seat("code-writer")

	p, err := loadSeats(t, "\n[seats.code-writer]\nmodel = \"m9\"\n")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := p.Seat("code-writer")
	if s.Lane != (config.Lane{Model: "m9"}) {
		t.Errorf("Lane = %+v, want only model m9", s.Lane)
	}
	if s.Profile != def.Profile || s.Position != def.Position || s.Duties != def.Duties {
		t.Errorf("model override changed the profile, position or duties: %+v", s)
	}

	p, err = loadSeats(t, "\n[seats.code-writer]\nprofile = \"my writer\"\n")
	if err != nil {
		t.Fatal(err)
	}
	s, _ = p.Seat("code-writer")
	if s.Profile != "my writer" || s.Lane != (config.Lane{}) || s.Position != def.Position {
		t.Errorf("profile override = %+v, want only the profile changed", s)
	}

	p, err = loadSeats(t, "\n[seats.code-reviewer]\nharness = \"claude\"\neffort = \"high\"\n")
	if err != nil {
		t.Fatal(err)
	}
	r, _ := p.Seat("code-reviewer")
	if r.Lane != (config.Lane{Harness: "claude", Effort: "high"}) || r.Profile == "" || !strings.HasPrefix(r.Profile, "You review a diff") {
		t.Errorf("reviewer override = %+v, want harness and effort set, profile kept", r)
	}
}

func TestSeatsSectionAbsentLoadsAsBefore(t *testing.T) {
	p, err := loadSeats(t, "[[roster]]\nharness = \"pi\"\nmodel = \"m2\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Roster) != 1 || p.Roster[0] != (config.Lane{Harness: "pi", Model: "m2"}) {
		t.Errorf("Load = %+v, want the same fields as before seats", p)
	}
	if s, _ := p.Seat("code-writer"); s.Lane != (config.Lane{}) {
		t.Errorf("a file without [seats] gives the writer a lane: %+v", s.Lane)
	}
}

func TestUnknownSeatInProjectIsAnError(t *testing.T) {
	_, err := loadSeats(t, "\n[seats.nobody]\nharness = \"pi\"\n")
	if err == nil || !strings.Contains(err.Error(), `"nobody"`) {
		t.Fatalf("Load error = %v, want it to name the unknown seat nobody", err)
	}
}

func TestUnknownSeatKeyIsAnError(t *testing.T) {
	_, err := loadSeats(t, "\n[seats.code-writer]\ncolor = \"red\"\n")
	if err == nil || !strings.Contains(err.Error(), `"color"`) {
		t.Fatalf("Load error = %v, want it to name the unknown key color", err)
	}
}

func TestInitWritesNoSeats(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Init(dir, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	want := "test_cmd = \"go test ./...\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n"
	if string(b) != want {
		t.Errorf("Init wrote %q, want exactly the three keys %q", b, want)
	}
}

func TestActorsParsingAndValidation(t *testing.T) {
	t.Run("valid actor", func(t *testing.T) {
		p, err := loadSeats(t, `
[[actors]]
name = "Sule"
model = "gpt-6.1-sol"
effort = "high"
workstations = ["pi", "codex"]
`)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		actor, ok := p.Actor("Sule")
		if !ok {
			t.Fatal("Actor(Sule) not found")
		}
		if actor.Name != "Sule" || actor.Model != "gpt-6.1-sol" || actor.Effort != "high" {
			t.Errorf("actor = %+v", actor)
		}
		if len(actor.Workstations) != 2 || actor.Workstations[0] != "pi" || actor.Workstations[1] != "codex" {
			t.Errorf("workstations = %v", actor.Workstations)
		}
	})

	t.Run("actor name is case-insensitive", func(t *testing.T) {
		p, err := loadSeats(t, `[[actors]]
name = "Sule"
model = "m"
workstations = ["pi"]
`)
		if err != nil {
			t.Fatal(err)
		}
		_, ok := p.Actor("sule")
		if !ok {
			t.Error("Actor(sule) should be found (case-insensitive)")
		}
		_, ok = p.Actor("SULE")
		if !ok {
			t.Error("Actor(SULE) should be found (case-insensitive)")
		}
	})

	t.Run("empty actor name is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[[actors]]
model = "m"
workstations = ["pi"]
`)
		if err == nil || !strings.Contains(err.Error(), "name is required") {
			t.Fatalf("Load error = %v, want name is required", err)
		}
	})

	t.Run("duplicate actor name is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[[actors]]
name = "Sule"
model = "m"
workstations = ["pi"]
[[actors]]
name = "sule"
model = "m2"
workstations = ["claude"]
`)
		if err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("Load error = %v, want duplicate error", err)
		}
	})

	t.Run("empty actor model is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[[actors]]
name = "Sule"
workstations = ["pi"]
`)
		if err == nil || !strings.Contains(err.Error(), "model is required") {
			t.Fatalf("Load error = %v, want model is required", err)
		}
	})

	t.Run("no workstations is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[[actors]]
name = "Sule"
model = "m"
`)
		if err == nil || !strings.Contains(err.Error(), "at least one workstation") {
			t.Fatalf("Load error = %v, want at least one workstation", err)
		}
	})

	t.Run("empty workstation in list is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[[actors]]
name = "Sule"
model = "m"
workstations = ["pi", ""]
`)
		if err == nil || !strings.Contains(err.Error(), "workstation at index") {
			t.Fatalf("Load error = %v, want workstation error", err)
		}
	})
}

func TestSeatActorReference(t *testing.T) {
	t.Run("seat references actor from file", func(t *testing.T) {
		p, err := loadSeats(t, `
[[actors]]
name = "Sule"
model = "gpt-6.1-sol"
workstations = ["pi"]

[seats.code-writer]
actor = "Sule"
`)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		s, ok := p.Seat("code-writer")
		if !ok {
			t.Fatal("Seat(code-writer) not found")
		}
		if s.Lane.Actor != "Sule" {
			t.Errorf("seat actor = %q, want Sule", s.Lane.Actor)
		}
	})

	t.Run("unknown actor reference is an error", func(t *testing.T) {
		_, err := loadSeats(t, `[seats.code-writer]
actor = "Unknown"
`)
		if err == nil || !strings.Contains(err.Error(), `references unknown actor`) {
			t.Fatalf("Load error = %v, want unknown actor error", err)
		}
	})
}

// TestSeatLanesFromProject: no seat has a lane order of its own in the
// binary; a [seats.<name>] lanes list becomes the seat's Order, entry by entry,
// for a built-in seat and a new one; an entry without a harness or a model and
// any other entry key (an actor, even empty, or a nested key) are load errors.
func TestSeatLanesFromProject(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range p.SeatNames() {
		if s, _ := p.Seat(name); len(s.Order) != 0 {
			t.Errorf("Seat(%q).Order = %+v, want none without project lanes", name, s.Order)
		}
	}
	p, err = loadSeats(t, "[seats.brief-reviewer]\nlanes = [{ harness = \"pi\", model = \"m1\", effort = \"high\" }, { harness = \"claude\", model = \"m2\" }]\n"+
		"[seats.ops]\nposition = \"Ops\"\nduties = \"runs things\"\ndoes = \"write\"\nlanes = [{ harness = \"codex\", model = \"m3\" }]\n")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]config.Lane{
		"brief-reviewer": {{Harness: "pi", Model: "m1", Effort: "high"}, {Harness: "claude", Model: "m2"}},
		"ops":            {{Harness: "codex", Model: "m3"}},
		"doc-writer":     nil,
	}
	for name, w := range want {
		s, _ := p.Seat(name)
		if !slices.Equal(s.Order, w) {
			t.Errorf("Seat(%q).Order = %+v, want %+v", name, s.Order, w)
		}
	}
	for _, tc := range []struct{ name, extra, want string }{
		{"no model", "[seats.doc-writer]\nlanes = [{ harness = \"pi\" }]\n", `seat "doc-writer" in`},
		{"no harness", "[seats.doc-writer]\nlanes = [{ model = \"m1\" }]\n", "lanes entry at index 0 needs a harness and a model"},
		{"actor", "[seats.doc-writer]\nlanes = [{ harness = \"pi\", model = \"m1\", actor = \"a\" }]\n", `unknown key "actor" in a lanes entry of seat "doc-writer"`},
		{"empty actor", "[seats.doc-writer]\nlanes = [{ harness = \"pi\", model = \"m1\", actor = \"\" }]\n", `unknown key "actor" in a lanes entry of seat "doc-writer"`},
		{"unknown entry key", "[seats.doc-writer]\nlanes = [{ harness = \"pi\", model = \"m1\", weight = 3 }]\n", `unknown key "weight" in a lanes entry of seat "doc-writer"`},
		{"nested entry key", "[seats.doc-writer]\nlanes = [{ harness = \"pi\", model = \"m1\", weight.nested = 3 }]\n", `unknown key "weight.nested" in a lanes entry of seat "doc-writer"`},
	} {
		if _, err := loadSeats(t, tc.extra); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", tc.name, err, tc.want)
		}
	}
}
