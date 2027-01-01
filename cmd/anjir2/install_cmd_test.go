package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isolateHome points HOME at a temp dir, clears CLAUDE_CONFIG_DIR, and moves
// the cwd out of any repository, away from the real home directory.
func isolateHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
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
	want := project
	if resolved, err := filepath.EvalSymlinks(project); err == nil {
		want = resolved
	}
	err := cmdInstall(context.Background(), []string{"--dest", t.TempDir()})
	if err == nil {
		t.Fatal("cmdInstall in the config repo: want a refusal")
	}
	got := err.Error()
	if !strings.Contains(got, want) && !(runtime.GOOS == "darwin" && strings.Contains(got, project)) {
		t.Fatalf("error = %v, want the config refusal naming %s", err, want)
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

// ledgerRepo creates a git repository with a ledger holding claude.home.
func ledgerRepo(t *testing.T, claudeHome string) string {
	t.Helper()
	requireGit(t)
	repo := initRepo(t)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("claude.home", claudeHome); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestInstallClaudeTargetDefaultIgnoresInheritedEnv: an inherited
// CLAUDE_CONFIG_DIR never chooses the target. Without a repository ledger the
// skill goes to <home>/.claude, the first line names that default, and nothing
// is created under the inherited profile.
func TestInstallClaudeTargetDefaultIgnoresInheritedEnv(t *testing.T) {
	home := isolateHome(t)
	bench := filepath.Join(t.TempDir(), "bench")
	t.Setenv("CLAUDE_CONFIG_DIR", bench)
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude", "--no-plugins", "--dry-run"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if got, want := firstLine(stdout), "Claude profile: "+filepath.Join(home, ".claude")+" (default)"; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
	stdout, _ = capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude", "--no-plugins"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude", "skills", "anjir2-manager", "SKILL.md")); err != nil {
		t.Errorf("skill not written under home: %v", err)
	}
	if _, err := os.Lstat(bench); err == nil {
		t.Error("the inherited profile was created")
	}
}

// TestInstallClaudeTargetFromClaudeHome: a ledger with claude.home sends the
// skills there even with a different inherited profile, and the first line
// names the source. A repository without a ledger gets the default and no
// ledger is created.
func TestInstallClaudeTargetFromClaudeHome(t *testing.T) {
	home := isolateHome(t)
	dev := filepath.Join(t.TempDir(), "dev")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(t.TempDir(), "bench"))
	repo := ledgerRepo(t, dev)
	t.Chdir(repo)
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude", "--no-plugins"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if got, want := firstLine(stdout), "Claude profile: "+dev+" (claude.home)"; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dev, "skills", "anjir2-manager", "SKILL.md")); err != nil {
		t.Errorf("skill not written under claude.home: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude")); err == nil {
		t.Error("~/.claude was created although claude.home is set")
	}

	bare := initRepo(t)
	t.Chdir(bare)
	if cmdErr := cmdInstall(context.Background(), []string{"claude", "--no-plugins"}); cmdErr != nil {
		t.Fatalf("cmdInstall without a ledger: %v", cmdErr)
	}
	if _, err := os.Stat(filepath.Join(bare, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Errorf("install created a ledger: %v", err)
	}
}

