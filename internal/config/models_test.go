package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestLoadModelsSection(t *testing.T) {
	testenv.Home(t, t.TempDir())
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
	testenv.Home(t, t.TempDir())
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
	testenv.Home(t, t.TempDir())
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
	testenv.Home(t, t.TempDir())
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

// TestLoadForReadUnknownOnlyModelsTable: a models table holding only an unknown
// key warns and counts as unset on the read path; strict Load refuses it.
func TestLoadForReadUnknownOnlyModelsTable(t *testing.T) {
	repo := writeUnknownRepo(t, "test_cmd = \"true\"\n[models.\"a/b\"]\nfuture_key = 1\n")
	p, warns, err := config.LoadForRead(repo)
	if err != nil {
		t.Fatalf("LoadForRead: %v", err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0], `"future_key"`) {
		t.Errorf("warnings = %q, want one naming future_key", warns)
	}
	if _, ok := p.ModelCaps()["a/b"]; ok {
		t.Errorf("ModelCaps has a/b: %v", p.ModelCaps())
	}
	if _, ok := p.ModelWindows()["a/b"]; ok {
		t.Errorf("ModelWindows has a/b: %v", p.ModelWindows())
	}
	var uk *config.UnknownKeyError
	if _, err := config.Load(repo); !errors.As(err, &uk) {
		t.Errorf("Load error = %v, want an UnknownKeyError", err)
	}
}
