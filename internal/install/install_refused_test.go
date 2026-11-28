package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRefusedHarnessSkippedAlone: with no harness named, a harness found by its
// folder that holds a refused file is skipped alone with one step naming the
// reason, and the other found harnesses are written; a named harness with a
// refused file still stops the whole run.
func TestRefusedHarnessSkippedAlone(t *testing.T) {
	// setup gives codex a symlinked manager folder and pi a plain folder.
	setup := func(t *testing.T) (Dirs, string) {
		d := fakeHome(t)
		elsewhere := t.TempDir()
		skills := filepath.Join(d.Home, ".codex", "skills")
		if err := os.MkdirAll(skills, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, filepath.Join(skills, SkillName)); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(d.Home, ".pi", "agent"), 0o755); err != nil {
			t.Fatal(err)
		}
		return d, elsewhere
	}
	refusedStep := func(t *testing.T, steps []Step, harness, reason string) {
		t.Helper()
		n := 0
		for _, s := range steps {
			if s.Harness != harness {
				continue
			}
			n++
			if !s.Refused || s.Status != Skipped || s.Path != "" {
				t.Errorf("step %+v, want one refused skip with no path", s)
			}
			if !strings.Contains(s.Note, reason) || !strings.Contains(s.Note, "name "+harness) {
				t.Errorf("note %q, want %q and how to name %s", s.Note, reason, harness)
			}
		}
		if n != 1 {
			t.Errorf("%d steps for %s, want 1: %+v", n, harness, steps)
		}
	}
	t.Run("unnamed", func(t *testing.T) {
		d, elsewhere := setup(t)
		steps, err := Install(d, Options{})
		if err != nil {
			t.Fatalf("Install: %v", err)
		}
		refusedStep(t, steps, "codex", "is a symlink")
		if !exists(skillFile(d.Home, ".pi", "agent", "skills")) {
			t.Error("pi was not written although only codex was refused")
		}
		if exists(skillFileOf(d.Home, CodeWriterSkill, ".codex", "skills")) {
			t.Error("codex was partly written")
		}
		if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
			t.Errorf("written through the symlink: %v", entries)
		}
	})
	t.Run("unnamed foreign file", func(t *testing.T) {
		d, _ := setup(t)
		foreign := skillFileOf(d.Home, CodeWriterSkill, ".pi", "agent", "skills")
		mustWriteFile(t, foreign, "my own writer skill\n")
		steps, err := Install(d, Options{})
		if err != nil {
			t.Fatalf("Install: %v", err)
		}
		refusedStep(t, steps, "codex", "is a symlink")
		refusedStep(t, steps, "pi", "not overwritten")
		if b, _ := os.ReadFile(foreign); string(b) != "my own writer skill\n" {
			t.Errorf("foreign file changed: %q", b)
		}
		if exists(skillFile(d.Home, ".pi", "agent", "skills")) {
			t.Error("pi was partly written")
		}
	})
	t.Run("unnamed dry run", func(t *testing.T) {
		d, _ := setup(t)
		steps, err := Install(d, Options{DryRun: true})
		if err != nil {
			t.Fatalf("Install: %v", err)
		}
		refusedStep(t, steps, "codex", "is a symlink")
		would := 0
		for _, s := range steps {
			if s.Harness == "pi" && s.Status == WouldWrite {
				would++
			}
		}
		if would != len(SkillNames()) {
			t.Errorf("pi would write %d files, want %d", would, len(SkillNames()))
		}
		if exists(skillFile(d.Home, ".pi", "agent", "skills")) {
			t.Error("dry run wrote pi")
		}
	})
	t.Run("alias changes with its target", func(t *testing.T) {
		d := fakeHome(t)
		if _, err := Install(d, Options{Names: []string{"claude"}}); err != nil {
			t.Fatalf("first install: %v", err)
		}
		claude := skillFile(d.Home, ".claude", "skills")
		mustWriteFile(t, claude, Marker+"\nold\n")
		alias := skillFile(d.Home, ".agents", "skills")
		if err := os.MkdirAll(filepath.Dir(alias), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(claude, alias); err != nil {
			t.Fatal(err)
		}
		writer := filepath.Join(d.Home, ".agents", "skills", CodeWriterSkill)
		if err := os.Symlink(t.TempDir(), writer); err != nil {
			t.Fatal(err)
		}
		steps, err := Install(d, Options{})
		if err != nil {
			t.Fatalf("Install: %v", err)
		}
		refusedStep(t, steps, "agents", "is a symlink")
		want, err := SkillFor(SkillName)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{claude, alias} {
			if b, _ := os.ReadFile(path); string(b) != want {
				t.Errorf("%s = %.40q, want the written manager skill", path, b)
			}
		}
	})
	t.Run("named stops all", func(t *testing.T) {
		d, _ := setup(t)
		steps, err := Install(d, Options{Names: []string{"codex", "pi"}})
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("error = %v, want the symlink refusal", err)
		}
		if exists(skillFile(d.Home, ".pi", "agent", "skills")) {
			t.Error("pi was written although named codex was refused")
		}
		for _, s := range steps {
			if s.Refused || s.Path == "" {
				t.Errorf("step %+v, want a per-file skip", s)
			}
		}
	})
}
