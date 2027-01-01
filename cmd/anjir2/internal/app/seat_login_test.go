package app

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestSeatViewLoginRefused(t *testing.T) {
	const at = "2026-12-01T10:00:00Z"
	const suffix = "; login refused in its last run, " + at
	const claudeLane = `[[roster]]
harness = "claude"
model = "opus"
`

	t.Run("shown on the lane with its time", func(t *testing.T) {
		project := `[[roster]]
harness = "pi"
model = "m1"

[seats.code-writer]
failover = [{ harness = "pi", model = "f1" }]
`
		repo := svRepo(t, project)
		svLedger(t, repo, map[string]string{
			flow.LoginRefusedKey("pi", "m1", ""): at,
			flow.LoginRefusedKey("pi", "f1", ""): at,
		})
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/f1": 80}}
		row := svRows(t, svApp(t, q), repo)["code-writer"]
		svHasLine(t, row, "  pi/m1: 80 percent left"+suffix)
		svHasLine(t, row, "  failover pi/f1: 80 percent left"+suffix)
		if got := svTakes(t, row); got != "pi/m1" {
			t.Errorf("code-writer takes %q, want pi/m1", got)
		}
	})

	t.Run("prepended taken lane", func(t *testing.T) {
		project := `[[roster]]
harness = "pi"
model = "m1"
`
		repo := svRepo(t, project)
		svLedger(t, repo, map[string]string{
			"seat.code-writer.harness":           "pi",
			"seat.code-writer.model":             "m2",
			flow.LoginRefusedKey("pi", "m2", ""): at,
		})
		q := &svQuota{percent: map[string]int{"pi/m1": 80, "pi/m2": 80}}
		row := svRows(t, svApp(t, q), repo)["code-writer"]
		svHasLine(t, row, "  pi/m2: 80 percent left"+suffix)
		if got := svTakes(t, row); got != "pi/m2" {
			t.Errorf("code-writer takes %q, want pi/m2", got)
		}
	})

	t.Run("other claude home not shown", func(t *testing.T) {
		repo := svRepo(t, claudeLane)
		seatHome := filepath.Join(t.TempDir(), "seat-home")
		otherHome := filepath.Join(t.TempDir(), "other-home")
		svLedger(t, repo, map[string]string{
			"seat.code-writer.claude-home":                    seatHome,
			flow.LoginRefusedKey("claude", "opus", otherHome): at,
		})
		q := &svQuota{percent: map[string]int{"claude/opus": 80}}
		row := svRows(t, svApp(t, q), repo)["code-writer"]
		svNoLineContaining(t, row, "login refused")

		// The record of the seat's own home is the one shown.
		repo = svRepo(t, claudeLane)
		svLedger(t, repo, map[string]string{
			"seat.code-writer.claude-home":                   seatHome,
			flow.LoginRefusedKey("claude", "opus", seatHome): at,
		})
		row = svRows(t, svApp(t, q), repo)["code-writer"]
		svHasLine(t, row, "  claude/opus: 80 percent left"+suffix)
	})

	t.Run("unset and tilde claude home match", func(t *testing.T) {
		home := t.TempDir()
		repo := svRepo(t, claudeLane)
		testenv.Home(t, home)
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		defaultHome := filepath.Join(home, ".claude")
		svLedger(t, repo, map[string]string{
			flow.LoginRefusedKey("claude", "opus", defaultHome): at,
		})
		q := &svQuota{percent: map[string]int{"claude/opus": 80}}
		row := svRows(t, svApp(t, q), repo)["code-writer"]
		svHasLine(t, row, "  claude/opus: 80 percent left"+suffix)

		// The same record with CLAUDE_CONFIG_DIR pointing at ~/.claude.
		repo = svRepo(t, claudeLane)
		testenv.Home(t, home)
		t.Setenv("CLAUDE_CONFIG_DIR", defaultHome)
		svLedger(t, repo, map[string]string{
			flow.LoginRefusedKey("claude", "opus", ""): at,
		})
		row = svRows(t, svApp(t, q), repo)["code-writer"]
		svHasLine(t, row, "  claude/opus: 80 percent left"+suffix)
	})

	t.Run("no record or broken value prints nothing", func(t *testing.T) {
		repo := svRepo(t, claudeLane)
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		q := &svQuota{percent: map[string]int{"claude/opus": 80}}
		row := svRows(t, svApp(t, q), repo)["code-writer"]
		svNoLineContaining(t, row, "login refused")

		repo = svRepo(t, claudeLane)
		t.Setenv("CLAUDE_CONFIG_DIR", "")
		svLedger(t, repo, map[string]string{
			flow.LoginRefusedKey("claude", "opus", ""): "not a time",
		})
		row = svRows(t, svApp(t, q), repo)["code-writer"]
		svNoLineContaining(t, row, "login refused")
	})
}
