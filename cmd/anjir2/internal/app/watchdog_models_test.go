package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestProjectMeasurerOrder: the ledger window wins over the project window,
// the project window over the built-in table, and a model in neither is unknown.
func TestProjectMeasurerOrder(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	write := func(name, model string) string {
		path := filepath.Join(t.TempDir(), name+".jsonl")
		rec := `{"type":"assistant","message":{"model":"` + model + `","usage":{"input_tokens":1000}}}` + "\n"
		if err := os.WriteFile(path, []byte(rec), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	p := config.Project{Models: map[string]config.ModelOverride{
		"gpt-x":           {Window: 10000},
		"claude-opus-5-5": {Window: 500000},
	}}
	m := projectMeasurer(p)

	if res, err := m(write("a", "gpt-x"), 0); err != nil || res.Window != 10000 {
		t.Errorf("project window: %+v, %v", res, err)
	}
	if res, err := m(write("b", "claude-opus-5-5"), 0); err != nil || res.Window != 500000 {
		t.Errorf("project over table: %+v, %v", res, err)
	}
	if res, err := m(write("c", "claude-opus-5-5"), 2000); err != nil || res.Window != 2000 {
		t.Errorf("ledger over project: %+v, %v", res, err)
	}
	if res, err := m(write("d", "claude-sonnet-5-5"), 0); err != nil || res.Window != 1000000 {
		t.Errorf("table: %+v, %v", res, err)
	}
	if _, err := m(write("e", "mystery"), 0); !errors.Is(err, ctxmeter.ErrUnknownWindow) {
		t.Errorf("unknown model: err = %v", err)
	}
}
