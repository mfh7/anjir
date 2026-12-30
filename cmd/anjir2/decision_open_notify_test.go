package main

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

type failingHerdr struct{}

func (failingHerdr) Run(context.Context, ...string) (string, error) {
	return "", errors.New("herdr not running")
}

// TestDecisionAddOpenWithoutHerdr: a failing herdr never fails the command.
func TestDecisionAddOpenWithoutHerdr(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	t.Setenv("HERDR_PANE_ID", "")
	dir := t.TempDir()
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	d := decisionDeps{repo: func() (string, error) { return dir, nil }, addOpen: a.AddOpenDecision}
	out, err := runDecisionWith(t, d, "add", "only you can log in", "--open")
	if err != nil {
		t.Fatal(err)
	}
	if out != "recorded open decision D-1\n" {
		t.Errorf("output = %q", out)
	}
}
