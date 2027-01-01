package install

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// hookCommandOf parses a snippet and returns its one SessionStart hook command.
func hookCommandOf(t *testing.T, snippet string) hookCommand {
	t.Helper()
	var got hookSettings
	if err := json.Unmarshal([]byte(snippet), &got); err != nil {
		t.Fatalf("snippet is not JSON: %v\n%s", err, snippet)
	}
	groups := got.Hooks["SessionStart"]
	if len(groups) != 1 || len(groups[0].Hooks) != 1 {
		t.Fatalf("SessionStart hooks = %+v, want one group with one command", groups)
	}
	return groups[0].Hooks[0]
}

// TestHookSnippetParsesBack: the snippet is valid JSON with the expected
// command (shell-quoted executable), two-space indent and a trailing newline.
func TestHookSnippetParsesBack(t *testing.T) {
	snippet := HookSnippet("/usr/local/bin/anjir2")
	if !strings.HasSuffix(snippet, "\n") {
		t.Error("snippet has no trailing newline")
	}
	if !strings.Contains(snippet, "\n  \"hooks\": {\n") {
		t.Errorf("snippet is not indented with two spaces:\n%s", snippet)
	}
	cmd := hookCommandOf(t, snippet)
	if cmd.Type != "command" {
		t.Errorf("type = %q, want command", cmd.Type)
	}
	if want := "'/usr/local/bin/anjir2' event session-start"; cmd.Command != want {
		t.Errorf("command = %q, want %q", cmd.Command, want)
	}
}

// TestHookSnippetShellQuotesTheExe: an executable path is always shell-quoted,
// so spaces, quotes and other shell metacharacters survive.
func TestHookSnippetShellQuotesTheExe(t *testing.T) {
	for _, tc := range []struct {
		exe  string
		want string
	}{
		{"/path with space/anjir2", "'/path with space/anjir2' event session-start"},
		{`/path/"quoted"/anjir2`, `'/path/"quoted"/anjir2' event session-start`},
		{`C:\anjir2\anjir2.exe`, `'C:\anjir2\anjir2.exe' event session-start`},
		{`/path/with'single/anjir2`, `'/path/with'"'"'single/anjir2' event session-start`},
	} {
		cmd := hookCommandOf(t, HookSnippet(tc.exe))
		if cmd.Command != tc.want {
			t.Errorf("exe %q: command = %q, want %q", tc.exe, cmd.Command, tc.want)
		}
	}
}

// TestShellQuote: shellQuote on the empty string gives ” and on a string
// with only single quotes round-trips through sh -c 'printf %s ...'.
func TestShellQuote(t *testing.T) {
	// Empty string
	if got := shellQuote(""); got != "''" {
		t.Errorf("shellQuote(\"\") = %q, want ''", got)
	}

	// String with only single quotes
	for _, s := range []string{"'", "''", "'''"} {
		quoted := shellQuote(s)
		cmd := exec.Command("sh", "-c", "printf %s "+quoted)
		out, err := cmd.Output()
		if err != nil {
			t.Errorf("shellQuote(%q) = %q; sh -c failed: %v", s, quoted, err)
			continue
		}
		if string(out) != s {
			t.Errorf("shellQuote(%q) = %q; round-trip = %q, want %q", s, quoted, out, s)
		}
	}
}

