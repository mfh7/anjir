package assets

import (
	"strings"
	"testing"
)

func TestModelsParse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	w, err := ModelWindows()
	if err != nil {
		t.Fatalf("ModelWindows: %v", err)
	}
	want := map[string]int{
		"claude-opus-5-5": 1000000, "claude-sonnet-5-5": 1000000, "claude-haiku-5-5": 1000000,
		"claude-fable-5-2": 1000000, "claude-opus-5": 1000000, "claude-sonnet-5": 1000000,
		"claude-haiku-4-5": 200000,
	}
	if len(w) != len(want) {
		t.Fatalf("got %d models, want %d: %v", len(w), len(want), w)
	}
	for id, n := range want {
		if w[id] != n {
			t.Errorf("window of %s = %d, want %d", id, w[id], n)
		}
	}
	w["claude-opus-5-5"] = 1
	again, _ := ModelWindows()
	if again["claude-opus-5-5"] != 1000000 {
		t.Error("ModelWindows returns the shared map, not a copy")
	}
}

func TestModelsSourceAboveEveryEntry(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	b, err := Models()
	if err != nil {
		t.Fatal(err)
	}
	const source = "# source: Anthropic Claude API model table, cached 2026-11-03 (Models API field max_input_tokens); the model maximum, a harness may run less, override in project.toml"
	lines := strings.Split(string(b), "\n")
	n := 0
	for i, ln := range lines {
		if !strings.HasPrefix(ln, "[models.") {
			continue
		}
		n++
		if i == 0 || lines[i-1] != source {
			t.Errorf("line %d %q has no source comment above it", i+1, ln)
		}
	}
	if n != 7 {
		t.Errorf("%d entries, want 7", n)
	}
}

func TestParseModelsRejects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for name, text := range map[string]string{
		"empty":    "",
		"zero":     "[models.\"a\"]\nwindow = 0\n",
		"negative": "[models.\"a\"]\nwindow = -1\n",
		"unknown":  "[models.\"a\"]\nwindow = 5\nfoo = 1\n",
		"broken":   "[models.",
	} {
		if _, err := parseModels(text); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
