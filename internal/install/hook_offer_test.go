package install

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// hookProfile makes a temp home with a Claude profile folder and returns both.
func hookProfile(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	profile := filepath.Join(home, ".claude")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatalf("make profile: %v", err)
	}
	return home, profile
}

// offerHook runs the hook offer for a named claude step and returns its output.
func offerHook(t *testing.T, home, exe, answers string, terminal, dryRun bool) string {
	t.Helper()
	var out strings.Builder
	OfferSessionStartHook(Dirs{Home: home}, Options{Names: []string{"claude"}, DryRun: dryRun},
		exe, nil, bufio.NewReader(strings.NewReader(answers)), terminal, &out)
	return out.String()
}

// writeHookSettings writes a settings file with mode into the profile.
func writeHookSettings(t *testing.T, profile, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(profile, "settings.json")
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatalf("write settings: %v", err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatalf("chmod settings: %v", err)
	}
	return path
}

// decodeJSON decodes one JSON value for a comparison.
func decodeJSON(t *testing.T, data []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, data)
	}
	return v
}

// snippetGroups returns the groups of one event of a snippet as JSON values.
func snippetGroups(t *testing.T, exe, event string) []any {
	t.Helper()
	var parsed struct {
		Hooks map[string][]any `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(HookSnippet(exe)), &parsed); err != nil {
		t.Fatalf("snippet is not JSON: %v", err)
	}
	return parsed.Hooks[event]
}

// TestHookOfferYesMergesIntoSettings: y adds the group next to everything the
// file already holds, and every other key, event and group keeps its value.
func TestHookOfferYesMergesIntoSettings(t *testing.T) {
	home, profile := hookProfile(t)
	const before = `{
  "model": "x",
  "env": {"A": "1"},
  "hooks": {
    "Stop": [{"hooks": [{"type": "command", "command": "echo stop"}]}],
    "SessionStart": [{"hooks": [{"type": "command", "command": "a && b <x>"}]}]
  }
}
`
	path := writeHookSettings(t, profile, before, 0o644)
	const exe = "/opt/anjir2/bin/anjir2"
	out := offerHook(t, home, exe, "y\n", true, false)

	snippet := HookSnippet(exe)
	si, qi := strings.Index(out, snippet), strings.Index(out, "anjir2 can add these 3 hooks to Claude Code:")
	if si < 0 {
		t.Fatalf("output holds no snippet:\n%s", out)
	}
	if qi < 0 || si > qi {
		t.Errorf("the snippet does not come before the question:\n%s", out)
	}
	if want := "hook: claude: added to " + ShellPath(path) + "\n"; !strings.HasSuffix(out, want) {
		t.Errorf("output does not end with %q:\n%s", want, out)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if strings.Count(string(after), "a && b <x>") != 1 {
		t.Errorf("the other tool's command is not literal in the file:\n%s", after)
	}
	want := decodeJSON(t, []byte(before)).(map[string]any)
	got := decodeJSON(t, after).(map[string]any)
	if len(got) != len(want) {
		t.Errorf("top-level keys = %v, want %v", got, want)
	}
	for k, v := range want {
		if k != "hooks" && !reflect.DeepEqual(got[k], v) {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	wantHooks := want["hooks"].(map[string]any)
	gotHooks := got["hooks"].(map[string]any)
	// The three groups of this tool are added: one SessionStart group, the
	// PreToolUse guard and the UserPromptSubmit hook.
	if len(gotHooks) != len(wantHooks)+2 {
		t.Errorf("hook events = %v, want %v, PreToolUse and UserPromptSubmit", gotHooks, wantHooks)
	}
	for k, v := range wantHooks {
		if k != "SessionStart" && !reflect.DeepEqual(gotHooks[k], v) {
			t.Errorf("hooks.%s = %v, want %v", k, gotHooks[k], v)
		}
	}
	groups, ok := gotHooks["SessionStart"].([]any)
	if !ok || len(groups) != 2 {
		t.Fatalf("SessionStart = %v, want two groups", gotHooks["SessionStart"])
	}
	if other := wantHooks["SessionStart"].([]any); !reflect.DeepEqual(groups[0], other[0]) {
		t.Errorf("the other tool's group = %v, want %v", groups[0], other[0])
	}
	if ours := snippetGroups(t, exe, "SessionStart"); !reflect.DeepEqual(groups[1], ours[0]) {
		t.Errorf("our group = %v, want %v", groups[1], ours[0])
	}
	guard, ok := gotHooks["PreToolUse"].([]any)
	if !ok || len(guard) != 1 {
		t.Fatalf("PreToolUse = %v, want one group", gotHooks["PreToolUse"])
	}
	if ours := snippetGroups(t, exe, "PreToolUse"); !reflect.DeepEqual(guard[0], ours[0]) {
		t.Errorf("our guard = %v, want %v", guard[0], ours[0])
	}
	prompt, ok := gotHooks["UserPromptSubmit"].([]any)
	if !ok || len(prompt) != 1 {
		t.Fatalf("UserPromptSubmit = %v, want one group", gotHooks["UserPromptSubmit"])
	}
	if ours := snippetGroups(t, exe, "UserPromptSubmit"); !reflect.DeepEqual(prompt[0], ours[0]) {
		t.Errorf("our prompt hook = %v, want %v", prompt[0], ours[0])
	}
	if ok, err := HasSessionStartHook(profile); err != nil || !ok {
		t.Errorf("HasSessionStartHook = %v, %v; want true, nil", ok, err)
	}
	if ok, err := HasPreToolUseGuard(profile); err != nil || !ok {
		t.Errorf("HasPreToolUseGuard = %v, %v; want true, nil", ok, err)
	}
	if ok, err := HasUserPromptHook(profile); err != nil || !ok {
		t.Errorf("HasUserPromptHook = %v, %v; want true, nil", ok, err)
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatalf("stat settings: %v", err)
	} else if got := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
		t.Errorf("mode = %v, want 0644", got)
	}
	entries, err := os.ReadDir(profile)
	if err != nil {
		t.Fatalf("read profile: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Errorf("profile entries = %v, want only settings.json", entries)
	}
}

// TestHookOfferYesCreatesSettings: with no settings file, y writes the snippet
// alone, as a new file only this user can read.
func TestHookOfferYesCreatesSettings(t *testing.T) {
	home, profile := hookProfile(t)
	const exe = "/usr/local/bin/anjir2"
	out := offerHook(t, home, exe, "y\n", true, false)
	path := filepath.Join(profile, "settings.json")
	want := "hook: claude: added to " + ShellPath(path) + "\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("output does not end with %q:\n%s", want, out)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(got) != HookSnippet(exe) {
		t.Errorf("settings =\n%s\nwant the snippet\n%s", got, HookSnippet(exe))
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat settings: %v", err)
	}
	if mode := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o600) {
		t.Errorf("mode = %v, want 0600", mode)
	}
}

// TestHookOfferNeverWritesWithoutYes: only y at a terminal writes. Every other
// answer, no terminal and a dry run leave the file alone and print the group.
func TestHookOfferNeverWritesWithoutYes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		answers  string
		terminal bool
		dryRun   bool
		reason   string
		later    bool // the run did not ask, so the line names the terminal command
	}{
		{"n", "n\n", true, false, "answered no", false},
		{"empty line", "\n", true, false, "no answer", false},
		{"eof", "", true, false, "no answer", false},
		{"y without a newline", "y", true, false, "no answer", false},
		{"other text", "maybe\n", true, false, "answered no", false},
		{"not a terminal", "y\n", false, false, "not a terminal", true},
		{"dry-run", "y\n", true, true, "dry-run", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const exe, before = "/opt/anjir2", `{"model":"x"}` + "\n"
			for _, present := range []bool{true, false} {
				home, profile := hookProfile(t)
				path := filepath.Join(profile, "settings.json")
				if present {
					writeHookSettings(t, profile, before, 0o644)
				}
				out := offerHook(t, home, exe, tc.answers, tc.terminal, tc.dryRun)

				// Both groups are missing in a fresh profile, so the line
				// names the two of them at once.
				line := "hook: claude hooks: not added (" + tc.reason + "); add this to " + ShellPath(path) + " by hand:\n"
				if tc.later {
					line = "hook: claude hooks: not added (" + tc.reason + "); to add it run `anjir2 install claude` in a terminal, or add this to " + ShellPath(path) + " by hand:\n"
				}
				if !strings.Contains(out, line) {
					t.Errorf("present=%v: output lacks %q:\n%s", present, line, out)
				}
				snippet := HookSnippet(exe)
				if !strings.Contains(out, snippet) {
					t.Errorf("present=%v: output holds no snippet:\n%s", present, out)
				}
				if qi := strings.Index(out, "[y/N] "); qi >= 0 && strings.Index(out, snippet) > qi {
					t.Errorf("present=%v: the snippet does not come before the question:\n%s", present, out)
				}

				got, err := os.ReadFile(path)
				switch {
				case present && err != nil:
					t.Fatalf("read settings: %v", err)
				case present && string(got) != before:
					t.Errorf("settings = %q, want %q", got, before)
				case present:
					if fi, err := os.Stat(path); err != nil {
						t.Fatalf("stat settings: %v", err)
					} else if mode := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
						t.Errorf("mode = %v, want 0644", mode)
					}
				case !present && !os.IsNotExist(err):
					t.Errorf("settings exists after no answer: %v", err)
				}
			}
		})
	}
}

// hookSettingsWith returns a settings file that already holds our group of the
// given events.
func hookSettingsWith(events ...string) string {
	groups := map[string][]hookGroup{}
	for _, event := range events {
		switch event {
		case "SessionStart":
			groups[event] = []hookGroup{sessionStartGroup("/opt/anjir2")}
		case "PreToolUse":
			groups[event] = []hookGroup{preToolUseGroup("/opt/anjir2")}
		case "UserPromptSubmit":
			groups[event] = []hookGroup{userPromptGroup("/opt/anjir2")}
		}
	}
	return snippetJSON(groups)
}

// TestHookOfferBothPresentSkips: a settings file that already runs all three
// hooks is skipped with one line and no question, and it stays byte for byte.
func TestHookOfferBothPresentSkips(t *testing.T) {
	before := hookSettingsWith("SessionStart", "PreToolUse", "UserPromptSubmit")
	home, profile := hookProfile(t)
	path := writeHookSettings(t, profile, before, 0o644)
	out := offerHook(t, home, "/opt/anjir2", "y\n", true, false)
	if want := "hook: claude: already in " + ShellPath(path) + ": skipped\n"; out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
	if strings.Contains(out, "[y/N] ") {
		t.Errorf("both present still asked a question:\n%s", out)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(got) != before {
		t.Errorf("settings = %q, want %q", got, before)
	}
}

// TestHookOfferSessionStartPresentOffersGuard: a profile that already has the
// SessionStart and UserPromptSubmit hooks is offered only the PreToolUse guard,
// the yes adds only that group, and the other two stay the ones they had. A
// PreToolUse group whose matcher is null is no guard, so it does not skip the
// offer.
func TestHookOfferSessionStartPresentOffersGuard(t *testing.T) {
	before := hookSettingsWith("SessionStart", "UserPromptSubmit")
	before = strings.Replace(before, `"hooks": {`,
		`"hooks": {
    "PreToolUse": [
      {
        "matcher": null,
        "hooks": [
          {
            "type": "command",
            "command": "'/opt/anjir2' event pre-tool-use"
          }
        ]
      }
    ],`, 1)
	home, profile := hookProfile(t)
	path := writeHookSettings(t, profile, before, 0o644)
	out := offerHook(t, home, "/opt/anjir2", "y\n", true, false)

	if strings.Contains(out, "already in ") {
		t.Fatalf("a null matcher skipped the offer:\n%s", out)
	}
	snippet := missingSnippet("/opt/anjir2", true, false, true)
	if !strings.Contains(out, snippet) {
		t.Fatalf("output does not hold the guard-only snippet:\n%s", out)
	}
	for _, detail := range []string{"event session-start on clear", "event user-prompt before each message"} {
		if strings.Contains(out, detail) {
			t.Errorf("output names a group that is already there (%q):\n%s", detail, out)
		}
	}
	if want := "anjir2 can add this hook to Claude Code:\n\n  1. Manager guard\n"; !strings.Contains(out, want) {
		t.Errorf("output lacks the guard-only question %q:\n%s", want, out)
	}
	if !strings.Contains(out, "hook: claude PreToolUse: added to "+ShellPath(path)+"\n") {
		t.Errorf("output does not name the added guard:\n%s", out)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var got struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(after, &got); err != nil {
		t.Fatalf("settings is not JSON: %v\n%s", err, after)
	}
	if n := len(got.Hooks["SessionStart"]); n != 1 {
		t.Errorf("SessionStart groups = %d, want the 1 that was there", n)
	}
	if n := len(got.Hooks["UserPromptSubmit"]); n != 1 {
		t.Errorf("UserPromptSubmit groups = %d, want the 1 that was there", n)
	}
	// The null-matcher group stays, and this tool's guard is added beside it.
	if n := len(got.Hooks["PreToolUse"]); n != 2 {
		t.Errorf("PreToolUse groups = %d, want the old one and ours", n)
	}
	if ok, err := HasPreToolUseGuard(profile); err != nil || !ok {
		t.Errorf("HasPreToolUseGuard = %v, %v; want true, nil", ok, err)
	}
}

// TestHookOfferNoAddsNeither: with both groups missing, an answer of n writes
// neither of them and leaves the file exactly as it was.
func TestHookOfferNoAddsNeither(t *testing.T) {
	const before = `{"model":"x"}` + "\n"
	home, profile := hookProfile(t)
	path := writeHookSettings(t, profile, before, 0o644)
	out := offerHook(t, home, "/opt/anjir2", "n\n", true, false)
	if !strings.Contains(out, HookSnippet("/opt/anjir2")) {
		t.Fatalf("output does not hold both groups:\n%s", out)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(got) != before {
		t.Errorf("settings = %q, want %q", got, before)
	}
	if ok, err := HasPreToolUseGuard(profile); err != nil || ok {
		t.Errorf("HasPreToolUseGuard = %v, %v; want false, nil", ok, err)
	}
	if ok, err := HasUserPromptHook(profile); err != nil || ok {
		t.Errorf("HasUserPromptHook = %v, %v; want false, nil", ok, err)
	}
}

// TestHookOfferBadSettingsNoWrite: a file the hook detector or the merge
// cannot read names its error, prints the group for a hand edit and stays byte
// for byte, mode included. A top-level JSON null is one of these: it is not an
// object to merge into.
func TestHookOfferBadSettingsNoWrite(t *testing.T) {
	for _, tc := range []struct {
		name, content, want string
		plainPath           bool
	}{
		{"invalid JSON", `{"hooks":`, "unexpected end of JSON input", false},
		{"hooks is a string", `{"hooks":"x"}`, "cannot unmarshal", false},
		{"SessionStart is an object", `{"hooks":{"SessionStart":{}}}`, "cannot unmarshal", false},
		{"UserPromptSubmit is an object", `{"hooks":{"UserPromptSubmit":{}}}`, "cannot unmarshal", false},
		{"top level is null", "null\n", "the top level is not a JSON object", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const exe = "/opt/anjir2"
			home, profile := hookProfile(t)
			path := writeHookSettings(t, profile, tc.content, 0o644)
			out := offerHook(t, home, exe, "y\n", true, false)
			shown := ShellPath(path)
			if tc.plainPath {
				shown = path
			}
			if !strings.Contains(out, "hook: claude hooks: not added ("+shown+": ") {
				t.Errorf("output does not name the file and its error:\n%s", out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("output does not name %q:\n%s", tc.want, out)
			}
			if !strings.Contains(out, HookSnippet(exe)) {
				t.Errorf("output holds no snippet:\n%s", out)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read settings: %v", err)
			}
			if string(got) != tc.content {
				t.Errorf("settings = %q, want %q", got, tc.content)
			}
			if fi, err := os.Stat(path); err != nil {
				t.Fatalf("stat settings: %v", err)
			} else if mode := fi.Mode().Perm(); !testenv.HasPerm(fi, 0o644) {
				t.Errorf("mode = %v, want 0644", mode)
			}
		})
	}
}

// TestHookOfferFollowsSymlink: a settings.json that is a symlink keeps being
// one, and the file it points to takes the hook.
func TestHookOfferFollowsSymlink(t *testing.T) {
	const exe, before = "/opt/anjir2", `{"model":"x"}` + "\n"
	real := writeHookSettings(t, t.TempDir(), before, 0o644)
	home, profile := hookProfile(t)
	link := filepath.Join(profile, "settings.json")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	out := offerHook(t, home, exe, "y\n", true, false)
	if want := "hook: claude: added to " + ShellPath(link) + "\n"; !strings.HasSuffix(out, want) {
		t.Errorf("output does not end with %q:\n%s", want, out)
	}
	if fi, err := os.Lstat(link); err != nil {
		t.Fatalf("stat link: %v", err)
	} else if fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the settings symlink was replaced by a file")
	}
	got, err := os.ReadFile(real)
	if err != nil {
		t.Fatalf("read the link target: %v", err)
	}
	var parsed struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(got, &parsed); err != nil || parsed.Model != "x" {
		t.Errorf("the existing key is lost: %q, %v", got, err)
	}
	if ok, err := HasSessionStartHook(profile); err != nil || !ok {
		t.Errorf("HasSessionStartHook = %v, %v; want true, nil", ok, err)
	}
}

// TestHookOfferDetailLine: the line that says which command the hook runs
// comes after the snippet and before the question. A dry run and a run
// without a terminal print the snippet alone, as they did before.
func TestHookOfferDetailLine(t *testing.T) {
	const exe = "/opt/anjir2/bin/anjir2"
	details := []string{
		"hook: claude SessionStart: it runs " + ShellPath(exe) + " event session-start on clear, compact, startup and resume\n",
		"hook: claude PreToolUse: it runs " + ShellPath(exe) + " event pre-tool-use before a pick-list question tool call and before each Edit, Write, MultiEdit or NotebookEdit call; an older anjir2 group with the matcher AskUserQuestion is widened in place\n",
		"hook: claude UserPromptSubmit: it runs " + ShellPath(exe) + " event user-prompt before each message you send\n",
	}

	home, _ := hookProfile(t)
	out := offerHook(t, home, exe, "n\n", true, false)
	si, qi := strings.Index(out, HookSnippet(exe)), strings.Index(out, "[y/N] ")
	for _, detail := range details {
		di := strings.Index(out, detail)
		if di < 0 {
			t.Fatalf("output lacks the detail line %q:\n%s", detail, out)
		}
		if si < 0 || si > di {
			t.Errorf("the detail line %q does not come after the snippet:\n%s", detail, out)
		}
		if qi < 0 || di > qi {
			t.Errorf("the detail line %q does not come before the question:\n%s", detail, out)
		}
		if n := strings.Count(out, detail); n != 1 {
			t.Errorf("the detail line %q is printed %d times:\n%s", detail, n, out)
		}
	}

	for _, tc := range []struct {
		name     string
		terminal bool
		dryRun   bool
	}{
		{"dry-run", true, true},
		{"not a terminal", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, _ := hookProfile(t)
			out := offerHook(t, home, exe, "y\n", tc.terminal, tc.dryRun)
			if !strings.Contains(out, HookSnippet(exe)) {
				t.Errorf("output holds no snippet:\n%s", out)
			}
			for _, detail := range details {
				if strings.Contains(out, detail) {
					t.Errorf("a run that does not ask printed the detail line %q:\n%s", detail, out)
				}
			}
			if strings.Contains(out, "[y/N] ") {
				t.Errorf("a run that does not ask printed a question:\n%s", out)
			}
		})
	}
}

// TestHookOfferUpgradeAddsOnlyUserPrompt: a profile that already runs the
// SessionStart and PreToolUse hooks of this tool, as an earlier install wrote
// them, is offered the UserPromptSubmit hook alone. The yes adds that one group,
// and a second run finds all three and skips.
func TestHookOfferUpgradeAddsOnlyUserPrompt(t *testing.T) {
	const exe = "/opt/anjir2"
	before := hookSettingsWith("SessionStart", "PreToolUse")
	home, profile := hookProfile(t)
	path := writeHookSettings(t, profile, before, 0o644)
	out := offerHook(t, home, exe, "y\n", true, false)

	if snippet := missingSnippet(exe, true, true, false); !strings.Contains(out, snippet) {
		t.Fatalf("output does not hold the UserPromptSubmit-only snippet:\n%s", out)
	}
	if strings.Contains(out, "event session-start on clear") || strings.Contains(out, "event pre-tool-use before") {
		t.Errorf("output names a group that is already there:\n%s", out)
	}
	detail := "hook: claude UserPromptSubmit: it runs " + ShellPath(exe) + " event user-prompt before each message you send\n"
	if !strings.Contains(out, detail) {
		t.Errorf("output lacks the detail line %q:\n%s", detail, out)
	}
	if want := "anjir2 can add this hook to Claude Code:\n\n  1. Language reminder\n"; !strings.Contains(out, want) {
		t.Errorf("output lacks the UserPromptSubmit-only question %q:\n%s", want, out)
	}
	if want := "hook: claude UserPromptSubmit: added to " + ShellPath(path) + "\n"; !strings.HasSuffix(out, want) {
		t.Errorf("output does not end with %q:\n%s", want, out)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var got struct {
		Hooks map[string][]json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(after, &got); err != nil {
		t.Fatalf("settings is not JSON: %v\n%s", err, after)
	}
	for _, event := range []string{"SessionStart", "PreToolUse", "UserPromptSubmit"} {
		if n := len(got.Hooks[event]); n != 1 {
			t.Errorf("%s groups = %d, want 1", event, n)
		}
	}
	if ok, err := HasUserPromptHook(profile); err != nil || !ok {
		t.Errorf("HasUserPromptHook = %v, %v; want true, nil", ok, err)
	}

	// A second run finds all three and writes nothing.
	out = offerHook(t, home, exe, "y\n", true, false)
	if want := "hook: claude: already in " + ShellPath(path) + ": skipped\n"; out != want {
		t.Errorf("second run output = %q, want %q", out, want)
	}
	again, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings after the second run: %v", err)
	}
	if !bytes.Equal(again, after) {
		t.Errorf("the second run changed the settings:\n%s\nwant:\n%s", again, after)
	}
}

// TestHookQuestionComposesMissingParts: the question lists the missing hooks
// only, numbered in the order session restore, plain-text questions, language
// reminder, each with its Yes and No line, and says "this hook" and "it" for
// one and "these N hooks" and "them" for more.
func TestHookQuestionComposesMissingParts(t *testing.T) {
	const (
		restore  = "     Yes: the manager and architect sessions get their handoff, decisions and open tickets back at each start, /clear and compact.\n     No:  after a /clear they start without them.\n"
		plain    = "     Yes: while a task runs, the manager records its question as an open decision, which notifies you and shows on the board; when nothing runs, it may show a pick-list menu. The manager's Edit and Write calls into this repository or its worktrees are refused, so code changes go through anjir2 run.\n     No:  the manager may show pick-list menus while work runs, and they hold its turn; it can also edit code by hand.\n"
		language = "     Yes: at every message you send, the manager and architect are reminded which language to write in.\n     No:  a long session may slip into another language.\n"
		them     = "\nTo add them later: anjir2 install claude\nAdd these hooks? [y/N] "
		it       = "\nTo add it later: anjir2 install claude\nAdd this hook? [y/N] "
	)
	for _, tc := range []struct {
		name       string
		ss, pg, up bool
		want       string
	}{
		{"all three", false, false, false, "anjir2 can add these 3 hooks to Claude Code:\n\n  1. Session restore\n" + restore + "  2. Manager guard\n" + plain + "  3. Language reminder\n" + language + them},
		{"SessionStart and PreToolUse", false, false, true, "anjir2 can add these 2 hooks to Claude Code:\n\n  1. Session restore\n" + restore + "  2. Manager guard\n" + plain + them},
		{"SessionStart only", false, true, true, "anjir2 can add this hook to Claude Code:\n\n  1. Session restore\n" + restore + it},
		{"PreToolUse only", true, false, true, "anjir2 can add this hook to Claude Code:\n\n  1. Manager guard\n" + plain + it},
		{"UserPromptSubmit only", true, true, false, "anjir2 can add this hook to Claude Code:\n\n  1. Language reminder\n" + language + it},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := hookQuestion(tc.ss, tc.pg, tc.up); got != tc.want {
				t.Errorf("hookQuestion(%v, %v, %v) = %q, want %q", tc.ss, tc.pg, tc.up, got, tc.want)
			}
		})
	}
}
