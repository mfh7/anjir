package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestInstallPrintHooksPrintsSnippetWritesNothing: --print-hooks prints the
// SessionStart hook for the running executable and writes no file or folder, in the
// home directory or in CLAUDE_CONFIG_DIR.
func TestInstallPrintHooksPrintsSnippetWritesNothing(t *testing.T) {
	home := t.TempDir()
	claudeDir := t.TempDir()
	t.Setenv("HOME", home)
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
	t.Setenv("HOME", t.TempDir())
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
// hook as well, with the session-start command of this executable, and the
// clear, compact, startup and resume matcher.
func TestInstallPrintHooksPrintsSessionStart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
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
}
