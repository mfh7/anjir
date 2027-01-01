package main

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota"
)

func TestQuotaPlainCode(t *testing.T) {
	cases := []struct {
		name string
		line quota.Line
		want string
	}{
		{
			"with code",
			quota.Line{Lane: "zai", Account: "pi", Reason: "parse", Code: "quota_exceeded"},
			"zai pi: unreadable (parse, code quota_exceeded)",
		},
		{
			"without code",
			quota.FailedLine("zai", "pi", "parse"),
			"zai pi: unreadable (parse)",
		},
		{
			"ended row with code",
			quota.Line{Lane: "openai", Account: "A", State: "unknown", Reason: "not-subscribed", Ended: true, Code: "quota_exceeded"},
			"openai A: subscription not active",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := plainQuotaLine(tc.line); got != tc.want {
				t.Errorf("plainQuotaLine = %q, want %q", got, tc.want)
			}
		})
	}
}
