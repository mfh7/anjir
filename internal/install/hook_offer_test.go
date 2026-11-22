package install

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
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

// snippetGroups returns the SessionStart groups of a snippet as JSON values.
func snippetGroups(t *testing.T, exe string) []any {
	t.Helper()
	var parsed struct {
		Hooks struct {
			SessionStart []any `json:"SessionStart"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(HookSnippet(exe)), &parsed); err != nil {
		t.Fatalf("snippet is not JSON: %v", err)
	}
	return parsed.Hooks.SessionStart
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
	si, qi := strings.Index(out, snippet), strings.Index(out, "Let anjir2 give its manager and architect sessions")
	if si < 0 {
		t.Fatalf("output holds no snippet:\n%s", out)
	}
	if qi < 0 || si > qi {
		t.Errorf("the snippet does not come before the question:\n%s", out)
	}
	if want := "hook: claude SessionStart: added to " + ShellPath(path) + "\n"; !strings.HasSuffix(out, want) {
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
	if len(gotHooks) != len(wantHooks) {
		t.Errorf("hook events = %v, want %v", gotHooks, wantHooks)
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
	if ours := snippetGroups(t, exe); !reflect.DeepEqual(groups[1], ours[0]) {
		t.Errorf("our group = %v, want %v", groups[1], ours[0])
	}
	if ok, err := HasSessionStartHook(profile); err != nil || !ok {
		t.Errorf("HasSessionStartHook = %v, %v; want true, nil", ok, err)
	}
	if fi, err := os.Stat(path); err != nil {
		t.Fatalf("stat settings: %v", err)
	} else if got := fi.Mode().Perm(); got != 0o644 {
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
	want := "hook: claude SessionStart: added to " + ShellPath(path) + "\n"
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
	if mode := fi.Mode().Perm(); mode != 0o600 {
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

				line := "hook: claude SessionStart: not added (" + tc.reason + "); add this to " + ShellPath(path) + " by hand:\n"
				if tc.later {
					line = "hook: claude SessionStart: not added (" + tc.reason + "); to add it run `anjir2 install claude` in a terminal, or add this to " + ShellPath(path) + " by hand:\n"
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
					} else if mode := fi.Mode().Perm(); mode != 0o644 {
						t.Errorf("mode = %v, want 0644", mode)
					}
				case !present && !os.IsNotExist(err):
					t.Errorf("settings exists after no answer: %v", err)
				}
			}
		})
	}
}

// TestHookOfferAlreadyPresentSkips: a settings file that already runs the
// session-start command is skipped without a question and left alone.
func TestHookOfferAlreadyPresentSkips(t *testing.T) {
	const before = `{"hooks":{"SessionStart":[{"matcher":"startup","hooks":[{"type":"command","command":"'/opt/anjir2' event session-start"}]}]}}` + "\n"
	home, profile := hookProfile(t)
	path := writeHookSettings(t, profile, before, 0o644)
	out := offerHook(t, home, "/opt/anjir2", "y\n", true, false)
	if want := "hook: claude SessionStart: already in " + ShellPath(path) + ": skipped\n"; out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	if string(got) != before {
		t.Errorf("settings = %q, want %q", got, before)
	}
}

// TestHookOfferBadSettingsNoWrite: a file the hook detector or the merge
// cannot read names its error, prints the group for a hand edit and stays byte
// for byte, mode included. A top-level JSON null is one of these: it is not an
// object to merge into.
func TestHookOfferBadSettingsNoWrite(t *testing.T) {
	for _, tc := range []struct{ name, content, want string }{
		{"invalid JSON", `{"hooks":`, "unexpected end of JSON input"},
		{"hooks is a string", `{"hooks":"x"}`, "cannot unmarshal"},
		{"SessionStart is an object", `{"hooks":{"SessionStart":{}}}`, "cannot unmarshal"},
		{"top level is null", "null\n", "the top level is not a JSON object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const exe = "/opt/anjir2"
			home, profile := hookProfile(t)
			path := writeHookSettings(t, profile, tc.content, 0o644)
			out := offerHook(t, home, exe, "y\n", true, false)
			if !strings.Contains(out, "hook: claude SessionStart: not added ("+ShellPath(path)+": ") {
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
			} else if mode := fi.Mode().Perm(); mode != 0o644 {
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
	if want := "hook: claude SessionStart: added to " + ShellPath(link) + "\n"; !strings.HasSuffix(out, want) {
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
	detail := "hook: claude SessionStart: it runs " + ShellPath(exe) + " event session-start on clear, compact, startup and resume\n"

	home, _ := hookProfile(t)
	out := offerHook(t, home, exe, "n\n", true, false)
	si, di, qi := strings.Index(out, HookSnippet(exe)), strings.Index(out, detail), strings.Index(out, "[y/N] ")
	if di < 0 {
		t.Fatalf("output lacks the detail line %q:\n%s", detail, out)
	}
	if si < 0 || si > di {
		t.Errorf("the detail line does not come after the snippet:\n%s", out)
	}
	if qi < 0 || di > qi {
		t.Errorf("the detail line does not come before the question:\n%s", out)
	}
	if n := strings.Count(out, detail); n != 1 {
		t.Errorf("the detail line is printed %d times:\n%s", n, out)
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
			if strings.Contains(out, detail) || strings.Contains(out, "[y/N] ") {
				t.Errorf("a run that does not ask printed the detail line or a question:\n%s", out)
			}
		})
	}
}
