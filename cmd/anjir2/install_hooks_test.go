package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/install"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestInstallPrintHooksPrintsSnippetWritesNothing: --print-hooks prints the
// SessionStart hook for the running executable and writes no file or folder, in the
// home directory or in CLAUDE_CONFIG_DIR.
func TestInstallPrintHooksPrintsSnippetWritesNothing(t *testing.T) {
	home := t.TempDir()
	claudeDir := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", claudeDir)
	t.Chdir(t.TempDir())

	var cmdErr error
	stdout, _ := capture(t, func() {
		cmdErr = cmdInstall(context.Background(), []string{"claude", "--print-hooks"})
	})
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}

	var got struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Type    string `json:"type"`
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if len(got.Hooks) != 3 {
		t.Fatalf("hook events = %v, want SessionStart, PreToolUse and UserPromptSubmit", got.Hooks)
	}
	groups := got.Hooks["SessionStart"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("SessionStart hooks = %+v, want one group with one command", groups)
	}
	hook := groups[0].Hooks[0]
	if hook.Type != "command" {
		t.Errorf("type = %q, want command", hook.Type)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if want := "'" + exe + "' event session-start"; hook.Command != want {
		t.Errorf("command = %q, want %q", hook.Command, want)
	}

	for _, dir := range []string{home, claudeDir} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		if len(entries) != 0 {
			t.Errorf("%s is not empty: %v", dir, entries)
		}
	}
}

// TestInstallPrintHooksRejectsOtherFlags: with --print-hooks, any other flag
// is a usage error, including one set to its default value.
func TestInstallPrintHooksRejectsOtherFlags(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"claude", "--print-hooks", "--dest", t.TempDir()},
		{"claude", "--print-hooks", "--dest="},
		{"claude", "--print-hooks", "--dry-run"},
		{"claude", "--print-hooks", "--dry-run=false"},
	} {
		err := cmdInstall(context.Background(), args)
		if err == nil || !strings.Contains(err.Error(), "--print-hooks") {
			t.Errorf("%v: error = %v, want the --print-hooks usage line", args, err)
		}
	}
}

// TestInstallPrintHooksPrintsSessionStart: --print-hooks prints the SessionStart
// hook with the session-start command of this executable and the clear, compact,
// startup and resume matcher, and the PreToolUse guard with the question tool
// matcher and the pre-tool-use command.
func TestInstallPrintHooksPrintsSessionStart(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Chdir(t.TempDir())

	var cmdErr error
	stdout, _ := capture(t, func() {
		cmdErr = cmdInstall(context.Background(), []string{"claude", "--print-hooks"})
	})
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	var got struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	groups := got.Hooks["SessionStart"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("SessionStart hooks = %+v, want one group with one command", groups)
	}
	if groups[0].Matcher != "clear|compact|startup|resume" {
		t.Errorf("matcher = %q", groups[0].Matcher)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	if want := "'" + exe + "' event session-start"; groups[0].Hooks[0].Command != want {
		t.Errorf("command = %q, want %q", groups[0].Hooks[0].Command, want)
	}
	guard := got.Hooks["PreToolUse"]
	if len(guard) != 1 || len(guard[0].Hooks) != 1 {
		t.Fatalf("PreToolUse hooks = %+v, want one group with one command", guard)
	}
	if want := "AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit"; guard[0].Matcher != want {
		t.Errorf("PreToolUse matcher = %q, want %q", guard[0].Matcher, want)
	}
	if want := "'" + exe + "' event pre-tool-use"; guard[0].Hooks[0].Command != want {
		t.Errorf("PreToolUse command = %q, want %q", guard[0].Hooks[0].Command, want)
	}
	prompt := got.Hooks["UserPromptSubmit"]
	if len(prompt) != 1 || len(prompt[0].Hooks) != 1 {
		t.Fatalf("UserPromptSubmit hooks = %+v, want one group with one command", prompt)
	}
	if prompt[0].Matcher != "" {
		t.Errorf("UserPromptSubmit matcher = %q, want none", prompt[0].Matcher)
	}
	if want := "'" + exe + "' event user-prompt"; prompt[0].Hooks[0].Command != want {
		t.Errorf("UserPromptSubmit command = %q, want %q", prompt[0].Hooks[0].Command, want)
	}
}

// TestInstallHookOfferUsesInstallTarget: the group line names the install
// target <home>/.claude, the question is the plain one, and neither names the
// inherited CLAUDE_CONFIG_DIR.
func TestInstallHookOfferUsesInstallTarget(t *testing.T) {
	home := isolatePlugin(t)
	bench := filepath.Join(t.TempDir(), "bench")
	t.Setenv("CLAUDE_CONFIG_DIR", bench)
	t.Chdir(t.TempDir())
	installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "n\nn\ny\n") }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	profile := filepath.Join(home, ".claude")
	settings := filepath.Join(profile, "settings.json")
	if ok, err := install.HasSessionStartHook(profile); err != nil || !ok {
		t.Fatalf("HasSessionStartHook = %v, %v; want the hook in %s", ok, err, settings)
	}
	if want := "anjir2 can add these 3 hooks to Claude Code:\n\n  1. Session restore\n"; !strings.Contains(stdout, want) {
		t.Errorf("the question is not the plain one:\n%s", stdout)
	}
	if want := "hook: claude hooks: this group is added to " + install.ShellPath(settings) + ":"; !strings.Contains(stdout, want) {
		t.Errorf("the detail line does not name %s:\n%s", settings, stdout)
	}
	if _, err := os.Lstat(bench); err == nil {
		t.Errorf("the inherited profile %s was written", bench)
	}
}

// TestInstallHookAndPluginsShareOneReader: the plugin step and the hook step
// read one reader, so each question takes its own line and the last y answers
// the hook.
func TestInstallHookAndPluginsShareOneReader(t *testing.T) {
	home := isolatePlugin(t)
	installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "n\nn\ny\n") }
	t.Cleanup(func() { installPluginDeps = func() install.PluginDeps { return fakePlugin(nil, "") } })
	var cmdErr error
	stdout, _ := capture(t, func() { cmdErr = cmdInstall(context.Background(), []string{"claude"}) })
	if cmdErr != nil {
		t.Fatalf("cmdInstall: %v", cmdErr)
	}
	if n := strings.Count(stdout, "not installed (answered no)"); n != 2 {
		t.Errorf("%d plugin questions took their own line, want 2:\n%s", n, stdout)
	}
	profile := filepath.Join(home, ".claude")
	if ok, err := install.HasSessionStartHook(profile); err != nil || !ok {
		t.Errorf("the hook did not get the last y: %v, %v\n%s", ok, err, stdout)
	}
}
