package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// writeLandRepo writes body as project.toml in a fresh temp repository.
func writeLandRepo(t *testing.T, body string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestLandConfigDefaults: no [land] table reads squash.
func TestLandConfigDefaults(t *testing.T) {
	p, err := config.Load(writeLandRepo(t, "test_cmd = \"true\"\n"))
	if err != nil {
		t.Fatalf("Load with no [land]: %v", err)
	}
	if p.Land.Mode != config.LandSquash {
		t.Errorf("land mode = %q, want %q", p.Land.Mode, config.LandSquash)
	}
}

// TestLandConfigModes: both modes load as written.
func TestLandConfigModes(t *testing.T) {
	for _, mode := range []string{config.LandSquash, config.LandApply} {
		body := "test_cmd = \"true\"\n[land]\nmode = \"" + mode + "\"\n"
		p, err := config.Load(writeLandRepo(t, body))
		if err != nil {
			t.Errorf("mode %q: %v", mode, err)
			continue
		}
		if p.Land.Mode != mode {
			t.Errorf("land mode = %q, want %q", p.Land.Mode, mode)
		}
	}
}

// TestLandConfigRefusesOtherMode: anything but squash or apply is an error,
// the empty string included, and the error names the file and the two modes.
func TestLandConfigRefusesOtherMode(t *testing.T) {
	for _, mode := range []string{"merge", ""} {
		dir := writeLandRepo(t, "test_cmd = \"true\"\n[land]\nmode = \""+mode+"\"\n")
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("mode %q: Load accepted it", mode)
			continue
		}
		for _, want := range []string{
			"[land] mode in " + filepath.Join(dir, ".anjir2", "project.toml"),
			`must be "squash" or "apply", got "` + mode + `"`,
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("mode %q: error %q lacks %q", mode, err, want)
			}
		}
	}
}

// TestLandConfigUnknownKey: an unknown [land] key is an error in Load and a
// warning in LoadForRead.
func TestLandConfigUnknownKey(t *testing.T) {
	body := "test_cmd = \"true\"\n[land]\nmode = \"apply\"\nfuture_key = 1\n"
	_, err := config.Load(writeLandRepo(t, body))
	if err == nil {
		t.Fatal("Load accepted an unknown [land] key")
	}
	for _, want := range []string{`unknown key "future_key" in [land]`, "it takes mode", unknownKeyHint} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	p, warnings, err := config.LoadForRead(writeLandRepo(t, body))
	if err != nil {
		t.Fatalf("LoadForRead: %v", err)
	}
	if p.Land.Mode != config.LandApply {
		t.Errorf("land mode = %q, want apply", p.Land.Mode)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"future_key"`) || !strings.HasSuffix(warnings[0], unknownKeyHint) {
		t.Errorf("warnings = %q, want one naming future_key with the hint", warnings)
	}
}
