package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestProvidersPercentColumns: rows that list the same windows in the same
// order put each window's percent in one column, padded on the left in display
// cells (D-1583); a row with other windows, a used/limit value, an unreadable
// line, a blocked lane's row and a percent after a count or a dash are left as
// they were and widen no column.
func TestProvidersPercentColumns(t *testing.T) {
	now := providersIdleNow()
	pct := func(lane, window string, used float64) quota.Line {
		return quota.Line{Lane: lane, Account: lane, Window: window, UsedPct: used, HasUsedPct: true}
	}
	cases := []struct {
		name      string
		providers []string
		blocked   string
		usage     []quota.Line
		want      []string
	}{
		{"same windows line up", []string{"openai", "claude"}, "", []quota.Line{
			pct("openai", "5h", 16), pct("openai", "1wk", 39),
			pct("claude", "5h", 0), pct("claude", "1wk", 100),
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 16% 5h ·  39% 1wk                              │`,
			`│ ✓ claude  0% 5h · 100% 1wk                              │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"other windows stay", []string{"openai", "kenari"}, "", []quota.Line{
			pct("openai", "5h", 16), pct("openai", "1wk", 100),
			pct("kenari", "1mo", 1), pct("kenari", "1wk", 4),
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 16% 5h · 100% 1wk                              │`,
			`│ ✓ kenari 1% 1mo · 4% 1wk                                │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"used of limit never padded", []string{"openai", "zai"}, "", []quota.Line{
			pct("openai", "5h", 5), pct("openai", "1wk", 9),
			{Lane: "zai", Account: "zai", Window: "5h", Used: 0, Limit: 2000, HasUsed: true},
			{Lane: "zai", Account: "zai", Window: "1wk", Used: 10004, Limit: 10000, HasUsed: true},
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 5% 5h · 9% 1wk                                 │`,
			`│ ✓ zai    0/2000 5h · 10004/10000 1wk                    │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"unreadable line stays", []string{"openai", "claude"}, "", []quota.Line{
			pct("openai", "5h", 16), pct("openai", "1wk", 100),
			{Lane: "claude", Account: "claude", Window: "5h", State: "unknown", Reason: "login-expired"},
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 16% 5h · 100% 1wk                              │`,
			`│ ✓ claude unreadable (login-expired)                     │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"blocked lane stays", []string{"openai", "claude"}, "claude", []quota.Line{
			pct("openai", "5h", 16), pct("openai", "1wk", 39),
			pct("claude", "5h", 0), pct("claude", "1wk", 100),
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✗ claude blocked since 02:30 · 0% 5h · 100% 1wk         │`,
			`│ ✓ openai 16% 5h · 39% 1wk                               │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
		{"percent after a count or a dash stays", []string{"openai", "zai", "glm"}, "", []quota.Line{
			pct("openai", "5h", 16), pct("openai", "1wk", 39),
			{Lane: "zai", Account: "zai", Window: "5h", Used: 0, Limit: 2000, HasUsed: true},
			pct("zai", "1wk", 100),
			{Lane: "glm", Account: "glm", Window: "5h"},
			pct("glm", "1wk", 100),
		}, []string{
			`╭─ providers · quota and errors ──────────────────────────╮`,
			`│ ✓ openai 16% 5h · 39% 1wk                               │`,
			`│ ✓ zai    0/2000 5h · 100% 1wk                           │`,
			`│ ✓ glm    - 5h · 100% 1wk                                │`,
			`╰─────────────────────────────────────────────────────────╯`,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var providers []board.Provider
			for i, lane := range c.providers {
				p := board.Provider{Model: lane + "/m", Lane: lane, LastStart: now.Add(-time.Duration(i+1) * time.Hour)}
				if lane == c.blocked {
					p.Blocked, p.Since = true, now.Add(-2*time.Hour)
				}
				providers = append(providers, p)
			}
			s := board.Snapshot{Providers: providers, Usage: slices.Clone(c.usage)}
			if got := plainBox(providersBox(s, 59, true, true, now)); !slices.Equal(got, c.want) {
				t.Errorf("the box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}
