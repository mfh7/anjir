package config_test

import (
	"strings"
	"testing"
)

func TestLoadModelsSection(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	p, err := loadStall(t, "\n[models.\"gpt-x\"]\nwindow = 128000\n\n[models.\"claude-opus-5-5\"]\nwindow = 500000\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	w := p.ModelWindows()
	if len(w) != 2 || w["gpt-x"] != 128000 || w["claude-opus-5-5"] != 500000 {
		t.Fatalf("ModelWindows = %v", w)
	}
	p, err = loadStall(t, "")
	if err != nil || len(p.ModelWindows()) != 0 {
		t.Fatalf("absent section: %v, %v", p.ModelWindows(), err)
	}
}

// TestModelsCapOnlyTableLoads: a table with only max_changed_lines loads,
// its cap reaches ModelCaps, and ModelWindows leaves it out.
func TestModelsCapOnlyTableLoads(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	p, err := loadStall(t, "\n[models.\"glm-x\"]\nmax_changed_lines = 600\n\n[models.\"win-x\"]\nwindow = 128000\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	caps := p.ModelCaps()
	if len(caps) != 1 || caps["glm-x"] != 600 {
		t.Fatalf("ModelCaps = %v, want glm-x = 600 only", caps)
	}
	w := p.ModelWindows()
	if len(w) != 1 || w["win-x"] != 128000 {
		t.Fatalf("ModelWindows = %v, want win-x only", w)
	}
}

// TestModelsMaxChangedLinesNotPositiveRefused: 0 and a negative cap are
// config errors; a table with neither key is one too.
func TestModelsMaxChangedLinesNotPositiveRefused(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for name, text := range map[string]string{
		"zero":     "[models.\"glm-x\"]\nmax_changed_lines = 0\n",
		"negative": "[models.\"glm-x\"]\nmax_changed_lines = -3\n",
		"missing":  "[models.\"glm-x\"]\n",
	} {
		_, err := loadStall(t, text)
		if err == nil || !strings.Contains(err.Error(), "glm-x") || !strings.Contains(err.Error(), "max_changed_lines") {
			t.Errorf("%s: err = %v, want one naming the model and max_changed_lines", name, err)
		}
	}
}

func TestLoadModelsRejects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for name, text := range map[string]string{
		"zero":     "[models.\"gpt-x\"]\nwindow = 0\n",
		"negative": "[models.\"gpt-x\"]\nwindow = -5\n",
		"missing":  "[models.\"gpt-x\"]\n",
	} {
		_, err := loadStall(t, text)
		if err == nil || !strings.Contains(err.Error(), "gpt-x") || !strings.Contains(err.Error(), "window") {
			t.Errorf("%s: err = %v, want one naming the model and window", name, err)
		}
	}
	if _, err := loadStall(t, "[models.\"gpt-x\"]\nwindow = 5\nsize = 1\n"); err == nil {
		t.Error("unknown key accepted")
	}
}
