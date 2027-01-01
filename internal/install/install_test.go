package install

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeHome returns Dirs over a fresh temp home, with CLAUDE_CONFIG_DIR unset.
func fakeHome(t *testing.T) Dirs {
	t.Helper()
	return Dirs{Home: t.TempDir()}
}

// skillFile is the SKILL.md path of the manager skill in a harness folder
// under home.
func skillFile(home string, parts ...string) string {
	return skillFileOf(home, SkillName, parts...)
}

// skillFileOf is the SKILL.md path of one skill in a harness folder under home.
func skillFileOf(home, skill string, parts ...string) string {
	return filepath.Join(append([]string{home}, append(parts, skill, "SKILL.md")...)...)
}

// exists reports whether path exists (a dangling symlink counts as existing).
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// mustWriteFile creates path with its parents and the given content.
func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestHarnessDestinations: each named harness gets its skill folder, and the
// folder is created when it does not exist.
func TestHarnessDestinations(t *testing.T) {
	for _, tc := range []struct {
		name string
		rel  []string
	}{
		{"codex", []string{".codex", "skills"}},
		{"agents", []string{".agents", "skills"}},
		{"opencode", []string{".config", "opencode", "skills"}},
		{"pi", []string{".pi", "agent", "skills"}},
		{"omp", []string{".omp", "agent", "skills"}},
		{"claude", []string{".claude", "skills"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := fakeHome(t)
			steps, err := Install(d, Options{Names: []string{tc.name}})
			if err != nil {
				t.Fatalf("Install: %v", err)
			}
			want := map[string]bool{}
			for _, skill := range SkillNames() {
				want[skillFileOf(d.Home, skill, tc.rel...)] = true
			}
			if len(steps) != len(SkillNames()) {
				t.Fatalf("steps = %+v, want one per skill", steps)
			}
			for _, st := range steps {
				if st.Status != Written || !want[st.Path] {
					t.Errorf("step = %+v, want a written step at one of %v", st, want)
				}
				delete(want, st.Path)
				if !exists(st.Path) {
					t.Errorf("%s not written", st.Path)
				}
			}
			if len(want) != 0 {
				t.Errorf("skills not written: %v", want)
			}
		})
	}
}