// TestHookSnippetShellExecution: real shell proof that the quoted command
// executes correctly with problematic paths.
func TestHookSnippetShellExecution(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("/bin/sh not found")
	}

	// Test (a): directory with space, script with single quote in name
	t.Run("SpaceAndQuote", func(t *testing.T) {
		tmp := t.TempDir()
		dir := filepath.Join(tmp, "sp ace")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
		script := filepath.Join(dir, "it's anjir2")
		scriptContent := `#!/bin/sh
printf '%s\n' "$1" "$2" > "$OUT"
`
		if err := os.WriteFile(script, []byte(scriptContent), 0o755); err != nil {
			t.Fatalf("write script: %v", err)
		}
		outFile := filepath.Join(tmp, "out")
		snippet := HookSnippet(script)
		var got struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal([]byte(snippet), &got); err != nil {
			t.Fatalf("snippet is not JSON: %v\n%s", err, snippet)
		}
		groups := got.Hooks["SessionStart"]
		if len(groups) != 1 || len(groups[0].Hooks) != 1 {
			t.Fatalf("SessionStart hooks = %+v, want one group with one command", groups)
		}
		cmdStr := groups[0].Hooks[0].Command
		cmd := exec.Command("sh", "-c", cmdStr)
		cmd.Env = append(os.Environ(), "OUT="+outFile)
		cmd.Args = append(cmd.Args, "event", "session-start")
		if err := cmd.Run(); err != nil {
			t.Fatalf("sh -c failed: %v", err)
		}
		out, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		want := "event\nsession-start\n"
		if string(out) != want {
			t.Errorf("output = %q, want %q", out, want)
		}
	})

	// Test (b): directory with $, `, ", and ;
	t.Run("ShellMetacharacters", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows does not allow a quote in a folder name")
		}
		tmp := t.TempDir()
		dir := filepath.Join(tmp, "a$b`c\"d;e")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", dir, err)
		}
		script := filepath.Join(dir, "script")
		scriptContent := `#!/bin/sh
printf '%s\n' "$1" "$2" > "$OUT"
`
		if err := os.WriteFile(script, []byte(scriptContent), 0o755); err != nil {
			t.Fatalf("write script: %v", err)
		}
		outFile := filepath.Join(tmp, "out")
		dangerFile := filepath.Join(tmp, "danger")
		snippet := HookSnippet(script)
		var got struct {
			Hooks map[string][]struct {
				Hooks []struct {
					Command string `json:"command"`
				} `json:"hooks"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal([]byte(snippet), &got); err != nil {
			t.Fatalf("snippet is not JSON: %v\n%s", err, snippet)
		}
		groups := got.Hooks["SessionStart"]
		if len(groups) != 1 || len(groups[0].Hooks) != 1 {
			t.Fatalf("SessionStart hooks = %+v, want one group with one command", groups)
		}
		cmdStr := groups[0].Hooks[0].Command
		cmd := exec.Command("sh", "-c", cmdStr)
		cmd.Env = append(os.Environ(), "OUT="+outFile)
		if err := cmd.Run(); err != nil {
			t.Fatalf("sh -c failed: %v", err)
		}
		out, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		want := "event\nsession-start\n"
		if string(out) != want {
			t.Errorf("output = %q, want %q", out, want)
		}
		// Check that the semicolon did not execute anything extra
		if _, err := os.Lstat(dangerFile); err == nil {
			t.Error("danger file was created by semicolon injection")
		}
	})
}

// hookGroupsOf parses a snippet into its raw events, so a test can see the keys
// the snippet writes (a matcher key is absent unless it is set).
func hookGroupsOf(t *testing.T, snippet string) map[string][]map[string]any {
	t.Helper()
	var got struct {
		Hooks map[string][]map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(snippet), &got); err != nil {
		t.Fatalf("snippet is not JSON: %v\n%s", err, snippet)
	}
	return got.Hooks
}

// TestHookSnippetHasBothGroups: the snippet has no Stop hook, and exactly the
// three events of this tool: one SessionStart group with the exact matcher and
// the session-start command, one PreToolUse group with the tool-name matcher and
// the pre-tool-use command, and one UserPromptSubmit group with no matcher and
// the user-prompt command, all shell-quoted.
func TestHookSnippetHasBothGroups(t *testing.T) {
	snippet := HookSnippet("/path with space/anjir2")
	events := hookGroupsOf(t, snippet)
	if _, has := events["Stop"]; has || strings.Contains(snippet, "manager-turn") {
		t.Fatalf("snippet has a Stop hook:\n%s", snippet)
	}
	if len(events) != 3 || len(events["SessionStart"]) != 1 || len(events["PreToolUse"]) != 1 || len(events["UserPromptSubmit"]) != 1 {
		t.Fatalf("events = %v, want one SessionStart, one PreToolUse and one UserPromptSubmit group", events)
	}
	for _, tc := range []struct {
		event   string
		matcher any
		command string
	}{
		{"SessionStart", "clear|compact|startup|resume", "'/path with space/anjir2' event session-start"},
		{"PreToolUse", "AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit", "'/path with space/anjir2' event pre-tool-use"},
		// UserPromptSubmit takes no matcher, so the key is absent.
		{"UserPromptSubmit", nil, "'/path with space/anjir2' event user-prompt"},
	} {
		group := events[tc.event][0]
		if got := group["matcher"]; got != tc.matcher {
			t.Errorf("%s matcher = %v, want %s", tc.event, got, tc.matcher)
		}
		hooks, ok := group["hooks"].([]any)
		if !ok || len(hooks) != 1 {
			t.Fatalf("%s hooks = %v, want one command", tc.event, group["hooks"])
		}
		hook, ok := hooks[0].(map[string]any)
		if !ok || hook["type"] != "command" {
			t.Fatalf("%s hook = %v, want a command", tc.event, hooks[0])
		}
		if hook["command"] != tc.command {
			t.Errorf("%s command = %v, want %q", tc.event, hook["command"], tc.command)
		}
	}
}

// TestMissingSnippetOnlyMissing: the snippet the offer shows holds exactly the
// groups that are missing, in the format of HookSnippet.
func TestMissingSnippetOnlyMissing(t *testing.T) {
	snippet := missingSnippet("/opt/anjir2", true, true, true)
	if events := hookGroupsOf(t, snippet); len(events) != 0 {
		t.Errorf("all present: events = %v, want none", events)
	}
	for _, tc := range []struct {
		name   string
		ss, pg bool
		up     bool
		events []string
	}{
		{"all missing", false, false, false, []string{"SessionStart", "PreToolUse", "UserPromptSubmit"}},
		{"SessionStart present", true, false, false, []string{"PreToolUse", "UserPromptSubmit"}},
		{"PreToolUse present", false, true, false, []string{"SessionStart", "UserPromptSubmit"}},
		{"UserPromptSubmit present", false, false, true, []string{"SessionStart", "PreToolUse"}},
		{"only SessionStart missing", false, true, true, []string{"SessionStart"}},
		{"only PreToolUse missing", true, false, true, []string{"PreToolUse"}},
		{"only UserPromptSubmit missing", true, true, false, []string{"UserPromptSubmit"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snippet := missingSnippet("/opt/anjir2", tc.ss, tc.pg, tc.up)
			events := hookGroupsOf(t, snippet)
			if len(events) != len(tc.events) {
				t.Fatalf("events = %v, want %v", events, tc.events)
			}
			for _, event := range tc.events {
				want := hookGroupsOf(t, HookSnippet("/opt/anjir2"))[event]
				got := events[event]
				if len(got) != 1 || len(want) != 1 {
					t.Fatalf("%s = %v, want %v", event, got, want)
				}
				if want[0]["matcher"] != got[0]["matcher"] {
					t.Errorf("%s matcher = %v, want %v", event, got[0]["matcher"], want[0]["matcher"])
				}
			}
			if !strings.HasSuffix(snippet, "\n") {
				t.Error("snippet has no trailing newline")
			}
		})
	}
}

// TestHookSnippetSessionStartShellExecution: the session-start command runs
// through the shell with a hostile executable path, the same as the old Stop
// command: the arguments arrive as two words, and the path is not expanded.
func TestHookSnippetSessionStartShellExecution(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("/bin/sh not found")
	}
	for _, tc := range []struct {
		name, dir, file string
	}{
		{"space and quote", "sp ace", "it's anjir2"},
		{"shell metacharacters", "a$b`c\"d;e", "script"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && tc.name == "shell metacharacters" {
				t.Skip("Windows does not allow a quote in a folder name")
			}
			tmp := t.TempDir()
			dir := filepath.Join(tmp, tc.dir)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("mkdir %q: %v", dir, err)
			}
			script := filepath.Join(dir, tc.file)
			body := "#!/bin/sh\nprintf '%s\\n' \"$1\" \"$2\" > \"$OUT\"\n"
			if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
				t.Fatalf("write script: %v", err)
			}
			outFile := filepath.Join(tmp, "out")
			events := hookGroupsOf(t, HookSnippet(script))
			hook := events["SessionStart"][0]["hooks"].([]any)[0].(map[string]any)
			cmd := exec.Command("sh", "-c", hook["command"].(string)+" event session-start")
			cmd.Env = append(os.Environ(), "OUT="+outFile)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("sh -c failed: %v\n%s", err, out)
			}
			got, err := os.ReadFile(outFile)
			if err != nil {
				t.Fatalf("read output: %v", err)
			}
			if want := "event\nsession-start\n"; string(got) != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

