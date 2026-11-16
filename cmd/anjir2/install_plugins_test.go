package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
)

// Every test of this package gets fake plugin seams: no test reaches a harness CLI.
func init() {
	installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") }
}

func fakePlugin(calls *[]string, answers string) install.PluginDeps {
	return install.PluginDeps{
		Run: func(_ context.Context, _ []string, name string, args ...string) ([]byte, error) {
			if calls != nil {
				*calls = append(*calls, name+" "+strings.Join(args, " "))
			}
			if len(args) > 1 && args[1] == "install" {
				return []byte("nope"), errors.New("exit status 1")
			}
			return nil, nil
		},
		LookPath: func(string) (string, error) { return "/bin/x", nil },
		In:       strings.NewReader(answers),
		Terminal: true,
	}
}

// isolatePlugin points HOME and CLAUDE_CONFIG_DIR at fresh temp directories,
// moves the cwd out of any repository, and returns the home.
func isolatePlugin(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	return home
}

func TestUsageListsNoPlugins(t *testing.T) {
	isolatePlugin(t)
	if !strings.Contains(usage, "--no-plugins") {
		t.Error("usage lacks --no-plugins")
	}
}

func TestInstallPrintsPluginLinesAfterSteps(t *testing.T) {
	isolatePlugin(t)
	var calls []string
	installPluginDeps = func() install.PluginDeps { return fakePlugin(&calls, "y\nn\n") }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude"}) })
	if cmdErr != nil {
		t.Fatalf("a plugin failure changed the exit: %v", cmdErr)
	}
	w := strings.Index(stdout, "wrote ")
	p := strings.Index(stdout, "plugin: claude humanizer: failed at")
	if w < 0 || p < w || !strings.Contains(stdout, "plugin: claude antislop: not installed (answered no)") {
		t.Errorf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "skills", "anjir2-manager", "SKILL.md")); err != nil {
		t.Errorf("skill gone after a plugin failure: %v", err)
	}
	if len(calls) == 0 {
		t.Error("fake runner not used")
	}
}

func TestInstallNoPluginsFlag(t *testing.T) {
	isolatePlugin(t)
	var calls []string
	installPluginDeps = func() install.PluginDeps { return fakePlugin(&calls, "y\n") }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	stdout, _ := capture(t, func() { _ = cmdInstall(context.Background(), []string{"claude", "--no-plugins"}) })
	if strings.Contains(stdout, "plugin:") || len(calls) != 0 {
		t.Errorf("stdout %q calls %v", stdout, calls)
	}
}
