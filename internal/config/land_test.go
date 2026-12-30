package config_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeLandRepo writes body as project.toml in a fresh temp repository.
func writeLandRepo(t *testing.T, body string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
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

// TestLandMergeStyleConfig: merge_style reads merge when the key is absent and
// loads both styles as written whatever the mode says; any other value, the
// empty string and an unknown key included, refuses and names the file and the
// two styles.
func TestLandMergeStyleConfig(t *testing.T) {
	t.Run("absent reads merge", func(t *testing.T) {
		for _, body := range []string{
			"test_cmd = \"true\"\n",
			"test_cmd = \"true\"\n[land]\nmode = \"apply\"\n",
		} {
			p, err := config.Load(writeLandRepo(t, body))
			if err != nil {
				t.Fatalf("Load without merge_style: %v", err)
			}
			if p.Land.MergeStyle != config.MergeStyleMerge {
				t.Errorf("merge style = %q, want %q", p.Land.MergeStyle, config.MergeStyleMerge)
			}
		}
	})

	t.Run("both styles load as written", func(t *testing.T) {
		for _, style := range []string{config.MergeStyleMerge, config.MergeStyleSquash} {
			for _, mode := range []string{config.LandSquash, config.LandApply} {
				body := "test_cmd = \"true\"\n[land]\nmode = \"" + mode + "\"\nmerge_style = \"" + style + "\"\n"
				p, err := config.Load(writeLandRepo(t, body))
				if err != nil {
					t.Errorf("style %q beside mode %q: %v", style, mode, err)
					continue
				}
				if p.Land.MergeStyle != style {
					t.Errorf("merge style = %q, want %q", p.Land.MergeStyle, style)
				}
			}
		}
	})

	t.Run("any other value refuses", func(t *testing.T) {
		for _, style := range []string{"rebase", ""} {
			dir := writeLandRepo(t, "test_cmd = \"true\"\n[land]\nmerge_style = \""+style+"\"\n")
			_, err := config.Load(dir)
			if err == nil {
				t.Errorf("merge_style %q: Load accepted it", style)
				continue
			}
			for _, want := range []string{
				"[land] merge_style in " + filepath.Join(dir, ".anjir2", "project.toml"),
				`must be "merge" or "squash", got "` + style + `"`,
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("merge_style %q: error %q lacks %q", style, err, want)
				}
			}
		}
	})

	t.Run("the unknown-key note names all three keys", func(t *testing.T) {
		_, err := config.Load(writeLandRepo(t, "test_cmd = \"true\"\n[land]\nmode = \"apply\"\nfuture_key = 1\n"))
		want := "it takes mode, merge_style and apply_trigger"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("unknown key error = %v, want one containing %q", err, want)
		}
	})
}

// TestLandApplyTriggerConfig: apply_trigger reads true when absent in both
// modes, loads explicit true and false as written, refuses a non-boolean value,
// and the unknown-key note names all three [land] keys in Load and LoadForRead.
func TestLandApplyTriggerConfig(t *testing.T) {
	t.Run("absent reads true", func(t *testing.T) {
		for _, body := range []string{
			"test_cmd = \"true\"\n",
			"test_cmd = \"true\"\n[land]\nmode = \"squash\"\n",
			"test_cmd = \"true\"\n[land]\nmode = \"apply\"\n",
		} {
			p, err := config.Load(writeLandRepo(t, body))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if !p.Land.ApplyTrigger {
				t.Errorf("body %q: ApplyTrigger = false, want true", body)
			}
		}
	})

	t.Run("explicit values load as written", func(t *testing.T) {
		for _, mode := range []string{config.LandSquash, config.LandApply} {
			for _, value := range []bool{true, false} {
				body := "test_cmd = \"true\"\n[land]\nmode = \"" + mode + "\"\napply_trigger = " + strconv.FormatBool(value) + "\n"
				p, err := config.Load(writeLandRepo(t, body))
				if err != nil {
					t.Errorf("mode %q apply_trigger %v: %v", mode, value, err)
					continue
				}
				if p.Land.ApplyTrigger != value {
					t.Errorf("mode %q apply_trigger = %v, want %v", mode, p.Land.ApplyTrigger, value)
				}
			}
		}
	})

	t.Run("non-boolean fails the TOML decode", func(t *testing.T) {
		_, err := config.Load(writeLandRepo(t, "test_cmd = \"true\"\n[land]\napply_trigger = \"yes\"\n"))
		if err == nil {
			t.Fatal("Load accepted a string apply_trigger")
		}
	})

	t.Run("unknown key names three keys in Load and LoadForRead", func(t *testing.T) {
		body := "test_cmd = \"true\"\n[land]\nmode = \"apply\"\nfuture_key = 1\n"
		const want = "it takes mode, merge_style and apply_trigger"
		_, err := config.Load(writeLandRepo(t, body))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("Load error = %v, want one containing %q", err, want)
		}
		_, warnings, err := config.LoadForRead(writeLandRepo(t, body))
		if err != nil {
			t.Fatalf("LoadForRead: %v", err)
		}
		if len(warnings) != 1 || !strings.Contains(warnings[0], want) {
			t.Fatalf("LoadForRead warnings = %q, want one containing %q", warnings, want)
		}
	})
}
