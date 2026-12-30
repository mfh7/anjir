package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestCmdSetModelWarning: set stores a seat model the seat's harness does not
// list, exits 0 and prints the one warning on stderr; a listed name prints
// nothing. setRun stands in for the harness, so no process starts.
func TestCmdSetModelWarning(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	testenv.Home(t, t.TempDir())
	t.Chdir(repo)
	old := setRun
	t.Cleanup(func() { setRun = old })
	setRun = func(context.Context, string, ...string) (string, error) {
		return "provider model context\nopenai gpt-6.2-sol 272K\n", nil
	}
	for _, tc := range []struct{ key, value, stderr string }{
		{"seat.code-reviewer.harness", "pi", ""},
		{"seat.code-reviewer.model", "openai/gpt-6.2-soll",
			"anjir2: openai/gpt-6.2-soll is not in pi's model list; stored as typed (closest: openai/gpt-6.2-sol)\n"},
		{"seat.code-reviewer.model", "openai/gpt-6.2-sol", ""},
	} {
		code, out, errOut := executeBoth(t, "set", tc.key, tc.value)
		if code != 0 || out != "" || errOut != tc.stderr {
			t.Errorf("set %s %s = %d, stdout %q, stderr %q; want 0, \"\", %q", tc.key, tc.value, code, out, errOut, tc.stderr)
		}
		// The value is stored as typed, the warned one included.
		if code, out, _ := executeBoth(t, "get", tc.key); code != 0 || out != tc.value+"\n" {
			t.Errorf("get %s = %d %q, want 0 and %q", tc.key, code, out, tc.value)
		}
	}
}
