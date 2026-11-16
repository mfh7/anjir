package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
)

// isolateHome points HOME at a temp dir, clears CLAUDE_CONFIG_DIR, and moves
// the cwd out of any repository, away from the real home directory.
func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Chdir(t.TempDir())
	return home
}

// TestInstallCommandIsRegistered: install is in the command table, registered
// from install_cmd.go.
func TestInstallCommandIsRegistered(t *testing.T) {
	if commands["install"] == nil {
		t.Fatal(`commands["install"] is not registered`)
	}
}

// TestInstallDestFlagWritesSkill: --dest writes each skill under the given
// folder, with its own frontmatter name.
func TestInstallDestFlagWritesSkill(t *testing.T) {
	isolateHome(t)
	dest := t.TempDir()
	if err := cmdInstall(context.Background(), []string{"--dest", dest}); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}
	for _, skill := range install.SkillNames() {
		b, err := os.ReadFile(filepath.Join(dest, skill, "SKILL.md"))
		if err != nil {
			t.Fatalf("%s not written: %v", skill, err)
		}
		if !strings.HasPrefix(string(b), "---\nname: "+skill+"\n") {
			t.Errorf("%s frontmatter missing: %.80q", skill, b)
		}
	}
}

// TestInstallDryRunFlagAfterHarnessName: the flag may come after a harness
// name, and a dry run creates no folder for the named harness.
func TestInstallDryRunFlagAfterHarnessName(t *testing.T) {
	home := isolateHome(t)
	if err := cmdInstall(context.Background(), []string{"claude", "--dry-run"}); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude")); err == nil {
		t.Error("dry run created ~/.claude")
	}
}

// TestInstallHintWhenNoHarnessFound: with no harness folder and no name, install
// writes nothing and says on stderr how to name a harness.
func TestInstallHintWhenNoHarnessFound(t *testing.T) {
	isolateHome(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stderr
	os.Stderr = w
	cmdErr := cmdInstall(context.Background(), nil)
	os.Stderr = saved
	w.Close()
	out, _ := io.ReadAll(r)
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if !strings.Contains(string(out), "anjir2 install claude") {
		t.Errorf("stderr = %q, want the hint naming a harness", out)
	}
}

// TestInstallUnknownHarnessIsError: an unknown harness name fails with the name.
func TestInstallUnknownHarnessIsError(t *testing.T) {
	isolateHome(t)
	err := cmdInstall(context.Background(), []string{"nope"})
	if err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("error = %v, want one naming nope", err)
	}
}

// TestFormatStep: each status prints its own line.
func TestFormatStep(t *testing.T) {
	for _, tc := range []struct {
		step install.Step
		want string
	}{
		{install.Step{Status: install.Written, Path: "/x/SKILL.md"}, "wrote /x/SKILL.md"},
		{install.Step{Status: install.WouldWrite, Path: "/x/SKILL.md"}, "would write /x/SKILL.md"},
		{install.Step{Status: install.Skipped, Harness: "pi", Note: "no folder"}, "skipped pi: no folder"},
		{install.Step{Status: install.Skipped, Path: "/x/SKILL.md", Note: "refused"}, "skipped /x/SKILL.md: refused"},
	} {
		if got := formatStep(tc.step); got != tc.want {
			t.Errorf("formatStep(%+v) = %q, want %q", tc.step, got, tc.want)
		}
	}
}

// TestInstallRefusalPrintsEveryStep: a refused file still prints a line for
// every planned file, each naming its path, and the command fails.
func TestInstallRefusalPrintsEveryStep(t *testing.T) {
	isolateHome(t)
	dest := t.TempDir()
	foreign := filepath.Join(dest, "anjir2-code-writer", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(foreign), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(foreign, []byte("my own writer skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	cmdErr := cmdInstall(context.Background(), []string{"--dest", dest})
	os.Stdout = saved
	w.Close()
	out, _ := io.ReadAll(r)
	if cmdErr == nil || !strings.Contains(cmdErr.Error(), foreign) {
		t.Fatalf("error = %v, want one naming %s", cmdErr, foreign)
	}
	for _, skill := range install.SkillNames() {
		path := filepath.Join(dest, skill, "SKILL.md")
		if !strings.Contains(string(out), path) {
			t.Errorf("stdout does not report %s:\n%s", path, out)
		}
	}
	if b, _ := os.ReadFile(foreign); string(b) != "my own writer skill\n" {
		t.Errorf("foreign file changed: %q", b)
	}
}

// TestInstallTestsDoNotReadTheRealRepo: install reads the project.toml of the
// repository at the cwd, never the one of the checkout that holds the test.
func TestInstallTestsDoNotReadTheRealRepo(t *testing.T) {
	requireGit(t)
	isolateHome(t)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(repo, ".anjir2", "project.toml")
	if err := os.WriteFile(project, []byte("test_cmd = \"true\"\n[models.\"x/y\"]\nflavor = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	err := cmdInstall(context.Background(), []string{"--dest", t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), project) {
		t.Fatalf("error = %v, want the config refusal naming %s", err, project)
	}
	t.Chdir(t.TempDir())
	if err := cmdInstall(context.Background(), []string{"--dest", t.TempDir()}); err != nil {
		t.Fatalf("cmdInstall outside a repository: %v", err)
	}
}

// TestInstallRefusesCopy: install from a copy of a worktree fails before it
// writes anything.
func TestInstallRefusesCopy(t *testing.T) {
	requireGit(t)
	isolateHome(t)
	repo := initRepo(t)
	linked := addWorktree(t, repo)
	copyDir := filepath.Join(t.TempDir(), "review-copy")
	copyTree(t, linked, copyDir)
	dest := t.TempDir()
	t.Chdir(copyDir)
	err := cmdInstall(context.Background(), []string{"--dest", dest})
	if err == nil || !strings.Contains(err.Error(), "not a worktree of the repository") {
		t.Fatalf("error = %v, want the copy refusal", err)
	}
	entries, err := os.ReadDir(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("dest holds %d entries after the refusal, want none", len(entries))
	}
}

// TestInstallOutsideRepoStillWorks: outside git, install writes the skills as
// before.
func TestInstallOutsideRepoStillWorks(t *testing.T) {
	isolateHome(t)
	dest := t.TempDir()
	t.Chdir(t.TempDir())
	if err := cmdInstall(context.Background(), []string{"--dest", dest}); err != nil {
		t.Fatalf("cmdInstall: %v", err)
	}
	for _, skill := range install.SkillNames() {
		if _, err := os.Stat(filepath.Join(dest, skill, "SKILL.md")); err != nil {
			t.Errorf("%s not written: %v", skill, err)
		}
	}
}
