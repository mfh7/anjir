package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestInitWithTestCmd: a chosen test command is written in place of the
// detected one, trimmed; a blank one leaves detection as Init does; an
// existing project.toml is kept, and a command chosen for a new file fails on
// it.
func TestInitWithTestCmd(t *testing.T) {
	for _, tc := range []struct{ name, chosen, want string }{
		{"chosen", "  make check ", "make check"},
		{"blank", " ", "go test ./..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := config.InitWith(dir, tc.chosen, nil)
			if err != nil {
				t.Fatal(err)
			}
			if p.TestCmd != tc.want {
				t.Errorf("TestCmd = %q, want %q", p.TestCmd, tc.want)
			}
			got, err := os.ReadFile(filepath.Join(dir, config.StateDir, "project.toml"))
			if err != nil || string(got) != "test_cmd = \""+tc.want+"\"\nworktrees_dir = \"\"\nbase_branch = \"\"\n" {
				t.Errorf("project.toml = %q, %v", got, err)
			}
		})
	}
	dir := t.TempDir()
	path := filepath.Join(dir, config.StateDir, "project.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const body = "test_cmd = \"pytest\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if p, err := config.InitWith(dir, " ", nil); err != nil || p.TestCmd != "pytest" {
		t.Errorf("InitWith(blank) on an existing file = %q, %v; want pytest", p.TestCmd, err)
	}
	want := path + " was written while init was asking, perhaps by another anjir2 init; it is kept and this run wrote nothing"
	if _, err := config.InitWith(dir, "make check", nil); err == nil || err.Error() != want {
		t.Errorf("InitWith(chosen) on an existing file: err = %v, want %q", err, want)
	}
	if got, _ := os.ReadFile(path); string(got) != body {
		t.Errorf("existing project.toml = %q, want it kept", got)
	}
}
