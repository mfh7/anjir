package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/testenv"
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
	testenv.Home(t, home)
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
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".claude", "skills", "anjir2-manager", "SKILL.md")); err != nil {
		t.Errorf("skill gone after a plugin failure: %v", err)
	}
	if len(calls) == 0 {
		t.Error("fake runner not used")
	}
}

// TestInstallNoPluginsFlag: --no-plugins names plugins only; the hook step
// still runs.
func TestInstallNoPluginsFlag(t *testing.T) {
	isolatePlugin(t)
	var calls []string
	installPluginDeps = func() install.PluginDeps { return fakePlugin(&calls, "y\n") }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	stdout, _ := capture(t, func() { _ = cmdInstall(context.Background(), []string{"claude", "--no-plugins"}) })
	// Lines, not text: the herdr integration note names a plugin-free command
	// whose argument holds "plugin" as a word too.
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "plugin:") {
			t.Errorf("--no-plugins printed %q", line)
		}
	}
	// The herdr integration note runs its own read-only status call, which is
	// not a plugin install.
	for _, call := range calls {
		if !strings.HasPrefix(call, "herdr integration ") {
			t.Errorf("--no-plugins ran %q", call)
		}
	}
	if !strings.Contains(stdout, "hook: claude: added to") {
		t.Errorf("--no-plugins skipped the hook step: %q", stdout)
	}
}

// TestPluginOfferUsesInstallTarget: with an inherited CLAUDE_CONFIG_DIR that is
// not the target, every claude CLI call gets the target as CLAUDE_CONFIG_DIR,
// the detail line shows that prefix, and the inherited profile is never named.
func TestPluginOfferUsesInstallTarget(t *testing.T) {
	home := isolatePlugin(t)
	bench := filepath.Join(t.TempDir(), "bench")
	t.Setenv("CLAUDE_CONFIG_DIR", bench)
	target := filepath.Join(home, ".claude")
	t.Chdir(t.TempDir())
	var calls, envs []string
	installPluginDeps = func() install.PluginDeps {
		return install.PluginDeps{
			Run: func(_ context.Context, env []string, name string, args ...string) ([]byte, error) {
				calls = append(calls, name+" "+strings.Join(args, " "))
				envs = append(envs, strings.Join(env, ","))
				if len(args) > 1 && args[1] == "install" {
					return []byte("nope"), errors.New("exit status 1")
				}
				return nil, nil
			},
			LookPath: func(string) (string, error) { return "/bin/x", nil },
			In:       strings.NewReader("y\ny\n"),
			Terminal: true,
		}
	}
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if len(calls) == 0 {
		t.Fatal("fake runner not used")
	}
	for i, env := range envs {
		if env != "CLAUDE_CONFIG_DIR="+target {
			t.Errorf("call %s env = %q, want the install target", calls[i], env)
		}
	}
	if !strings.Contains(stdout, "plugin: claude humanizer: install runs: CLAUDE_CONFIG_DIR="+install.ShellPath(target)+" ") {
		t.Errorf("the detail line does not show the target prefix: %q", stdout)
	}
	offer := stdout[strings.Index(stdout, "plugin: claude"):]
	if strings.Contains(offer, "bench") {
		t.Errorf("the plugin offer names the inherited profile: %q", offer)
	}
}
