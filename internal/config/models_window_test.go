package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeWindowRepo writes a project.toml with one models table and loads it.
func writeWindowRepo(t *testing.T, body string) (Project, error) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return Load(dir)
}

func TestParseWindowForms(t *testing.T) {
	for _, s := range []string{
		"Mon-Fri 13:00-17:00 +07:00",
		"Sat,Sun 00:00-23:59 +00:00",
		"Wed 09:30-10:00 -05:00",
		"Mon-Sun 00:00-23:59 +00:00",
	} {
		if _, err := parseWindow(s); err != nil {
			t.Errorf("parseWindow(%q) = %v, want no error", s, err)
		}
	}
}

func TestParseWindowRefused(t *testing.T) {
	for name, window := range map[string]string{
		"overnight":     "Mon 22:00-02:00 +07:00",
		"bad day":       "Funday 10:00-11:00 +00:00",
		"bad time":      "Mon 25:00-26:00 +00:00",
		"no offset":     "Mon 10:00-11:00",
		"empty":         "",
		"short hour":    "Mon 1:00-11:00 +00:00",
		"short minute":  "Mon 10:0-11:00 +00:00",
		"signed hour":   "Mon 10:00-11:00 +-1:00",
		"signed minute": "Mon 10:00-11:00 +00:-1",
	} {
		body := fmt.Sprintf("[models.\"m/x\"]\nnot_during = [%q]\n", window)
		_, err := writeWindowRepo(t, body)
		if err == nil {
			t.Errorf("%s: Load accepted %q", name, window)
			continue
		}
		if !strings.Contains(err.Error(), `[models."m/x"]`) || !strings.Contains(err.Error(), "not_during") {
			t.Errorf("%s: error %q does not name the table and the key", name, err)
		}
	}
}

func TestWindowContainsEdges(t *testing.T) {
	w, err := parseWindow("Mon-Fri 13:00-17:00 +07:00")
	if err != nil {
		t.Fatal(err)
	}
	loc := time.FixedZone("", 7*3600)
	for _, tc := range []struct {
		name string
		t    time.Time
		want bool
	}{
		{"Mon 13:00 in", time.Date(2026, 11, 16, 13, 0, 0, 0, loc), true},
		{"Mon 16:59 in", time.Date(2026, 11, 16, 16, 59, 0, 0, loc), true},
		{"Mon 17:00 out", time.Date(2026, 11, 16, 17, 0, 0, 0, loc), false},
		{"Mon 12:59 out", time.Date(2026, 11, 16, 12, 59, 0, 0, loc), false},
		{"Sat 14:00 out", time.Date(2026, 11, 21, 14, 0, 0, 0, loc), false},
	} {
		if got := w.Contains(tc.t); got != tc.want {
			t.Errorf("%s: Contains = %v, want %v", tc.name, got, tc.want)
		}
		if got := w.Contains(tc.t.UTC()); got != tc.want {
			t.Errorf("%s in UTC: Contains = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestModelsTableOnlyNotDuring(t *testing.T) {
	p, err := writeWindowRepo(t, "[models.\"m/x\"]\nnot_during = [\"Mon-Fri 13:00-17:00 +07:00\"]\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	loc := time.FixedZone("", 7*3600)
	window, ok := p.ModelOff("m/x", time.Date(2026, 11, 16, 14, 0, 0, 0, loc))
	if !ok || window != "Mon-Fri 13:00-17:00 +07:00" {
		t.Fatalf("ModelOff = %q, %v; want the window", window, ok)
	}
	if _, ok := p.ModelOff("m/x", time.Date(2026, 11, 16, 18, 0, 0, 0, loc)); ok {
		t.Fatal("ModelOff outside the window = true, want false")
	}
}
