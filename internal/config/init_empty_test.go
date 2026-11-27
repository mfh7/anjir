package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestInitEmptyAnswer: an empty or whitespace-only answer to the test command
// question writes no config, so the next init asks again; an answer with
// spaces around it is stored trimmed and loads.
func TestInitEmptyAnswer(t *testing.T) {
	for _, answer := range []string{"", "   ", " \t\n"} {
		t.Run("blank "+strings.ReplaceAll(answer, "\n", `\n`), func(t *testing.T) {
			dir := t.TempDir()
			_, err := config.Init(dir, func(string) (string, error) { return answer, nil })
			if err == nil || err.Error() != "no test command given; nothing written: run anjir2 init again and enter the command that runs this repository's tests" {
				t.Fatalf("Init error = %v, want the no test command error", err)
			}
			if _, err := os.Stat(filepath.Join(dir, ".anjir2", "project.toml")); !os.IsNotExist(err) {
				t.Fatalf("project.toml stat error = %v, want not exist", err)
			}
			asked := false
			if _, err := config.Init(dir, func(string) (string, error) { asked = true; return "make test", nil }); err != nil {
				t.Fatalf("second Init: %v", err)
			}
			if !asked {
				t.Error("second Init did not ask for the test command")
			}
		})
	}
	t.Run("trimmed", func(t *testing.T) {
		dir := t.TempDir()
		p, err := config.Init(dir, func(string) (string, error) { return "  make test \n", nil })
		if err != nil {
			t.Fatalf("Init: %v", err)
		}
		if p.TestCmd != "make test" {
			t.Errorf("TestCmd = %q, want %q", p.TestCmd, "make test")
		}
		l, err := config.Load(dir)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if l.TestCmd != "make test" {
			t.Errorf("loaded TestCmd = %q, want %q", l.TestCmd, "make test")
		}
	})
}

// TestLoadBlankTestCmd: a config whose test_cmd is empty or only spaces is
// refused with the file's path, so a repository that an older init left with
// an empty test command shows where to set it.
func TestLoadBlankTestCmd(t *testing.T) {
	for _, value := range []string{`""`, `"  "`} {
		t.Run(value, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, ".anjir2", "project.toml")
			if err := os.WriteFile(path, []byte("test_cmd = "+value+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := config.Load(dir)
			want := "test_cmd is required and cannot be empty: set test_cmd in " + path
			if err == nil || err.Error() != want {
				t.Errorf("Load error = %v, want %q", err, want)
			}
		})
	}
}
