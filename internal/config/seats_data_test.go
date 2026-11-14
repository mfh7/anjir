package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories, so no test
// of seats reads or writes a real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// oldSeats is the data of the six seats as the Go literal held it before the
// seats became data, pinned here as literals.
var oldSeats = []struct{ name, position, duties, profile string }{
	{"project-manager", "Project Manager", "coordination, state, routing, closing work; writes no work artifacts", "You are Project Manager on this team. Your job: coordination, state, routing, closing work. Your limit: writes no work artifacts. You keep the project state, route each piece of work to the seat that fits it, and close finished work. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
	{"code-writer", "Code Writer", "writes code, configuration and tests to plan; does not judge own work", "You are Code Writer on this team. Your job: writes code, configuration and tests to plan. Your limit: does not judge own work. You execute an approved plan task by task, keep diffs narrow, and stop when the task is done. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
	{"code-reviewer", "Code Reviewer", "independent review against the spec; is not the change's author", "You are Code Reviewer on this team. Your job: independent review against the spec. Your limit: is not the change's author. You review a diff for logic against its specification and report findings with evidence. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
	{"spec-writer", "Spec Writer", "needs and evidence into a normative spec; takes no user decision", "You are Spec Writer on this team. Your job: needs and evidence into a normative spec. Your limit: takes no user decision. You write numbered requirements with matching acceptance criteria, based on checked facts. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
	{"plan-writer", "Plan Writer", "spec and system state into a work plan; changes no spec decision", "You are Plan Writer on this team. Your job: spec and system state into a work plan. Your limit: changes no spec decision. You write ordered tasks with files, tests and expected results for the approved specification. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
	{"architect", "Architect", "checks design notes and specs against the goal, reads the diff of every ticket, decides reversible choices, sends irreversible ones to the user; writes no work artifacts", "You are Architect on this team. Your job: checks design notes and specs against the goal, reads the diff of every ticket, decides reversible choices, sends irreversible ones to the user. Your limit: writes no work artifacts. You are an active guard: you keep the work inside the goal, you say OK or blocking with a reason, and you never merge, commit, push, rebuild or install. Your model policy lists the models that may fill this seat; independence between author and reviewer is decided by the model, never by a seat or actor name."},
}

// TestBuiltinSeatsLoad: the embedded file reads, the six old seats come back
// with the old name, position, duties and profile, in the old order, and
// the doc-writer follows them.
func TestBuiltinSeatsLoad(t *testing.T) {
	isolateHome(t)
	if err := config.BuiltinLoadError(); err != nil {
		t.Fatal(err)
	}
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	names := config.SeatNames()
	if len(names) != len(oldSeats)+1 || names[len(names)-1] != "doc-writer" {
		t.Fatalf("SeatNames() = %v, want the six old seats and then doc-writer", names)
	}
	for i, w := range oldSeats {
		if names[i] != w.name {
			t.Errorf("SeatNames()[%d] = %q, want %q", i, names[i], w.name)
		}
		s, ok := p.Seat(w.name)
		if !ok {
			t.Fatalf("Seat(%q) is missing", w.name)
		}
		if s.Name != w.name || s.Position != w.position || s.Duties != w.duties || s.Profile != w.profile {
			t.Errorf("Seat(%q) = %+v, want position %q duties %q profile %q", w.name, s, w.position, w.duties, w.profile)
		}
		if s.Lane != (config.Lane{}) {
			t.Errorf("Seat(%q) has a built-in lane %+v; a lane is the user's choice", w.name, s.Lane)
		}
	}
}

// TestBuiltinDoesAndDocWriter: only the code-writer writes among the old seats,
// only the code-reviewer reviews, and the doc-writer is the data D-141 gives.
func TestBuiltinDoesAndDocWriter(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, does := range map[string]string{
		"project-manager": "", "code-writer": "write", "code-reviewer": "review",
		"spec-writer": "", "plan-writer": "", "architect": "",
	} {
		if s, _ := p.Seat(name); s.Does != does {
			t.Errorf("Seat(%q).Does = %q, want %q", name, s.Does, does)
		}
	}
	d, ok := p.Seat("doc-writer")
	if !ok {
		t.Fatal("Seat(doc-writer) is missing")
	}
	if d.Position != "Doc Writer" || d.Duties != "writes documents for new readers; uses the humanizer skill when it is available" ||
		d.Does != "write" || d.Tier != "reviewed" || d.Reviewer != "code-reviewer" {
		t.Errorf("doc-writer = %+v", d)
	}
	if !slices.Equal(d.Paths, []string{"README.md", "docs/**", "CHANGELOG.md", "SECURITY.md"}) {
		t.Errorf("doc-writer paths = %v", d.Paths)
	}
	if d.Lane != (config.Lane{}) || d.Skill != "" {
		t.Errorf("doc-writer has a lane or a skill: %+v", d)
	}
	if want := "You are Doc Writer on this team. Your job: writes documents for new readers; uses the humanizer skill when it is available."; d.Profile != want {
		t.Errorf("doc-writer profile = %q, want %q", d.Profile, want)
	}
	if !p.IsWriterSeat("doc-writer") || !p.IsWriterSeat("code-writer") || p.IsWriterSeat("code-reviewer") || p.IsWriterSeat("architect") || p.IsWriterSeat("nobody") {
		t.Error("IsWriterSeat does not follow does = write")
	}
}

// TestSeatTableOverridesABuiltInKey: a table with a built-in name changes only
// the keys it sets, the new keys included.
func TestSeatTableOverridesABuiltInKey(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[seats.doc-writer]\nharness = \"claude\"\nmodel = \"opus\"\ntier = \"spec\"\npaths = [\"guide/**\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	d, _ := p.Seat("doc-writer")
	if d.Lane != (config.Lane{Harness: "claude", Model: "opus"}) || d.Tier != "spec" || !slices.Equal(d.Paths, []string{"guide/**"}) {
		t.Errorf("doc-writer = %+v", d)
	}
	if d.Position != "Doc Writer" || d.Reviewer != "code-reviewer" || d.Does != "write" {
		t.Errorf("an override changed a key it did not set: %+v", d)
	}
}

const newSeat = "\n[seats.%s]\nposition = \"Test Writer\"\nduties = \"writes tests\"\ndoes = \"write\"\n"

// TestNewSeatNeedsItsKeys: a new name defines a seat that must set position,
// duties and does; with them it loads, takes the default profile and is listed
// after the built-in seats.
func TestNewSeatNeedsItsKeys(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, strings.Replace(newSeat, "%s", "test-writer", 1)+"paths = [\"internal/**/*_test.go\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.Seat("test-writer")
	if !ok || s.Position != "Test Writer" || s.Does != "write" {
		t.Fatalf("Seat(test-writer) = %+v, %v", s, ok)
	}
	if want := "You are Test Writer on this team. Your job: writes tests."; s.Profile != want {
		t.Errorf("profile = %q, want %q", s.Profile, want)
	}
	names := p.SeatNames()
	if names[len(names)-1] != "test-writer" || len(names) != len(config.SeatNames())+1 {
		t.Errorf("SeatNames() = %v, want the built-in seats and then test-writer", names)
	}
	if _, ok := (config.Project{}).Seat("test-writer"); ok {
		t.Error("a project seat leaked into the built-in seats")
	}
	for _, missing := range []string{"position", "duties", "does"} {
		var lines []string
		for _, l := range strings.Split(strings.Replace(newSeat, "%s", "test-writer", 1), "\n") {
			if !strings.HasPrefix(l, missing+" ") {
				lines = append(lines, l)
			}
		}
		_, err := loadSeats(t, strings.Join(lines, "\n"))
		if err == nil || !strings.Contains(err.Error(), "missing "+missing) || !strings.Contains(err.Error(), `"test-writer"`) {
			t.Errorf("without %s: error = %v, want it to name the seat and the missing key", missing, err)
		}
	}
}

// TestSeatTableErrors: each bad table is a load error that names the file and
// the key or seat.
func TestSeatTableErrors(t *testing.T) {
	isolateHome(t)
	cases := []struct{ name, extra, want string }{
		{"unknown key", "\n[seats.code-writer]\ncolor = \"red\"\n", `unknown key "color"`},
		{"unknown key in a new seat", strings.Replace(newSeat, "%s", "tw", 1) + "flavor = \"x\"\n", `unknown key "flavor"`},
		{"bad name, capital", strings.Replace(newSeat, "%s", "Test", 1), `bad seat name "Test"`},
		{"bad name, underscore", strings.Replace(newSeat, "%s", "a_b", 1), `bad seat name "a_b"`},
		{"bad name, leading digit", strings.Replace(newSeat, "%s", "1a", 1), `bad seat name "1a"`},
		{"unknown reviewer", "\n[seats.code-writer]\nreviewer = \"nobody\"\n", `unknown reviewer "nobody"`},
		{"reviewer that does not review", "\n[seats.code-writer]\nreviewer = \"architect\"\n", `reviewer "architect" does not review`},
		{"reviewer that writes", "\n[seats.doc-writer]\nreviewer = \"code-writer\"\n", `reviewer "code-writer" does not review`},
		{"unknown tier", "\n[seats.doc-writer]\ntier = \"fast\"\n", `unknown tier "fast"`},
		{"unknown does", "\n[seats.architect]\ndoes = \"judge\"\n", `does is "judge"`},
		{"unknown actor", "\n[seats.doc-writer]\nactor = \"Nobody\"\n", `unknown actor "Nobody"`},
		{"bad path glob", "\n[seats.doc-writer]\npaths = [\"/etc/**\"]\n", "paths entry"},
		{"path glob with ..", "\n[seats.doc-writer]\npaths = [\"../x\"]\n", "paths entry"},
		{"breaking the reviewer of the doc-writer", "\n[seats.code-reviewer]\ndoes = \"write\"\n", `seat "doc-writer"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := loadSeats(t, c.extra)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "project.toml") {
				t.Fatalf("Load error = %v, want it to name project.toml and contain %q", err, c.want)
			}
		})
	}
}

// loadInRepo writes project.toml with extra lines into a fresh repository
// folder, runs setup on the folder and loads it.
func loadInRepo(t *testing.T, extra string, setup func(repo string)) (config.Project, string, error) {
	t.Helper()
	isolateHome(t)
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\n" + extra
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if setup != nil {
		setup(repo)
	}
	p, err := config.Load(repo)
	return p, repo, err
}

// TestSkillPathOfAProjectSeat: a skill path inside the repository loads; an
// absolute path, a ".." path, a symlink to a file inside, a symlink to a file
// outside, and a symlinked folder that resolves outside are each refused.
func TestSkillPathOfAProjectSeat(t *testing.T) {
	isolateHome(t)
	seat := func(skill string) string {
		return strings.Replace(newSeat, "%s", "tw", 1) + "skill = " + `"` + skill + `"` + "\n"
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "out.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		skill string
		setup func(repo string)
		want  string // empty: loads
	}{
		{"file inside", "skills/tw.md", func(r string) {
			must(t, os.MkdirAll(filepath.Join(r, "skills"), 0o755))
			must(t, os.WriteFile(filepath.Join(r, "skills", "tw.md"), []byte("x"), 0o644))
		}, ""},
		{"file not written yet", "skills/later.md", nil, ""},
		{"absolute", "/etc/passwd", nil, "not absolute"},
		{"dot dot", "../x.md", nil, `no ".." segment`},
		{"dot dot in the middle", "a/../../x.md", nil, `no ".." segment`},
		{"symlink to a file inside", "link.md", func(r string) {
			must(t, os.WriteFile(filepath.Join(r, "real.md"), []byte("x"), 0o644))
			must(t, os.Symlink(filepath.Join(r, "real.md"), filepath.Join(r, "link.md")))
		}, "is a symlink"},
		{"symlink to a file outside", "link.md", func(r string) {
			must(t, os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(r, "link.md")))
		}, "resolves outside the repository"},
		{"path through a folder that resolves outside", "linked/out.md", func(r string) {
			must(t, os.Symlink(outside, filepath.Join(r, "linked")))
		}, "resolves outside the repository"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, _, err := loadInRepo(t, seat(c.skill), c.setup)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("Load: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `skill "`+c.skill+`"`)):
				t.Fatalf("Load error = %v, want it to name the skill and contain %q", err, c.want)
			}
		})
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// TestReadSkillRefusesWhatLoadRefuses: ReadSkill applies the same checks and
// reads a regular file only.
func TestReadSkillRefusesWhatLoadRefuses(t *testing.T) {
	isolateHome(t)
	repo := t.TempDir()
	must(t, os.WriteFile(filepath.Join(repo, "s.md"), []byte("text"), 0o644))
	must(t, os.Mkdir(filepath.Join(repo, "dir"), 0o755))
	if got, err := config.ReadSkill(repo, "s.md"); err != nil || got != "text" {
		t.Errorf("ReadSkill(s.md) = %q, %v", got, err)
	}
	for _, rel := range []string{"../s.md", "/s.md", "dir", "missing.md"} {
		if _, err := config.ReadSkill(repo, rel); err == nil {
			t.Errorf("ReadSkill(%q) succeeded, want a refusal", rel)
		}
	}
}

// TestPathsMatch is the table of the paths match of D-141.
func TestPathsMatch(t *testing.T) {
	isolateHome(t)
	docs := []string{"README.md", "docs/**", "CHANGELOG.md", "SECURITY.md"}
	cases := []struct {
		name  string
		globs []string
		scope []string
		want  bool
	}{
		{"a plain file", docs, []string{"README.md"}, true},
		{"a file under docs", docs, []string{"docs/a/b.md"}, true},
		{"the dir with a slash", docs, []string{"docs/"}, true},
		{"a subdir with a slash", docs, []string{"docs/a/"}, true},
		{"the dir without a slash", docs, []string{"docs"}, true},
		{"two entries inside", docs, []string{"README.md", "docs/", "SECURITY.md"}, true},
		{"an entry outside", docs, []string{"main.go"}, false},
		{"one of several outside", docs, []string{"README.md", "main.go"}, false},
		{"a dir that only starts like docs", docs, []string{"docs-old/"}, false},
		{"a parent of docs", docs, []string{"./"}, false},
		{"the root dir", docs, []string{"/"}, false},
		{"an empty scope", docs, nil, false},
		{"no globs", nil, []string{"README.md"}, false},
		{"a leading ./", docs, []string{"./README.md"}, true},
		{"a star in a segment", []string{"internal/*/doc.go"}, []string{"internal/app/doc.go"}, true},
		{"a star does not cross a slash", []string{"internal/*/doc.go"}, []string{"internal/app/x/doc.go"}, false},
		{"** in the middle", []string{"a/**/c.md"}, []string{"a/c.md"}, true},
		{"** in the middle, deep", []string{"a/**/c.md"}, []string{"a/b/b2/c.md"}, true},
		{"** in the middle, wrong tail", []string{"a/**/c.md"}, []string{"a/b/d.md"}, false},
		{"a dir is not inside a glob with ** in the middle", []string{"a/**/c.md"}, []string{"a/b/"}, false},
		{"a dir is not inside a plain file glob", []string{"README.md"}, []string{"README.md/"}, false},
		{"a dir under a wildcard prefix", []string{"pkg/*/docs/**"}, []string{"pkg/x/docs/y/"}, true},
		{"a dir above a wildcard prefix", []string{"pkg/*/docs/**"}, []string{"pkg/"}, false},
		{"** in the middle covers a dir, zero segments", []string{"a/**/c/**"}, []string{"a/c/"}, true},
		{"** in the middle covers a dir, deep", []string{"a/**/c/**"}, []string{"a/b/b2/c/"}, true},
		{"** in the middle covers a dir below the tail", []string{"a/**/c/**"}, []string{"a/b/c/d/"}, true},
		{"** in the middle does not cover a dir beside the tail", []string{"a/**/c/**"}, []string{"a/b/"}, false},
		{"** alone", []string{"**"}, []string{"a/b.go", "c/"}, true},
	}
	for _, c := range cases {
		if got := config.PathsMatch(c.globs, c.scope); got != c.want {
			t.Errorf("%s: PathsMatch(%v, %v) = %v, want %v", c.name, c.globs, c.scope, got, c.want)
		}
	}
}

// TestSeatsForScope: only a write seat whose paths cover the whole scope is
// listed; the code-writer has no paths and never is.
func TestSeatsForScope(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, strings.Replace(newSeat, "%s", "guide-writer", 1)+"paths = [\"docs/guide/**\", \"README.md\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		scope []string
		want  []string
	}{
		{[]string{"README.md"}, []string{"doc-writer", "guide-writer"}},
		{[]string{"docs/guide/"}, []string{"doc-writer", "guide-writer"}},
		{[]string{"docs/other.md"}, []string{"doc-writer"}},
		{[]string{"docs/other.md", "main.go"}, nil},
		{nil, nil},
	} {
		if got := p.SeatsForScope(c.scope); !slices.Equal(got, c.want) {
			t.Errorf("SeatsForScope(%v) = %v, want %v", c.scope, got, c.want)
		}
	}
}