// TestClaudeHomeOverridesDefault: with Dirs.ClaudeDir resolved from the
// repository's claude.home, the skill goes to ClaudeDir/skills and nothing is
// written under ~/.claude.
func TestClaudeHomeOverridesDefault(t *testing.T) {
	d := fakeHome(t)
	d.ClaudeDir = filepath.Join(t.TempDir(), "profile")
	if _, err := Install(d, Options{Names: []string{"claude"}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	if !exists(skillFile(d.ClaudeDir, "skills")) {
		t.Errorf("skill not written under the claude.home profile's skills folder")
	}
	if exists(filepath.Join(d.Home, ".claude")) {
		t.Error("~/.claude was created although claude.home names another profile")
	}
}

// TestUnnamedSkipsHarnessesWithoutFolder: with no names, a harness whose config
// folder exists gets the skill; the others are listed as skipped and their
// folders are not created.
func TestUnnamedSkipsHarnessesWithoutFolder(t *testing.T) {
	d := fakeHome(t)
	if err := os.Mkdir(filepath.Join(d.Home, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	steps, err := Install(d, Options{})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	written, skipped := map[string]bool{}, map[string]bool{}
	for _, s := range steps {
		switch s.Status {
		case Written:
			written[s.Harness] = true
		case Skipped:
			skipped[s.Harness] = true
			if !strings.Contains(s.Note, "name "+s.Harness) {
				t.Errorf("skipped %s note %q does not say how to install it", s.Harness, s.Note)
			}
		}
	}
	if !written["codex"] || len(written) != 1 {
		t.Errorf("written = %v, want only codex", written)
	}
	for _, h := range []string{"claude", "agents", "opencode", "pi", "omp"} {
		if !skipped[h] {
			t.Errorf("%s not listed as skipped", h)
		}
	}
	if exists(filepath.Join(d.Home, ".pi")) {
		t.Error("skipped harness folder ~/.pi was created")
	}
}

// TestUnnamedWithNoFoldersWritesNothing: with no config folder at all, nothing
// is written and every harness is listed as skipped.
func TestUnnamedWithNoFoldersWritesNothing(t *testing.T) {
	d := fakeHome(t)
	steps, err := Install(d, Options{})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(steps) != len(HarnessNames()) {
		t.Fatalf("got %d steps, want %d skipped", len(steps), len(HarnessNames()))
	}
	for _, s := range steps {
		if s.Status != Skipped {
			t.Errorf("%s status = %q, want skipped", s.Harness, s.Status)
		}
	}
	entries, err := os.ReadDir(d.Home)
	if err != nil || len(entries) != 0 {
		t.Errorf("home was touched: %v, %v", entries, err)
	}
}

// TestNamedCreatesFolderWithModes: a named harness whose folder is missing gets
// it created; the folders are 0755 and the file 0644.
func TestNamedCreatesFolderWithModes(t *testing.T) {
	d := fakeHome(t)
	if _, err := Install(d, Options{Names: []string{"pi"}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	file := skillFile(d.Home, ".pi", "agent", "skills")
	fi, err := os.Stat(file)
	if err != nil {
		t.Fatalf("stat %s: %v", file, err)
	}
	if got := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
		t.Errorf("file mode = %o, want 0644", got)
	}
	for _, dir := range []string{
		filepath.Join(d.Home, ".pi", "agent", "skills", SkillName),
		filepath.Join(d.Home, ".pi", "agent", "skills"),
	} {
		di, err := os.Stat(dir)
		if err != nil {
			t.Fatalf("stat %s: %v", dir, err)
		}
		if got := di.Mode().Perm(); !testenv.HasPerm(di, 0o755) {
			t.Errorf("folder %s mode = %o, want 0755", dir, got)
		}
	}
}

// TestIdempotentAndKeepsSiblings: installing again overwrites a file that has
// the marker, the result is the same text, and other skills are not touched.
func TestIdempotentAndKeepsSiblings(t *testing.T) {
	d := fakeHome(t)
	sibling := filepath.Join(d.Home, ".codex", "skills", "other-skill", "SKILL.md")
	mustWriteFile(t, sibling, "someone else's skill")
	if _, err := Install(d, Options{Names: []string{"codex"}}); err != nil {
		t.Fatalf("first install: %v", err)
	}
	file := skillFile(d.Home, ".codex", "skills")
	mustWriteFile(t, file, Marker+"\nedited by hand\n")
	steps, err := Install(d, Options{Names: []string{"codex"}})
	if err != nil {
		t.Fatalf("second install: %v", err)
	}
	if len(steps) != len(SkillNames()) {
		t.Errorf("second install steps = %+v, want one written per skill", steps)
	}
	for _, st := range steps {
		if st.Status != Written {
			t.Errorf("second install step = %+v, want written", st)
		}
	}
	want, err := Skill()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Error("reinstalled file differs from Skill()")
	}
	if b, _ := os.ReadFile(sibling); string(b) != "someone else's skill" {
		t.Errorf("sibling skill changed: %q", b)
	}
}

// TestForeignFileRefused: a file at the install path without the marker is
// refused, named in the error, and left byte-identical.
func TestForeignFileRefused(t *testing.T) {
	d := fakeHome(t)
	file := skillFile(d.Home, ".codex", "skills")
	mustWriteFile(t, file, "my own manager skill\n")
	_, err := Install(d, Options{Names: []string{"codex"}})
	if err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("error = %v, want one naming %s", err, file)
	}
	if b, _ := os.ReadFile(file); string(b) != "my own manager skill\n" {
		t.Errorf("foreign file changed: %q", b)
	}
}

// TestForeignFileStopsWholeRun: when one named harness holds a foreign file,
// no other harness is written either.
func TestForeignFileStopsWholeRun(t *testing.T) {
	d := fakeHome(t)
	mustWriteFile(t, skillFile(d.Home, ".codex", "skills"), "foreign")
	if _, err := Install(d, Options{Names: []string{"claude", "codex"}}); err == nil {
		t.Fatal("no error for a foreign file")
	}
	if exists(skillFile(d.Home, ".claude", "skills")) {
		t.Error("claude was written although codex was refused")
	}
}

// TestDryRunWritesNothing: a dry run reports what it would write and creates
// no file and no folder, named harnesses included.
func TestDryRunWritesNothing(t *testing.T) {
	d := fakeHome(t)
	steps, err := Install(d, Options{Names: []string{"claude", "codex"}, DryRun: true})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(steps) != 2*len(SkillNames()) {
		t.Fatalf("got %d steps, want 2 per skill", len(steps))
	}
	for _, s := range steps {
		if s.Status != WouldWrite {
			t.Errorf("%s status = %q, want %q", s.Harness, s.Status, WouldWrite)
		}
	}
	entries, err := os.ReadDir(d.Home)
	if err != nil || len(entries) != 0 {
		t.Errorf("dry run touched home: %v, %v", entries, err)
	}
}

// TestDestWritesOnlyTheSkill: --dest writes <DIR>/anjir2-manager/SKILL.md and
// no other file, under home or anywhere else in the temp tree.
func TestDestWritesOnlyTheSkill(t *testing.T) {
	d := fakeHome(t)
	root := t.TempDir()
	dest := filepath.Join(root, "out")
	steps, err := Install(d, Options{Dest: dest})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(steps) != len(SkillNames()) {
		t.Fatalf("steps = %+v, want one written step per skill with no harness", steps)
	}
	for _, st := range steps {
		if st.Harness != "" || st.Status != Written {
			t.Errorf("step = %+v, want a written step with no harness", st)
		}
	}
	var found []string
	for _, dir := range []string{root, d.Home} {
		_ = filepath.WalkDir(dir, func(p string, de os.DirEntry, err error) error {
			if err == nil && !de.IsDir() {
				found = append(found, p)
			}
			return nil
		})
	}
	sort.Strings(found)
	var wantFound []string
	for _, skill := range SkillNames() {
		wantFound = append(wantFound, filepath.Join(dest, skill, "SKILL.md"))
	}
	sort.Strings(wantFound)
	if strings.Join(found, ",") != strings.Join(wantFound, ",") {
		t.Errorf("files written = %v, want only %v", found, wantFound)
	}
}

// TestDestTakesNoHarnessNames: --dest with harness names is an error, and
// nothing is written.
func TestDestTakesNoHarnessNames(t *testing.T) {
	dest := t.TempDir()
	if _, err := Install(fakeHome(t), Options{Dest: dest, Names: []string{"codex"}}); err == nil {
		t.Fatal("no error for --dest with a harness name")
	}
	if exists(filepath.Join(dest, SkillName)) {
		t.Error("skill written despite the error")
	}
}

// TestDestDryRun: --dest with a dry run writes nothing.
func TestDestDryRun(t *testing.T) {
	dest := t.TempDir()
	steps, err := Install(fakeHome(t), Options{Dest: dest, DryRun: true})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(steps) != len(SkillNames()) {
		t.Errorf("steps = %+v, want one would-write per skill", steps)
	}
	for _, st := range steps {
		if st.Status != WouldWrite {
			t.Errorf("step = %+v, want would write", st)
		}
	}
	for _, skill := range SkillNames() {
		if exists(filepath.Join(dest, skill)) {
			t.Errorf("dry run wrote the %s skill", skill)
		}
	}
}

// TestUnknownHarnessIsError: an unknown name is an error that lists the valid
// names, and a valid name in the same call is not written.
func TestUnknownHarnessIsError(t *testing.T) {
	d := fakeHome(t)
	_, err := Install(d, Options{Names: []string{"codex", "nope"}})
	if err == nil {
		t.Fatal("no error for unknown harness")
	}
	for _, want := range []string{`"nope"`, "claude, codex, agents, opencode, pi, omp"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if exists(skillFile(d.Home, ".codex", "skills")) {
		t.Error("codex written despite the unknown name")
	}
}

// TestExistingMarkerFileGetsMode0644: an overwritten skill file ends with mode
// 0644 even when it had another mode.
func TestExistingMarkerFileGetsMode0644(t *testing.T) {
	d := fakeHome(t)
	file := skillFile(d.Home, ".codex", "skills")
	mustWriteFile(t, file, Marker+"\n")
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(d, Options{Names: []string{"codex"}}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	fi, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
		t.Errorf("mode = %o, want 0644", got)
	}
}

// TestSymlinkTargetRefused: a symlink at the SKILL.md path is refused and the
// file it points to is not changed, even when it carries the marker.
func TestSymlinkTargetRefused(t *testing.T) {
	d := fakeHome(t)
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.md")
	mustWriteFile(t, elsewhere, Marker+"\nkeep me\n")
	file := skillFile(d.Home, ".codex", "skills")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, file); err != nil {
		t.Fatal(err)
	}
	_, err := Install(d, Options{Names: []string{"codex"}})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("error = %v, want a symlink refusal", err)
	}
	if b, _ := os.ReadFile(elsewhere); string(b) != Marker+"\nkeep me\n" {
		t.Errorf("symlink target changed: %q", b)
	}
}

// TestSymlinkFolderRefused: a symlink where the anjir2-manager folder should be
// is refused, so nothing is written through it.
func TestSymlinkFolderRefused(t *testing.T) {
	d := fakeHome(t)
	elsewhere := t.TempDir()
	skills := filepath.Join(d.Home, ".codex", "skills")
	if err := os.MkdirAll(skills, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(skills, SkillName)); err != nil {
		t.Fatal(err)
	}
	_, err := Install(d, Options{Names: []string{"codex"}})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("error = %v, want a symlink refusal", err)
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Errorf("written through the symlink: %v", entries)
	}
}

// TestDirsFromEnvNeedsHome: with HOME empty, the real directories cannot be
// found and the call fails instead of writing relative to the working directory.
func TestDirsFromEnvNeedsHome(t *testing.T) {
	testenv.Home(t, "")
	if _, err := DirsFromEnv(); err == nil {
		t.Fatal("no error with HOME empty")
	}
}

// TestNoHomeIsError: without a home directory and without --dest there is no
// place to write, and the call says so.
func TestNoHomeIsError(t *testing.T) {
	if _, err := Install(Dirs{}, Options{Names: []string{"codex"}}); err == nil {
		t.Fatal("no error without a home directory")
	}
}

// TestDestWritesFourSkillsWithMarkerAndMode: --dest writes
// <DIR>/<skill name>/SKILL.md for each skill, mode 0644, with the marker line,
// and a second run writes the same bytes.
func TestDestWritesFourSkillsWithMarkerAndMode(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "out")
	if _, err := Install(fakeHome(t), Options{Dest: dest}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	first := map[string]string{}
	for _, skill := range SkillNames() {
		file := filepath.Join(dest, skill, "SKILL.md")
		fi, err := os.Stat(file)
		if err != nil {
			t.Fatalf("stat %s: %v", file, err)
		}
		if got := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
			t.Errorf("%s mode = %o, want 0644", file, got)
		}
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !hasMarker(string(b)) {
			t.Errorf("%s has no marker line", file)
		}
		first[skill] = string(b)
	}
	if _, err := Install(fakeHome(t), Options{Dest: dest}); err != nil {
		t.Fatalf("second Install: %v", err)
	}
	for _, skill := range SkillNames() {
		b, err := os.ReadFile(filepath.Join(dest, skill, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != first[skill] {
			t.Errorf("second run changed %s", skill)
		}
	}
}

// TestForeignSkillFileRefusedOthersReported: a foreign file at one of the
// paths is refused and left byte-identical, the others are reported as not
// written, nothing is written, and the call fails naming the foreign file.
func TestForeignSkillFileRefusedOthersReported(t *testing.T) {
	d := fakeHome(t)
	if _, err := Install(d, Options{Names: []string{"codex"}}); err != nil {
		t.Fatalf("first install: %v", err)
	}
	foreign := skillFileOf(d.Home, CodeWriterSkill, ".codex", "skills")
	mustWriteFile(t, foreign, "my own writer skill\n")
	steps, err := Install(d, Options{Names: []string{"codex"}})
	if err == nil || !strings.Contains(err.Error(), foreign) {
		t.Fatalf("error = %v, want one naming %s", err, foreign)
	}
	if b, _ := os.ReadFile(foreign); string(b) != "my own writer skill\n" {
		t.Errorf("foreign file changed: %q", b)
	}
	manager := skillFileOf(d.Home, SkillName, ".codex", "skills")
	b, readErr := os.ReadFile(manager)
	if readErr != nil {
		t.Fatal(readErr)
	}
	want, err := SkillFor(SkillName)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Error("refusal changed the manager skill")
	}
	if len(steps) != len(SkillNames()) {
		t.Fatalf("steps = %+v, want one per skill", steps)
	}
	seen := map[string]bool{}
	for _, st := range steps {
		if st.Status != Skipped {
			t.Errorf("step %+v = %q, want skipped", st, st.Status)
		}
		if !strings.Contains(st.Note, "refused") && !strings.Contains(st.Note, "not overwritten") {
			t.Errorf("step %+v note does not say why", st)
		}
		seen[st.Path] = true
	}
	for _, skill := range SkillNames() {
		if !seen[skillFileOf(d.Home, skill, ".codex", "skills")] {
			t.Errorf("%s was not reported", skill)
		}
	}
}

// TestInstallWarnsOnceForUnparsableRules: an unparsable rules file prints exactly
// one warning line and all skills are still written.
func TestInstallWarnsOnceForUnparsableRules(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	d := Dirs{Home: home}

	// Create an unparsable rules file
	rulesDir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(rulesDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	rulesFile := filepath.Join(rulesDir, "rules.toml")
	if err := os.WriteFile(rulesFile, []byte("not valid toml ["), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Capture stderr to count warnings
	oldStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	steps, err := Install(d, Options{Names: []string{"claude"}})

	// Close writer and restore stderr before reading
	w.Close()
	os.Stderr = oldStderr

	if err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	// Read stderr output
	var buf bytes.Buffer
	buf.ReadFrom(r)
	stderr := buf.String()

	// Count warning lines - the warning message uses the full path
	warningCount := strings.Count(stderr, "does not parse")
	if warningCount != 1 {
		t.Errorf("warning printed %d times, want 1; stderr: %q", warningCount, stderr)
	}

	// All skills should still be written
	for _, step := range steps {
		if step.Status != Written {
			t.Errorf("step %+v not written", step)
		}
	}
}