// TestInstallWarnsOnInheritedClaudeConfigDir: the profile line is followed by
// exactly one note or warning only when the target differs from what a bare
// claude would use.
func TestInstallWarnsOnInheritedClaudeConfigDir(t *testing.T) {
	for _, tc := range []struct {
		name string
		home bool   // the ledger holds claude.home=<tmp>/dev
		env  string // the inherited CLAUDE_CONFIG_DIR: "", "dev" or "bench"
		kind string // "note", "warning" or "" for no second line
	}{
		{name: "claude.home, env unset", home: true, kind: "note"},
		{name: "claude.home, env same", home: true, env: "dev"},
		{name: "no claude.home, env unset"},
		{name: "no claude.home, env other", env: "bench", kind: "warning"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := isolateHome(t)
			dirs := map[string]string{
				"dev":   filepath.Join(t.TempDir(), "dev"),
				"bench": filepath.Join(t.TempDir(), "bench"),
			}
			inherited := dirs[tc.env]
			t.Setenv("CLAUDE_CONFIG_DIR", inherited)
			target := filepath.Join(home, ".claude")
			if tc.home {
				t.Chdir(ledgerRepo(t, dirs["dev"]))
				target = dirs["dev"]
			}
			var cmdErr error
			stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude", "--no-plugins"}) })
			if cmdErr != nil {
				t.Fatalf("cmdInstall: %v", cmdErr)
			}
			lines := strings.Split(stdout, "\n")
			if len(lines) < 3 {
				t.Fatalf("stdout = %q, want a profile line and a step line", stdout)
			}
			var want string
			switch tc.kind {
			case "note":
				want = "note: a bare claude in this shell uses " + quoted(filepath.Join(home, ".claude")) +
					"; install targets " + quoted(target) + " (claude.home). Start each seat session with: CLAUDE_CONFIG_DIR=" + quoted(target) + " claude"
			case "warning":
				want = "warning: this shell has CLAUDE_CONFIG_DIR=" + quoted(inherited) + "; install targets " + quoted(target) +
					". Start each seat session with: CLAUDE_CONFIG_DIR=" + quoted(target) + " claude (or keep " + quoted(inherited) +
					" on purpose: anjir2 set claude.home " + quoted(inherited) + ")"
			}
			if want == "" {
				if strings.HasPrefix(lines[1], "note:") || strings.HasPrefix(lines[1], "warning:") {
					t.Errorf("second line = %q, want none", lines[1])
				}
				return
			}
			if lines[1] != want {
				t.Errorf("second line = %q, want %q", lines[1], want)
			}
		})
	}
}

// quoted is a path as the profile lines show it: shell-quoted when it needs it.
func quoted(path string) string { return install.ShellPath(path) }

// TestInstallPrintsBypassAndHerdrNotes: install prints the bypass note after
// the hook offer and the herdr integration note after it, both from one
// read-only herdr status call on the install target, and writes no settings.
func TestInstallPrintsBypassAndHerdrNotes(t *testing.T) {
	home := isolateHome(t)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	profile := filepath.Join(home, ".claude")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}
	var envs []string
	installPluginDeps = func() install.PluginDeps {
		return install.PluginDeps{
			Run: func(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
				if name == "herdr" {
					envs = append(envs, strings.Join(env, ","))
					return []byte("claude: not installed (" + profile + "/hooks/herdr-agent-state.sh)\n"), nil
				}
				return nil, nil
			},
			LookPath: func(string) (string, error) { return "/bin/x", nil },
			In:       strings.NewReader(""),
			Terminal: true,
		}
	}
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })

	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	// A fresh temp home has neither group, so the line names both of them.
	hook := strings.Index(stdout, "hook: claude hooks: not added")
	bypass := strings.Index(stdout, "note: anjir2 starts Claude workers with --dangerously-skip-permissions.")
	herdr := strings.Index(stdout, "herdr integration: claude is not installed in ")
	if hook < 0 || bypass < 0 || herdr < 0 {
		t.Fatalf("stdout lacks a line: hook %d, bypass %d, herdr %d:\n%s", hook, bypass, herdr, stdout)
	}
	if !(hook < bypass && bypass < herdr) {
		t.Errorf("lines are out of order: hook %d, bypass %d, herdr %d", hook, bypass, herdr)
	}
	if want := "CLAUDE_CONFIG_DIR=" + profile; len(envs) != 1 || envs[0] != want {
		t.Errorf("status env = %v, want one call with %q", envs, want)
	}
	if _, err := os.Lstat(filepath.Join(profile, "settings.json")); !os.IsNotExist(err) {
		t.Errorf("install wrote settings.json: %v", err)
	}
}
