package app

import (
	"context"
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// screenRunner answers `pane read` with a fixed screen or error.
type screenRunner struct {
	screen string
	err    error
}

func (s screenRunner) Run(_ context.Context, args ...string) (string, error) {
	return s.screen, s.err
}

func TestPaneInputClear(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, tt := range []struct {
		name string
		r    screenRunner
		want bool
	}{
		{"typed text", screenRunner{screen: "x\n❯ hello"}, false},
		{"dim suggestion", screenRunner{screen: "x\n❯ \x1b[2msuggest\x1b[0m"}, true},
		{"empty line", screenRunner{screen: "x\n❯ "}, true},
		{"unreadable", screenRunner{err: errors.New("boom")}, false},
		{"no prompt line", screenRunner{screen: "nothing"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := paneInputClear(herdr.New(tt.r))(context.Background(), "p1")
			if got != tt.want {
				t.Errorf("clear = %v, want %v", got, tt.want)
			}
		})
	}
}
