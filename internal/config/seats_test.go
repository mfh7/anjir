package config_test

import (
	"os"
	"path/filepath"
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

// codeWriterProfile and codeReviewerProfile are the v1 profile texts of the two
// seats the flow uses; the other built-in seats are checked by shape.
const (
	codeWriterProfile   = "You are Code Writer on this team. Your job: writes code, configuration and tests to plan. Your limit: does not judge own work. You execute an approved plan task by task, keep diffs narrow, and stop when the task is done. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."
	codeReviewerProfile = "You are Code Reviewer on this team. Your job: independent review against the spec. Your limit: is not the change's author. You review a diff for logic against its specification and report findings with evidence. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."
)

func TestBuiltinSeatsCarryTheV1Definitions(t *testing.T) {
	want := map[string]struct{ position, duties string }{
		"project-manager": {"Project Manager", "coordination, state, routing, closing work; writes no work artifacts"},
		"code-writer":     {"Code Writer", "writes code, configuration and tests to plan; does not judge own work"},
		"code-reviewer":   {"Code Reviewer", "independent review against the spec; is not the change's author"},
		"spec-writer":     {"Spec Writer", "needs and evidence into a normative spec; takes no user decision"},
		"plan-writer":     {"Plan Writer", "spec and system state into a work plan; changes no spec decision"},
		"architect":       {"Architect", "checks design notes and specs against the goal, reads the diff of every ticket, decides reversible choices, sends irreversible ones to the user; writes no work artifacts"},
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
		head := "You are " + w.position + " on this team. Your job: "
		if !strings.HasPrefix(s.Profile, head) || !strings.HasSuffix(s.Profile, "never by a seat or actor name.") {
			t.Errorf("Seat(%q) profile = %q, want the v1 profile of %s", name, s.Profile, w.position)
		}
	}
	if s, _ := p.Seat("code-writer"); s.Profile != codeWriterProfile {
		t.Errorf("code-writer profile = %q, want the v1 text", s.Profile)
	}
	if s, _ := p.Seat("code-reviewer"); s.Profile != codeReviewerProfile {
		t.Errorf("code-reviewer profile = %q, want the v1 text", s.Profile)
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
	if r.Lane != (config.Lane{Harness: "claude", Effort: "high"}) || r.Profile != codeReviewerProfile {
		t.Errorf("reviewer override = %+v, want harness and effort set, profile kept", r)
	}
}

func TestSeatsSectionAbsentLoadsAsBefore(t *testing.T) {
	p, err := loadSeats(t, "quota_threshold = 30\n[[roster]]\nharness = \"pi\"\nmodel = \"m2\"\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.QuotaThreshold != 30 || len(p.Roster) != 1 || p.Roster[0] != (config.Lane{Harness: "pi", Model: "m2"}) {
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
