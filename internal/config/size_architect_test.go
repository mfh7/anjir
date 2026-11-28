package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestSizeArchitectOK: [size] architect_ok is off when absent and loads as
// written; a value that is not a bool and a misspelt key are refused, and the
// unknown-key text names the new key among those [size] takes.
func TestSizeArchitectOK(t *testing.T) {
	t.Run("absent is off", func(t *testing.T) {
		p, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\nmax_changed_lines = 600\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.SizeOKByArchitect() {
			t.Error("SizeOKByArchitect() = true with no architect_ok")
		}
	})
	t.Run("true is on", func(t *testing.T) {
		p, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\narchitect_ok = true\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !p.SizeOKByArchitect() {
			t.Error("SizeOKByArchitect() = false with architect_ok = true")
		}
		if got := p.TicketLineCap(); got != config.DefaultMaxChangedLines {
			t.Errorf("ticket line cap = %d, want the default %d", got, config.DefaultMaxChangedLines)
		}
	})
	t.Run("false is off", func(t *testing.T) {
		p, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\narchitect_ok = false\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.SizeOKByArchitect() {
			t.Error("SizeOKByArchitect() = true with architect_ok = false")
		}
	})
	t.Run("a string is refused", func(t *testing.T) {
		_, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\narchitect_ok = \"yes\"\n"))
		if err == nil || !strings.Contains(err.Error(), "architect_ok") {
			t.Fatalf("Load error = %v, want a refusal naming architect_ok", err)
		}
	})
	t.Run("a misspelt key is unknown", func(t *testing.T) {
		_, err := config.Load(writeSizeRepo(t, "test_cmd = \"true\"\n[size]\narchitect_okay = true\n"))
		var uk *config.UnknownKeyError
		if !errors.As(err, &uk) {
			t.Fatalf("Load error = %v, want an UnknownKeyError", err)
		}
		want := `unknown key "architect_okay" in [size] in `
		if !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), ": it takes max_changed_lines, max_package_lines, exclude or architect_ok") {
			t.Fatalf("Load error = %q, want %q and the key list with architect_ok", err, want)
		}
	})
}
