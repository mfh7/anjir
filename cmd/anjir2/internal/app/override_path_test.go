package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestHarnessTableReadsAnjir2OverrideFileOnly: with no Opts.HarnessOverrides,
// the table reads $HOME/.config/anjir2/harnesses.toml and ignores the
// old anjir v1 file.
func TestHarnessTableReadsAnjir2OverrideFileOnly(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	write := func(dir, models string) {
		t.Helper()
		p := filepath.Join(home, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "[claude]\nsuggested_models = [\"" + models + "\"]\n"
		if err := os.WriteFile(filepath.Join(p, "harnesses.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	models := func() []string {
		t.Helper()
		table, err := New(Opts{}).harnessTable()
		if err != nil {
			t.Fatalf("harnessTable: %v", err)
		}
		return table["claude"].SuggestedModels
	}

	builtin := models()
	if slices.Equal(builtin, []string{"from-new-path"}) || slices.Equal(builtin, []string{"from-old-path"}) {
		t.Fatalf("built-in suggested models %v collide with the test values", builtin)
	}

	write(".config/anjir/", "from-old-path")
	if got := models(); !slices.Equal(got, builtin) {
		t.Errorf("old path was read: got %v, want built-in %v", got, builtin)
	}

	write(".config/anjir2", "from-new-path")
	if got := models(); !slices.Equal(got, []string{"from-new-path"}) {
		t.Errorf("new path not read: got %v", got)
	}
}
