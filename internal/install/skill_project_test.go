package install

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// projectRepo makes a repository folder whose project.toml holds extra, with
// HOME and CLAUDE_CONFIG_DIR in temp directories.
func projectRepo(t *testing.T, extra string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\n" + extra
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

const skillSeat = "\n[seats.test-writer]\nposition = \"Test Writer\"\nduties = \"writes tests\"\ndoes = \"write\"\n"

const skillBody = "---\nname: anjir2-test-writer\ndescription: test\n---\n\nWrite tests with {{braces}} in them.\n"

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// installDest runs install with --dest and returns the skill folders written.
func installDest(t *testing.T, repo string) ([]string, error) {
	t.Helper()
	dest := t.TempDir()
	_, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, RepoRoot: repo, NoPlugins: true})
	entries, rerr := os.ReadDir(dest)
	if rerr != nil {
		t.Fatal(rerr)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, err
}

// TestInstallWritesTheSkillOfAProjectSeat: a seat with a skill file inside the
// repository is installed as anjir2-<seat>, filled with the seat's data, after
// the four built-in skills.
func TestInstallWritesTheSkillOfAProjectSeat(t *testing.T) {
	isolateHome(t)
	repo := projectRepo(t, skillSeat+"skill = \"skills/test-writer.md\"\n")
	writeFile(t, filepath.Join(repo, "skills", "test-writer.md"), skillBody)
	dest := t.TempDir()
	steps, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, RepoRoot: repo, NoPlugins: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != len(SkillNames())+1 || steps[len(steps)-1].Skill != "anjir2-test-writer" {
		t.Fatalf("steps = %+v, want the built-in skills and then anjir2-test-writer", steps)
	}
	b, err := os.ReadFile(filepath.Join(dest, "anjir2-test-writer", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if want := "---\nname: anjir2-test-writer\ndescription: test\n---\n" + Marker + "\n\nWrite tests with {{braces}} in them.\n"; text != want {
		t.Errorf("skill text = %q, want %q", text, want)
	}
	// A second install recognises its own file and overwrites it.
	if _, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, RepoRoot: repo, NoPlugins: true}); err != nil {
		t.Errorf("second install: %v", err)
	}
}

// TestInstallWithoutAProjectOrASkillWritesTheBuiltIns: no repository, a
// repository without project.toml, and a project seat without a skill each add
// nothing to the four built-in skills.
func TestInstallWithoutAProjectOrASkillWritesTheBuiltIns(t *testing.T) {
	isolateHome(t)
	noFile := t.TempDir()
	for name, repo := range map[string]string{
		"no repository":      "",
		"no project.toml":    noFile,
		"seat without skill": projectRepo(t, skillSeat),
	} {
		got, err := installDest(t, repo)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(got, sortedCopy(SkillNames())) {
			t.Errorf("%s: wrote %v, want %v", name, got, SkillNames())
		}
	}
}

func sortedCopy(s []string) []string {
	c := append([]string(nil), s...)
	slices.Sort(c)
	return c
}

// TestInstallRefusesABadProjectSkill: a skill outside the repository, a symlink
// to a file inside or outside it, and a file without the marker line are each
// refused, and nothing is written.
func TestInstallRefusesABadProjectSkill(t *testing.T) {
	isolateHome(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "out.md"), skillBody)
	cases := []struct {
		name  string
		skill string
		setup func(repo string)
		want  string
	}{
		{"path outside", "../out.md", nil, `no ".." segment`},
		{"absolute path", filepath.Join(outside, "out.md"), nil, "not absolute"},
		{"symlink to a file inside", "link.md", func(r string) {
			writeFile(t, filepath.Join(r, "real.md"), skillBody)
			if err := os.Symlink(filepath.Join(r, "real.md"), filepath.Join(r, "link.md")); err != nil {
				t.Fatal(err)
			}
		}, "is a symlink"},
		{"symlink to a file outside", "link.md", func(r string) {
			if err := os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(r, "link.md")); err != nil {
				t.Fatal(err)
			}
		}, "resolves outside the repository"},
		{"file that does not exist", "missing.md", nil, "missing.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := projectRepo(t, skillSeat+"skill = "+`"`+strings.ReplaceAll(c.skill, `\`, `\\`)+`"`+"\n")
			if c.setup != nil {
				c.setup(repo)
			}
			names, err := installDest(t, repo)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %v, want it to contain %q", err, c.want)
			}
			if len(names) != 0 {
				t.Errorf("wrote %v, want nothing", names)
			}
		})
	}
}

// TestProjectSeatDoesNotChangeABuiltInSkill: a table that changes the position
// of a built-in seat, without a skill key, leaves its installed skill as built.
func TestProjectSeatDoesNotChangeABuiltInSkill(t *testing.T) {
	isolateHome(t)
	repo := projectRepo(t, "\n[seats.code-writer]\nposition = \"Renamed\"\n")
	dest := t.TempDir()
	if _, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, RepoRoot: repo, NoPlugins: true}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, CodeWriterSkill, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := SkillFor(CodeWriterSkill)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Error("the project changed the installed code-writer skill")
	}
}

// TestProjectSkillPlainText: a plain text file with no frontmatter and no
// marker installs, wrapped in a minimal frontmatter and the marker line, and
// the original text follows unchanged.
func TestProjectSkillPlainText(t *testing.T) {
	isolateHome(t)
	repo := projectRepo(t, skillSeat+"skill = \"skill.md\"\n")
	writeFile(t, filepath.Join(repo, "skill.md"), "Just plain text.\nNo frontmatter.")
	dest := t.TempDir()
	if _, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, RepoRoot: repo, NoPlugins: true}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "anjir2-test-writer", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: anjir2-test-writer\ndescription: \"writes tests\"\n---\n" + Marker + "\n\nJust plain text.\nNo frontmatter.\n"
	if string(b) != want {
		t.Errorf("skill text = %q, want %q", b, want)
	}
}

// isolateHome points HOME and CLAUDE_CONFIG_DIR at temp directories.
func isolateHome(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}
