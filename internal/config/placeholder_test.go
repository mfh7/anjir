package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestHasPlaceholder: a <NAME> slot is a placeholder even where a shell would
// read a redirection written without spaces (<in>out); spaced redirections are
// not.
func TestHasPlaceholder(t *testing.T) {
	for cmd, want := range map[string]bool{
		"<OBJ>": true,
		"abapreach deploy <OBJ> --simulate --conn <SID>_<client>": true,
		"make <_target>":     true,
		"go test ./...":      false,
		"cmd < in.txt":       false,
		"cmd <./x":           false,
		"cmd <1x>":           false,
		"cmd <>":             false,
		"cmd <a b>":          false,
		"cmd 2>err <in >out": false,
		"cmd <in>out":        true,
	} {
		if got := config.HasPlaceholder(cmd); got != want {
			t.Errorf("HasPlaceholder(%q) = %v, want %v", cmd, got, want)
		}
	}
}

// TestInitWithPlaceholder: a template is never written; init asks, naming the
// template first, and asks again for an answer that still holds a placeholder.
func TestInitWithPlaceholder(t *testing.T) {
	const ask = "Enter test command (e.g., 'go test ./...', 'npm test', 'pytest'): "
	const template = "Template: make <TARGET>; replace its <...> placeholders. " + ask
	const again = "Replace the <...> placeholders. " + ask
	const blank = "A test command is needed. " + ask
	const none = "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests"
	for _, tc := range []struct {
		name, chosen       string
		answers, wantAsked []string
		want, wantErr      string
	}{
		{"template, then filled", "make <TARGET>", []string{"make <TARGET>", "make check"}, []string{template, again}, "make check", ""},
		{"template, blank, filled", "make <TARGET>", []string{" ", "make all"}, []string{template, blank}, "make all", ""},
		{"three templates", "make <TARGET>", []string{"make <A>", "x <B>", "<C>"}, []string{template, again, again}, "", none},
		{"typed template", "", []string{"pytest <PATH>", "pytest"}, []string{ask, again}, "pytest", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var asked []string
			p, err := config.InitWith(dir, tc.chosen, func(prompt string) (string, error) {
				asked = append(asked, prompt)
				if len(asked) > len(tc.answers) {
					return "", errors.New("asked too often")
				}
				return tc.answers[len(asked)-1], nil
			})
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != tc.wantErr || p.TestCmd != tc.want {
				t.Errorf("InitWith = %q, %q; want %q, %q", p.TestCmd, gotErr, tc.want, tc.wantErr)
			}
			if len(asked) != len(tc.wantAsked) {
				t.Fatalf("asked %q, want %q", asked, tc.wantAsked)
			}
			for i := range asked {
				if asked[i] != tc.wantAsked[i] {
					t.Errorf("prompt %d = %q, want %q", i, asked[i], tc.wantAsked[i])
				}
			}
			got, err := os.ReadFile(filepath.Join(dir, config.StateDir, "project.toml"))
			if tc.want == "" {
				if !errors.Is(err, os.ErrNotExist) {
					t.Errorf("project.toml = %q, %v; want none", got, err)
				}
				return
			}
			if err != nil || string(got) != "test_cmd = \""+tc.want+"\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n" {
				t.Errorf("project.toml = %q, %v", got, err)
			}
		})
	}
	dir := t.TempDir()
	if _, err := config.InitWith(dir, "make <TARGET>", nil); err == nil || err.Error() != "no test command detected and no ask function provided" {
		t.Errorf("InitWith(template, nil ask) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, config.StateDir, "project.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("project.toml written without an ask: %v", err)
	}
}
