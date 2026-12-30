package board

import (
	"github.com/mfh7/anjir/v2/internal/testenv"
	"testing"
	"time"
)

func TestIdleHeldLine(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	if got := IdleHeldLine(""); got != "" {
		t.Errorf("empty value gave %q", got)
	}
	want := "all-idle nudge held: D-4 open (waiting for the user)"
	if got := IdleHeldLine("D-4 open (waiting for the user)"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

type heldSettings map[string]string

func (h heldSettings) Setting(k string) (string, bool, error) { v, ok := h[k]; return v, ok, nil }

func timeNowForTest() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC) }
