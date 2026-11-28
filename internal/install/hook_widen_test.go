package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// guardGroups reads the PreToolUse groups of the settings file at path.
func guardGroups(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	var doc struct {
		Model string                      `json:"model"`
		Hooks map[string][]map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("settings are not JSON: %v\n%s", err, data)
	}
	if doc.Model != "opus" {
		t.Errorf("model = %q, want the user's key kept", doc.Model)
	}
	return doc.Hooks["PreToolUse"]
}

// TestMergeHooksWidensOldGuard: a settings file with the old guard group
// (matcher AskUserQuestion, this tool's pre-tool-use command) gets that group's
// matcher widened in place: still one anjir2 group, its command and timeout
// kept, the other group untouched, and the detector then finds the guard.
func TestMergeHooksWidensOldGuard(t *testing.T) {
	home := writeSettings(t, `{"model":"opus","hooks":{"PreToolUse":[`+
		`{"matcher":"Bash","hooks":[{"type":"command","command":"lint"}]},`+
		`{"matcher":"AskUserQuestion","hooks":[{"type":"command","command":"'/old/anjir2' event pre-tool-use","timeout":9}]}]}}`)
	path := filepath.Join(home, "settings.json")
	if err := mergeHooks(path, "/new/anjir2", true, false, true); err != nil {
		t.Fatalf("mergeHooks: %v", err)
	}
	groups := guardGroups(t, path)
	if len(groups) != 2 {
		t.Fatalf("PreToolUse groups = %v, want the two groups, none added", groups)
	}
	if groups[0]["matcher"] != "Bash" {
		t.Errorf("first group = %v, want the Bash group unchanged", groups[0])
	}
	if groups[1]["matcher"] != preToolUseMatcher {
		t.Errorf("guard matcher = %v, want %q", groups[1]["matcher"], preToolUseMatcher)
	}
	hooks, _ := groups[1]["hooks"].([]any)
	hook, _ := hooks[0].(map[string]any)
	if len(hooks) != 1 || hook["command"] != "'/old/anjir2' event pre-tool-use" || hook["timeout"] != float64(9) {
		t.Errorf("guard hooks = %v, want the old command and timeout kept", hooks)
	}
	if got, err := HasPreToolUseGuard(home); err != nil || !got {
		t.Errorf("HasPreToolUseGuard after the widen = %v, %v; want true", got, err)
	}
}

// TestMergeHooksAddsNewGuard: with no old guard group (none, or an old matcher
// whose command is another tool's), the guard group is appended with the new
// matcher.
func TestMergeHooksAddsNewGuard(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		want           int
	}{
		{"no PreToolUse", `{"model":"opus"}`, 1},
		{"old matcher, other command", `{"model":"opus","hooks":{"PreToolUse":[{"matcher":"AskUserQuestion","hooks":[{"type":"command","command":"herdr x"}]}]}}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := writeSettings(t, tc.settings)
			path := filepath.Join(home, "settings.json")
			if err := mergeHooks(path, "/new/anjir2", true, false, true); err != nil {
				t.Fatalf("mergeHooks: %v", err)
			}
			groups := guardGroups(t, path)
			if len(groups) != tc.want {
				t.Fatalf("PreToolUse groups = %v, want %d", groups, tc.want)
			}
			last := groups[len(groups)-1]
			if last["matcher"] != preToolUseMatcher {
				t.Errorf("added matcher = %v, want %q", last["matcher"], preToolUseMatcher)
			}
			if tc.want == 2 && groups[0]["matcher"] != "AskUserQuestion" {
				t.Errorf("other tool's group = %v, want it unchanged", groups[0])
			}
		})
	}
}
