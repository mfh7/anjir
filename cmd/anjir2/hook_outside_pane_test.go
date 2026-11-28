package main

import (
	"strings"
	"testing"
)

// TestHookOutsidePane: event pre-tool-use and event user-prompt outside a herdr
// pane return before the layout check and before the App: in a repository that
// still uses the old folder they exit 0 and print nothing, where the layout
// check would refuse with exit 1. In a herdr pane, and for every other event
// subcommand, the layout check still refuses.
func TestHookOutsidePane(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pane   string
		args   []string
		refuse bool
	}{
		{"pre-tool-use outside a pane", "", []string{"event", "pre-tool-use"}, false},
		{"user-prompt outside a pane", "", []string{"event", "user-prompt"}, false},
		{"pre-tool-use in a pane", "w1:pSEAT", []string{"event", "pre-tool-use"}, true},
		{"user-prompt in a pane", "w1:pSEAT", []string{"event", "user-prompt"}, true},
		{"session-start outside a pane", "", []string{"event", "session-start"}, true},
		{"manager-turn outside a pane", "", []string{"event", "manager-turn"}, true},
		{"event alone outside a pane", "", []string{"event"}, true},
		{"extra argument outside a pane", "", []string{"event", "pre-tool-use", "x"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HERDR_PANE_ID", tc.pane)
			oldLayoutRepo(t, "test_cmd = \"true\"\n")
			fake := &fakeEventApp{preOut: "deny\n", upOut: "line\n"}
			useFakeEventApp(t, fake)

			var code int
			stdout, stderr := capture(t, func() { code = execute(tc.args) })
			if tc.refuse {
				if code != 1 || !strings.HasPrefix(stderr, oldLayoutPrefix) {
					t.Errorf("code %d, stderr %q: want the old-layout refusal", code, stderr)
				}
			} else if code != 0 || stdout != "" || stderr != "" {
				t.Errorf("code %d, stdout %q, stderr %q: want 0 and nothing", code, stdout, stderr)
			}
			if calls := fake.preTool + fake.userPrompt + fake.sessions + fake.calls; calls != 0 {
				t.Errorf("App called %d times, want 0", calls)
			}
		})
	}
}
