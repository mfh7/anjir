package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeProjectFile writes .anjir2/project.toml under a fresh repository.
func writeProjectFile(t *testing.T, body string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

// TestLoadProjectRules: the [rules.<id>] tables parse their seats, words and
// translation, and a project without a rules table has none.
func TestLoadProjectRules(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := writeProjectFile(t, `test_cmd = "true"

[rules.repo-rule]
seats = "code-writer,code-reviewer"
words = "repo words"
translation = "repo translation"
`)
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := p.Rules["repo-rule"]
	if !ok {
		t.Fatalf("rules = %v, want repo-rule", p.Rules)
	}
	if got.Seats != "code-writer,code-reviewer" || got.Words != "repo words" || got.Translation != "repo translation" {
		t.Fatalf("repo-rule = %+v, want the parsed seats, words and translation", got)
	}

	empty := writeProjectFile(t, `test_cmd = "true"`+"\n")
	p, err = config.Load(empty)
	if err != nil {
		t.Fatalf("Load without rules: %v", err)
	}
	if len(p.Rules) != 0 {
		t.Fatalf("rules = %v, want none", p.Rules)
	}
}
