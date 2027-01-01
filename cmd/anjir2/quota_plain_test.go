package main

import (
	"slices"
	"strings"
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
		{quota.FailedLine("zai", "pi", "not-subscribed"), "zai pi: subscription not active"},
		{quota.Line{Lane: "openai", Account: "A", Window: "5h", State: "unknown", Reason: "error", Ended: true}, "openai A: subscription not active"},
	}
	for _, tc := range cases {
		if got := plainQuotaLine(tc.l); got != tc.want {
			t.Errorf("plainQuotaLine = %q, want %q", got, tc.want)
		}
	}
}

// TestQuotaEndedOutputs: the printed lines and exit code of ended rows in both
// forms, and a kenari lane without a key declared inactive end to end.
func TestQuotaEndedOutputs(t *testing.T) {
	okLine := quota.Line{Lane: "kenari", Window: "1mo", UsedPct: 7.8, HasUsedPct: true, State: "ok"}
	declared := quota.FailedLine("zai", "pi", "not-subscribed")
	plainOnly := quota.Line{Lane: "claude", Account: "claude:a", Window: "5h", State: "unknown", Reason: "not-subscribed", Ended: true, PlainOnly: true}
	named := quota.Line{Lane: "openai", Account: "A", Window: "5h", State: "unknown", Reason: "error", Ended: true}
	unreadable := quota.FailedLine("openai", "codex", "no-key")
	lines := []quota.Line{okLine, declared, plainOnly, named, unreadable}

	plain, code := quotaOutput(lines, false)
	wantPlain := []string{
		"kenari: 7.8% used in 1mo, resets - (ok)",
		"zai pi: subscription not active",
		"claude claude:a: subscription not active",
		"openai A: subscription not active",
		"openai codex: unreadable (no-key)",
	}
	if code != 0 || !slices.Equal(plain, wantPlain) {
		t.Errorf("plain = %q code %d, want %q code 0", plain, code, wantPlain)
	}

	machine, code := quotaOutput(lines, true)
	wantMachine := []string{
		"lane=kenari account=- window=1mo used_pct=7.8 remaining_rp=- resets=- read_at=- source=- state=ok",
		"lane=zai account=pi window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=not-subscribed",
		"lane=openai account=A window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=error",
		"lane=openai account=codex window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-key",
	}
	if code != 3 || !slices.Equal(machine, wantMachine) {
		t.Errorf("machine = %q code %d, want %q code 3", machine, code, wantMachine)
	}

	// A PlainOnly line is left out of the machine form and the exit code.
	only := []quota.Line{okLine, plainOnly}
	machine, code = quotaOutput(only, true)
	if code != 0 || len(machine) != 1 || machine[0] != wantMachine[0] {
		t.Errorf("machine with PlainOnly = %q code %d, want only the ok line and 0", machine, code)
	}

	// kenari without a key plus an entry: no network, and the entry ends it.
	quotaHome(t, "[[inactive]]\nprovider = \"kenari\"\n")
	code, out, errOut := executeBoth(t, "quota")
	if code != 0 || errOut != "" || !strings.Contains(out, "kenari: subscription not active\n") {
		t.Errorf("end to end plain: code %d stdout %q stderr %q", code, out, errOut)
	}
	code, out, errOut = executeBoth(t, "quota", "--machine")
	wantLine := "lane=kenari account=- window=5h used_pct=- remaining_rp=- resets=- read_at=- source=- state=unknown reason=not-subscribed\n"
	if code != 3 || errOut != "" || !strings.Contains(out, wantLine) {
		t.Errorf("end to end machine: code %d stdout %q stderr %q, want %q", code, out, errOut, wantLine)
	}
}
