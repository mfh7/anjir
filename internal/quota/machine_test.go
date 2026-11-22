package quota

import (
	"strings"
	"testing"
	"time"
)

func utc(y int, mo time.Month, d, h, mi, s int) time.Time {
	return time.Date(y, mo, d, h, mi, s, 0, time.UTC)
}

func TestLineStringV1Forms(t *testing.T) {
	resets := utc(2026, 11, 22, 5, 0, 0)
	readAt := utc(2026, 11, 22, 4, 0, 0)
	cases := []struct {
		name string
		line Line
		want string
	}{
		{
			// quota_lib.py:893 _claude_lines
			name: "claude",
			line: Line{Lane: "claude", Account: "a", Window: "5h", UsedPct: 33.2, HasUsedPct: true,
				Resets: resets, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=claude account=a window=5h used_pct=33.2 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			// quota_lib.py:904 _chatgpt_lines with a rollout reading
			name: "chatgpt rollout",
			line: Line{Lane: "chatgpt", Account: "-", Window: "1wk", UsedPct: 12.5, HasUsedPct: true,
				ReadAt: readAt, Source: "rollout", State: "stale"},
			want: "lane=chatgpt account=- window=1wk used_pct=12.5 resets=- read_at=2026-11-22T04:00:00Z source=rollout state=stale",
		},
		{
			// quota_lib.py:914 _kenari_lines
			name: "kenari",
			line: Line{Lane: "kenari", Account: "-", Window: "1wk", UsedPct: 42, HasUsedPct: true,
				RemainingRp: 1040198, HasRemaining: true, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=kenari account=- window=1wk used_pct=42.0 remaining_rp=1040198 resets=- read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			// quota_lib.py:924 _zai_lines
			name: "zai",
			line: Line{Lane: "zai", Account: "-", Window: "5h", Used: 12, Limit: 100, HasUsed: true,
				Resets: resets, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=zai account=- window=5h used=12 limit=100 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			// M1 multi-harness extension: v1 hardcodes account=- on chatgpt.
			name: "chatgpt with account",
			line: Line{Lane: "chatgpt", Account: "pi", Window: "5h", UsedPct: 80, HasUsedPct: true,
				Resets: resets, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=chatgpt account=pi window=5h used_pct=80.0 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			// M1 multi-harness extension: v1 hardcodes account=- on kenari.
			name: "kenari with account",
			line: Line{Lane: "kenari", Account: "opencode", Window: "5h", UsedPct: 10, HasUsedPct: true,
				RemainingRp: 500000, HasRemaining: true, Resets: resets, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=kenari account=opencode window=5h used_pct=10.0 remaining_rp=500000 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			// M1 multi-harness extension: v1 hardcodes account=- on zai.
			name: "zai with account",
			line: Line{Lane: "zai", Account: "pi", Window: "5h", Used: 12, Limit: 100, HasUsed: true,
				Resets: resets, ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=zai account=pi window=5h used=12 limit=100 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			name: "claude in another zone prints UTC",
			line: Line{Lane: "claude", Account: "a", Window: "5h", UsedPct: 1, HasUsedPct: true,
				Resets: time.Date(2026, 11, 22, 12, 0, 0, 0, time.FixedZone("WIB", 7*3600)),
				ReadAt: readAt, Source: "api", State: "ok"},
			want: "lane=claude account=a window=5h used_pct=1.0 resets=2026-11-22T05:00:00Z read_at=2026-11-22T04:00:00Z source=api state=ok",
		},
		{
			name: "missing values are dashes",
			line: Line{Lane: "claude", Window: "5h", Source: "api", State: "ok"},
			want: "lane=claude account=- window=5h used_pct=- resets=- read_at=- source=api state=ok",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.line.String(); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestLineUsedPctRounding(t *testing.T) {
	cases := []struct {
		pct  float64
		want string
	}{
		{33.25, "33.2"},
		{33.26, "33.3"},
		{42, "42.0"},
		{0, "0.0"},
		{100, "100.0"},
	}
	for _, tc := range cases {
		l := Line{Lane: "claude", Account: "a", Window: "5h", UsedPct: tc.pct, HasUsedPct: true,
			ReadAt: utc(2026, 11, 22, 4, 0, 0), Source: "api", State: "ok"}
		if got := l.String(); !strings.Contains(got, "used_pct="+tc.want+" ") {
			t.Errorf("pct %v: got %q, want used_pct=%s", tc.pct, got, tc.want)
		}
	}
}

func TestFailedLineV1Forms(t *testing.T) {
	cases := []struct {
		name    string
		lane    string
		account string
		want    string
	}{
		{
			// quota_lib.py:934-947, else branch
			name: "claude",
			lane: "claude",
			want: "lane=claude account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-reader",
		},
		{
			name: "chatgpt",
			lane: "chatgpt",
			want: "lane=chatgpt account=- window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-reader",
		},
		{
			name: "kenari",
			lane: "kenari",
			want: "lane=kenari account=- window=5h used_pct=- remaining_rp=- resets=- read_at=- source=- state=unknown reason=no-reader",
		},
		{
			name: "zai",
			lane: "zai",
			want: "lane=zai account=- window=5h used=- limit=- resets=- read_at=- source=- state=unknown reason=no-reader",
		},
		{
			// v1 keeps a configured Claude account on a failed line.
			name:    "claude account kept",
			lane:    "claude",
			account: "claude:a",
			want:    "lane=claude account=claude:a window=5h used_pct=- resets=- read_at=- source=- state=unknown reason=no-reader",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FailedLine(tc.lane, tc.account, "no-reader").String()
			if got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestMachineStatePrecedence(t *testing.T) {
	now := utc(2026, 11, 22, 4, 0, 0)
	cases := []struct {
		name   string
		source string
		resets time.Time
		want   string
	}{
		{"no source even with a past reset", "", now.Add(-time.Hour), "unknown"},
		{"past reset is expired before stale", "rollout", now.Add(-time.Hour), "expired"},
		{"present reset is expired", "api", now, "expired"},
		{"rollout is stale", "rollout", now.Add(time.Hour), "stale"},
		{"api with a future reset is ok", "api", now.Add(time.Hour), "ok"},
		{"zero reset is ok", "api", time.Time{}, "ok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MachineState(tc.source, tc.resets, now); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	ok := Line{State: "ok"}
	cases := []struct {
		name  string
		lines []Line
		want  int
	}{
		{"all ok", []Line{ok, ok}, 0},
		{"no lines", nil, 0},
		{"one stale", []Line{ok, {State: "stale"}}, 3},
		{"one expired", []Line{{State: "expired"}, ok}, 3},
		{"one unknown", []Line{ok, {State: "unknown"}}, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExitCode(tc.lines); got != tc.want {
				t.Errorf("got %d, want %d", got, tc.want)
			}
		})
	}
}

func TestReasonToken(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		want   string
	}{
		{"empty is error", "", "error"},
		{"plain token", "no-key", "no-key"},
		{"http code needs quotes", "HTTP 401", `"HTTP 401"`},
		{"punctuation set stays plain", "a._:/+-9", "a._:/+-9"},
		{"escapes", "a\"b\\c\nd\re\tf", `"a\"b\\c\nd\re\tf"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ReasonToken(tc.reason)
			if got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
			if strings.ContainsAny(got, "\n\r\t") {
				t.Errorf("token %q has a physical line break", got)
			}
		})
	}
}