// writeSettings writes a settings.json into home and returns home.
func writeSettings(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte(content), 0o644); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	return home
}

// TestHasSessionStartHook: the detector finds the session-start command in any
// group of hooks.SessionStart, and reports the other cases as the spec says.
func TestHasSessionStartHook(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		want           bool
	}{
		{"command present", `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"'/x/anjir2' event session-start"}]}]}}`, true},
		{"command in a later group", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"herdr x"}]},{"hooks":[{"type":"command","command":"'/x' event session-start"}]}]}}`, true},
		{"command absent", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"'/x' event manager-turn"}]}]}}`, false},
		{"other SessionStart hook only", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"herdr hook session-start"}]}],"Stop":[{"hooks":[{"type":"command","command":"'/x' event session-start"}]}]}}`, false},
		{"no hooks key", `{"model":"opus"}`, false},
		{"no SessionStart key", `{"hooks":{"Stop":[]}}`, false},
		{"empty SessionStart", `{"hooks":{"SessionStart":[]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasSessionStartHook(home)
			if err != nil || got != tc.want {
				t.Fatalf("HasSessionStartHook = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
}

// TestHasSessionStartHookMissingFileAndErrors: a missing settings file is false
// with no error; bad JSON, a wrong shape in hooks or hooks.SessionStart, and an
// empty home are errors.
func TestHasSessionStartHookMissingFileAndErrors(t *testing.T) {
	if got, err := HasSessionStartHook(t.TempDir()); got || err != nil {
		t.Errorf("missing file: got %v, %v; want false, nil", got, err)
	}
	for _, tc := range []struct {
		name, settings string
	}{
		{"bad JSON", `{"hooks":`},
		{"top level is an array", `[]`},
		{"hooks is an array", `{"hooks":[]}`},
		{"SessionStart is an object", `{"hooks":{"SessionStart":{"hooks":[]}}}`},
		{"group hooks is a string", `{"hooks":{"SessionStart":[{"hooks":"x"}]}}`},
		{"command is a number", `{"hooks":{"SessionStart":[{"hooks":[{"command":1}]}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasSessionStartHook(home)
			if err == nil || got {
				t.Fatalf("HasSessionStartHook = %v, %v; want false and an error", got, err)
			}
		})
	}
	if got, err := HasSessionStartHook(""); got || err == nil {
		t.Errorf("empty home: got %v, %v; want false and an error", got, err)
	}
}

// TestHasSessionStartHookCreatesNothing: the detector reads settings.json and
// writes nothing: the folder holds the same single file after the call, and a
// missing folder stays missing.
func TestHasSessionStartHookCreatesNothing(t *testing.T) {
	home := writeSettings(t, `{"hooks":{}}`)
	if _, err := HasSessionStartHook(home); err != nil {
		t.Fatalf("HasSessionStartHook: %v", err)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatalf("read home: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Errorf("home entries = %v, want only settings.json", entries)
	}

	missing := filepath.Join(t.TempDir(), "absent")
	if _, err := HasSessionStartHook(missing); err != nil {
		t.Fatalf("missing home: %v", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("missing home was created: %v", err)
	}
}

// TestHasSessionStartHookIgnoresMatcherAndType: the SessionStart detector keeps
// reading the command strings only, so a group whose matcher or type is not a
// string still counts when its command is this tool's.
func TestHasSessionStartHookIgnoresMatcherAndType(t *testing.T) {
	home := writeSettings(t, `{"hooks":{"SessionStart":[{"matcher":7,"hooks":[{"type":8,"command":"'/x/anjir2' event session-start"}]}]}}`)
	got, err := HasSessionStartHook(home)
	if err != nil || !got {
		t.Fatalf("HasSessionStartHook = %v, %v; want true, nil", got, err)
	}
}

// TestHasUserPromptHook: the detector finds the user-prompt command in any group
// of hooks.UserPromptSubmit. That event takes no matcher, so a matcher and a type
// that are not strings still count, and a command under another event does not.
func TestHasUserPromptHook(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		want           bool
	}{
		{"command present", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"'/x/anjir2' event user-prompt"}]}]}}`, true},
		{"command in a later group", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"herdr x"}]},{"hooks":[{"type":"command","command":"'/x' event user-prompt"}]}]}}`, true},
		{"command absent", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"'/x/anjir2' event session-start"}]}]}}`, false},
		{"command only under SessionStart", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"'/x/anjir2' event user-prompt"}]}]}}`, false},
		{"no hooks key", `{"model":"opus"}`, false},
		{"no UserPromptSubmit key", `{"hooks":{"Stop":[]}}`, false},
		{"empty UserPromptSubmit", `{"hooks":{"UserPromptSubmit":[]}}`, false},
		{"null UserPromptSubmit", `{"hooks":{"UserPromptSubmit":null}}`, false},
		{"numeric matcher and type", `{"hooks":{"UserPromptSubmit":[{"matcher":7,"hooks":[{"type":8,"command":"'/x/anjir2' event user-prompt"}]}]}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasUserPromptHook(home)
			if err != nil || got != tc.want {
				t.Fatalf("HasUserPromptHook = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
	if got, err := HasUserPromptHook(t.TempDir()); got || err != nil {
		t.Errorf("missing file: got %v, %v; want false, nil", got, err)
	}
	for _, tc := range []struct {
		name, settings string
	}{
		{"bad JSON", `{"hooks":`},
		{"top level is an array", `[]`},
		{"hooks is an array", `{"hooks":[]}`},
		{"UserPromptSubmit is an object", `{"hooks":{"UserPromptSubmit":{"hooks":[]}}}`},
		{"group hooks is a string", `{"hooks":{"UserPromptSubmit":[{"hooks":"x"}]}}`},
		{"command is a number", `{"hooks":{"UserPromptSubmit":[{"hooks":[{"command":1}]}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasUserPromptHook(home)
			if err == nil || got {
				t.Fatalf("HasUserPromptHook = %v, %v; want false and an error", got, err)
			}
		})
	}
	if got, err := HasUserPromptHook(""); got || err == nil {
		t.Errorf("empty home: got %v, %v; want false and an error", got, err)
	}
}

// TestHasPreToolUseGuard: the guard is found in a PreToolUse group that selects
// the question tool and runs this tool's pre-tool-use command, and nowhere else.
func TestHasPreToolUseGuard(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		want           bool
	}{
		{"command present", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
		{"old matcher", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"command in a later group", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":"command","command":"herdr x"}]},{"matcher":"Bash","hooks":[{"type":"command","command":"'/x' event pre-tool-use"}]}]}}`, false},
		{"empty matcher", `{"hooks":{"PreToolUse":[{"matcher":"","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
		{"star matcher", `{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
		{"no matcher", `{"hooks":{"PreToolUse":[{"hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
		{"command absent", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":"command","command":"'/x/anjir2' event session-start"}]}]}}`, false},
		{"other event only", `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}],"Stop":[{"hooks":[{"type":"command","command":"'/x' event pre-tool-use"}]}]}}`, false},
		{"no hooks key", `{"model":"opus"}`, false},
		{"no PreToolUse key", `{"hooks":{"Stop":[]}}`, false},
		{"empty PreToolUse", `{"hooks":{"PreToolUse":[]}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasPreToolUseGuard(home)
			if err != nil || got != tc.want {
				t.Fatalf("HasPreToolUseGuard = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
	if got, err := HasPreToolUseGuard(""); got || err == nil {
		t.Errorf("empty home: got %v, %v; want false and an error", got, err)
	}
}

// TestHasPreToolUseGuardIgnoresOtherMatcher: a guard that does not select the
// question tool is not this tool's guard, so the offer adds its own group. A
// matcher or a type that is not a string, null included, leaves the group out
// too, with no error, and the same group with type "command" counts.
func TestHasPreToolUseGuardIgnoresOtherMatcher(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		want           bool
	}{
		{"other tool matcher", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"regex matcher", `{"hooks":{"PreToolUse":[{"matcher":"Ask.*","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"numeric matcher", `{"hooks":{"PreToolUse":[{"matcher":7,"hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"null matcher", `{"hooks":{"PreToolUse":[{"matcher":null,"hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"null matcher, guard group too", `{"hooks":{"PreToolUse":[{"matcher":null,"hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]},{"matcher":"AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
		{"type is not command", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":"prompt","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"numeric type", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":7,"command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"null type", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":null,"command":"'/x/anjir2' event pre-tool-use"}]}]}}`, false},
		{"the same group as a command", `{"hooks":{"PreToolUse":[{"matcher":"AskUserQuestion|Edit|Write|MultiEdit|NotebookEdit","hooks":[{"type":"command","command":"'/x/anjir2' event pre-tool-use"}]}]}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			got, err := HasPreToolUseGuard(home)
			if err != nil || got != tc.want {
				t.Fatalf("HasPreToolUseGuard = %v, %v; want %v, nil", got, err, tc.want)
			}
		})
	}
}
