package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestInstallUnnamedRefusedRunsOffers: bare install skips a found harness whose
// skill folders are symlinks and goes on (D-1646).
func TestInstallUnnamedRefusedRunsOffers(t *testing.T) {
	// symlinkAgents makes every ~/.agents/skills/<skill> folder a symlink.
	symlinkAgents := func(t *testing.T, home string) string {
		elsewhere := t.TempDir()
		skills := filepath.Join(home, ".agents", "skills")
		if err := os.MkdirAll(skills, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, skill := range install.SkillNames() {
			if err := os.Symlink(elsewhere, filepath.Join(skills, skill)); err != nil {
				t.Fatal(err)
			}
		}
		return elsewhere
	}
	refusedCount := fmt.Sprintf("(%d of its files refused)", len(install.SkillNames()))
	// skipLines returns the stdout lines that start the agents skip.
	skipLines := func(stdout string) []string {
		var lines []string
		for _, line := range strings.Split(stdout, "\n") {
			if strings.HasPrefix(line, "skipped agents: ") {
				lines = append(lines, line)
			}
		}
		return lines
	}
	t.Run("claude written, offers run", func(t *testing.T) {
		home := isolatePlugin(t)
		elsewhere := symlinkAgents(t, home)
		if err := os.Mkdir(filepath.Join(home, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		var calls []string
		installPluginDeps = func() install.PluginDeps { return fakePlugin(&calls, "n\nn\ny\n") }
		t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
		var cmdErr error
		stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), nil) })
		if cmdErr != nil {
			t.Fatalf("cmdInstall: %v", cmdErr)
		}
		lines := skipLines(stdout)
		if len(lines) != 1 || !strings.Contains(lines[0], "is a symlink") || !strings.Contains(lines[0], refusedCount) {
			t.Errorf("agents skip lines = %q, want one naming the symlink and %s", lines, refusedCount)
		}
		for _, skill := range install.SkillNames() {
			want, err := install.SkillFor(skill)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, ".claude", "skills", skill, "SKILL.md")
			if b, _ := os.ReadFile(path); string(b) != want {
				t.Errorf("%s = %.40q, want the %s skill", path, b, skill)
			}
		}
		if !strings.Contains(stdout, "plugin: claude") || !strings.Contains(stdout, "hook: claude:") {
			t.Errorf("plugin or hook step did not run:\n%s", stdout)
		}
		if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
			t.Errorf("written through the symlink: %v", entries)
		}
	})
	t.Run("newline in home keeps one line", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows does not allow a newline in a folder name")
		}
		isolateHome(t)
		home := filepath.Join(t.TempDir(), "a\nb")
		if err := os.Mkdir(home, 0o755); err != nil {
			t.Fatal(err)
		}
		testenv.Home(t, home)
		symlinkAgents(t, home)
		var cmdErr error
		stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"--no-plugins"}) })
		if cmdErr != nil {
			t.Fatalf("cmdInstall: %v", cmdErr)
		}
		lines := skipLines(stdout)
		if len(lines) != 1 || !strings.Contains(lines[0], "nothing written through agents's paths") || !strings.Contains(lines[0], refusedCount) {
			t.Errorf("agents skip lines = %q, want the whole skip on one line", lines)
		}
	})
	t.Run("only the refused harness found", func(t *testing.T) {
		home := isolateHome(t)
		symlinkAgents(t, home)
		var cmdErr error
		_, stderr := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"--no-plugins"}) })
		if cmdErr != nil {
			t.Fatalf("cmdInstall: %v", cmdErr)
		}
		if strings.Contains(stderr, "no harness folder found") {
			t.Errorf("stderr = %q, want no hint: agents was found", stderr)
		}
	})
	t.Run("named agents stops", func(t *testing.T) {
		home := isolateHome(t)
		symlinkAgents(t, home)
		err := cmdInstall(context.Background(), []string{"agents", "--no-plugins"})
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("error = %v, want the symlink refusal", err)
		}
	})
}
