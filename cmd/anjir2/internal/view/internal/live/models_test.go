package live

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// zaiWindow is the not_during window the tests' config sets.
const zaiWindow = "Mon-Fri 13:00-17:00 +07:00"

// writeProjectConfig writes repo's .anjir2/project.toml with the zai/glm-5.3
// table: a cap of 600 lines and one not_during window.
func writeProjectConfig(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "test_cmd = \"go test ./...\"\n\n[models.\"zai/glm-5.3\"]\nmax_changed_lines = 600\nnot_during = [\"" + zaiWindow + "\"]\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestModelsOfReadsTheProjectConfig: ModelsOf returns the project's [models]
// table with its cap and its window, and nil for a repository with no
// project.toml.
func TestModelsOfReadsTheProjectConfig(t *testing.T) {
	repo := t.TempDir()
	writeProjectConfig(t, repo)
	models := ModelsOf(repo)
	m, ok := models["zai/glm-5.3"]
	if !ok {
		t.Fatalf("ModelsOf = %+v, want the zai/glm-5.3 table", models)
	}
	if m.MaxChangedLines != 600 {
		t.Errorf("max_changed_lines = %d, want 600", m.MaxChangedLines)
	}
	if len(m.NotDuring) != 1 || m.NotDuring[0] != zaiWindow {
		t.Errorf("not_during = %v, want [%q]", m.NotDuring, zaiWindow)
	}
	if got := ModelsOf(t.TempDir()); got != nil {
		t.Errorf("ModelsOf of a repository without a config = %+v, want nil", got)
	}
}

// TestLoadFrameCarriesModels: the frame the live board loads carries the
// project's cap and not_during windows, read from the real config and ledger.
func TestLoadFrameCarriesModels(t *testing.T) {
	repo := t.TempDir()
	writeProjectConfig(t, repo)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("add the board", "one-shot", "t/1-board")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "zai/glm-5.3", "p1", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	snap := loadFrame(repo, nil, nil, nil)
	if snap.Err != "" {
		t.Fatalf("loadFrame: %s", snap.Err)
	}
	if len(snap.Providers) != 1 || snap.Providers[0].Model != "zai/glm-5.3" {
		t.Fatalf("providers = %+v, want one for zai/glm-5.3", snap.Providers)
	}
	if got := snap.Providers[0].Cap; got != 600 {
		t.Errorf("zai/glm-5.3: Cap = %d, want 600", got)
	}
	want := []board.OffHours{{Model: "zai/glm-5.3", Windows: []string{zaiWindow}}}
	if len(snap.OffHours) != len(want) || snap.OffHours[0].Model != want[0].Model ||
		len(snap.OffHours[0].Windows) != 1 || snap.OffHours[0].Windows[0] != zaiWindow {
		t.Errorf("off hours = %+v, want %+v", snap.OffHours, want)
	}
}
