package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeRequiredProject writes a project.toml with the given [required_tests]
// body, or without the section when body is empty.
func writeRequiredProject(t *testing.T, body string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"true\"\n"
	if body != "" {
		content += "\n[required_tests]\n" + body
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestLoadRequiredTests: the section parses into Project.RequiredTests, and a
// file without it leaves the check off.
func TestLoadRequiredTests(t *testing.T) {
	repo := writeRequiredProject(t, "cmd = \"go test -run '^({names})$'\"\npass = \"--- PASS: {name} \"\n")
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.RequiredTests.Cmd != "go test -run '^({names})$'" || p.RequiredTests.Pass != "--- PASS: {name} " {
		t.Fatalf("RequiredTests = %+v", p.RequiredTests)
	}

	off := writeRequiredProject(t, "")
	p, err = config.Load(off)
	if err != nil {
		t.Fatalf("Load without the section: %v", err)
	}
	if p.RequiredTests != (config.RequiredTests{}) {
		t.Fatalf("RequiredTests without the section = %+v, want zero", p.RequiredTests)
	}
}

// TestLoadRequiredTestsErrors: a present section needs both keys and both
// placeholders, and the error names the key.
func TestLoadRequiredTestsErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"missing cmd", "pass = \"--- PASS: {name} \"\n", "required_tests.cmd"},
		{"missing pass", "cmd = \"go test -run '^({names})$'\"\n", "required_tests.pass"},
		{"cmd without names", "cmd = \"go test ./...\"\npass = \"--- PASS: {name} \"\n", "required_tests.cmd"},
		{"pass without name", "cmd = \"go test -run '^({names})$'\"\npass = \"--- PASS: \"\n", "required_tests.pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := writeRequiredProject(t, tc.body)
			_, err := config.Load(repo)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load error = %v, want one naming %s", err, tc.want)
			}
		})
	}
}
