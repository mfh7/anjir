package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories, so no test
// of seats reads or writes a real profile.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// oldSeats is the name, position and duties of the six seats as the Go literal
// held them before the seats became data (the manager had another name
// then), pinned here as literals.
var oldSeats = []struct{ name, position, duties string }{
	{"manager", "Project Manager", "coordination, state, routing, closing work; writes no work artifacts"},
	{"code-writer", "Code Writer", "writes code, configuration and tests to plan; does not judge own work"},
	{"code-reviewer", "Code Reviewer", "independent review against the spec; is not the change's author"},
	{"spec-writer", "Spec Writer", "needs and evidence into a normative spec; takes no user decision"},
	{"plan-writer", "Plan Writer", "spec and system state into a work plan; changes no spec decision"},
	{"architect", "Architect", "checks design notes and specs against the goal, reads a ticket's diff only for security or data work or after a blocking review, decides reversible choices, sends irreversible ones to the user; writes no work artifacts"},
}

// TestBuiltinSeatsLoad: the embedded file reads, the six old seats come back
// with their name, position and duties in the old order, and the doc-writer and
// the doc-reviewer follow them. No profile names a policy of models or repeats its
// duties.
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
	if len(names) != len(oldSeats)+4 || names[len(names)-4] != "doc-writer" || names[len(names)-3] != "doc-reviewer" || names[len(names)-2] != "brief-reviewer" || names[len(names)-1] != "brief-writer" {
		t.Fatalf("SeatNames() = %v, want the six old seats, doc-writer, doc-reviewer, brief-reviewer and brief-writer", names)
	}
	if _, ok := p.Seat(oldManagerSeat); ok {
		t.Error(oldManagerSeat + " is a seat; it was renamed to manager")
	}
	for i, w := range oldSeats {
		if names[i] != w.name {
			t.Errorf("SeatNames()[%d] = %q, want %q", i, names[i], w.name)
		}
		s, ok := p.Seat(w.name)
		if !ok {
			t.Fatalf("Seat(%q) is missing", w.name)
		}
		if s.Name != w.name || s.Position != w.position || s.Duties != w.duties {
			t.Errorf("Seat(%q) = %+v, want position %q duties %q", w.name, s, w.position, w.duties)
		}
		if s.Lane != (config.Lane{}) {
			t.Errorf("Seat(%q) has a built-in lane %+v; a lane is the user's choice", w.name, s.Lane)
		}
	}
}

// TestBriefWriterLaneFromProject: the brief-writer has no built-in lane; a
// project gives it a harness, a model and the models its lane may use.
func TestBriefWriterLaneFromProject(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[seats.brief-writer]\nharness = \"pi\"\nmodel = \"openai/gpt-6.2-sol\"\nmodels = [\"openai/gpt-6.2-sol\", \"opus\"]\n")
	if err != nil {
		t.Fatal(err)
	}
	s, ok := p.Seat("brief-writer")
	if !ok {
		t.Fatal("Seat(brief-writer) is missing")
	}
	if want := (config.Lane{Harness: "pi", Model: "openai/gpt-6.2-sol"}); s.Lane != want {
		t.Errorf("brief-writer lane = %+v, want %+v", s.Lane, want)
	}
	if !slices.Equal(s.Models, []string{"openai/gpt-6.2-sol", "opus"}) {
		t.Errorf("brief-writer models = %v", s.Models)
	}
	base, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := base.Seat("brief-writer"); b.Lane != (config.Lane{}) || len(b.Models) != 0 {
		t.Errorf("built-in brief-writer has a lane or models: %+v", b)
	}
}

// TestProfilesHoldWhatDutiesDoNot: no built-in profile mentions a policy of models
// or the "Your job" opener, or repeats its duties; the prompt profile opens with
// the position and the duties, and an empty profile leaves the opener alone.
func TestProfilesHoldWhatDutiesDoNot(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range config.SeatNames() {
		s, _ := p.Seat(name)
		low := strings.ToLower(s.Profile)
		if s.Profile == "" || strings.Contains(low, "model "+"policy") || strings.Contains(s.Profile, "Your job") || strings.Contains(s.Profile, "You are "+s.Position) || strings.Contains(s.Profile, s.Duties) {
			t.Errorf("seat %s profile = %q", name, s.Profile)
		}
		want := "You are " + s.Position + " on this team. Your duties: " + s.Duties + ". Write every message, report, comment, commit message and file in " + s.Language + "; quote the user's words verbatim in their own language. " + s.Profile
		if got := s.PromptProfile(); got != want {
			t.Errorf("seat %s PromptProfile = %q, want %q", name, got, want)
		}
	}
	if got := (config.Seat{Position: "X", Duties: "does y"}).PromptProfile(); got != "You are X on this team. Your duties: does y." {
		t.Errorf("empty profile PromptProfile = %q", got)
	}
}

// TestBuiltinDoesAndDocWriter: only the code-writer writes among the old seats,
// the code-reviewer and the doc-reviewer review, and the doc-writer is reviewed
// by the doc-reviewer.
func TestBuiltinDoesAndDocWriter(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, does := range map[string]string{
		"manager": "", "code-writer": "write", "code-reviewer": "review",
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
	if d.Position != "Doc Writer" || d.Duties != "writes documents for a reader who is new to the project; the humanizer skill is required" ||
		d.Does != "write" || d.Tier != "reviewed" || d.Reviewer != "doc-reviewer" || d.Skill != "doc-writer.md" || !d.SkillBuiltin {
		t.Errorf("doc-writer = %+v", d)
	}
	if !slices.Equal(d.Paths, []string{"README.md", "docs/**", "CHANGELOG.md", "SECURITY.md"}) {
		t.Errorf("doc-writer paths = %v", d.Paths)
	}
	if d.Lane != (config.Lane{}) || strings.Contains(d.Duties, "when it is available") || !strings.Contains(d.Profile, "If it is not available, you say so in your report") {
		t.Errorf("doc-writer has a lane or an optional humanizer: %+v", d)
	}
	r, ok := p.Seat("doc-reviewer")
	if !ok {
		t.Fatal("Seat(doc-reviewer) is missing")
	}
	if r.Position != "Doc Reviewer" || r.Does != "review" || r.Skill != "doc-reviewer.md" || !r.SkillBuiltin || r.Lane != (config.Lane{}) || len(r.Paths) != 0 {
		t.Errorf("doc-reviewer = %+v", r)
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
	if d.Position != "Doc Writer" || d.Reviewer != "doc-reviewer" || d.Does != "write" {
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
	if want := "You are Test Writer on this team. Your duties: writes tests. Write every message, report, comment, commit message and file in English; quote the user's words verbatim in their own language."; s.PromptProfile() != want {
		t.Errorf("prompt profile = %q, want %q", s.PromptProfile(), want)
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
		{"breaking the reviewer of the doc-writer", "\n[seats.doc-reviewer]\ndoes = \"write\"\n", `seat "doc-writer"`},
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

// oldManagerSeat is the name the manager seat had before its rename; no alias is kept.
const oldManagerSeat = "project" + "-manager"
