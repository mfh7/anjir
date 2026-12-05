package main

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestPlainQuotaLineNoAccount: a line without an account names the lane alone
// (D-1998).
func TestPlainQuotaLineNoAccount(t *testing.T) {
	cases := []struct {
		l    quota.Line
		want string
	}{
		{quota.Line{Lane: "kenari", Window: "1mo", UsedPct: 7.8, HasUsedPct: true, State: "ok"}, "kenari: 7.8% used in 1mo, resets - (ok)"},
		{quota.Line{Lane: "zai", Window: "5h", Used: 3, Limit: 2000, HasUsed: true, State: "ok"}, "zai: 3 of 2000 used in 5h, resets - (ok)"},
		{quota.FailedLine("zai", "", "no-key"), "zai: unreadable (no-key)"},
		{quota.Line{Lane: "openai", Account: "A", Window: "5h", UsedPct: 75, HasUsedPct: true, State: "ok"}, "openai A: 75.0% used in 5h, resets - (ok)"},
		{quota.FailedLine("openai", "codex", "no-key"), "openai codex: unreadable (no-key)"},
	}
	for _, tc := range cases {
		if got := plainQuotaLine(tc.l); got != tc.want {
			t.Errorf("plainQuotaLine = %q, want %q", got, tc.want)
		}
	}
}
