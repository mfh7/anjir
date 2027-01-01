package draw

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

func hasYellowPart(parts []part, text string) bool {
	for _, p := range parts {
		if p.text == text && p.sgr == yellow {
			return true
		}
	}
	return false
}

func TestProviderRowsCode(t *testing.T) {
	const (
		codeText  = "unreadable (parse, code quota_exceeded)"
		parseText = "unreadable (parse)"
		endedText = "subscription not active"
	)
	cases := []struct {
		name string
		line quota.Line
		want string
	}{
		{
			"with code",
			quota.Line{Lane: "kenari", Reason: "parse", Code: "quota_exceeded"},
			codeText,
		},
		{
			"without code",
			quota.FailedLine("kenari", "", "parse"),
			parseText,
		},
		{
			"ended row with code",
			quota.Line{Lane: "kenari", State: "unknown", Reason: "not-subscribed", Ended: true, Code: "quota_exceeded"},
			endedText,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name+"/single", func(t *testing.T) {
			rows := providerRows([]board.Provider{{Model: "kenari/m", Lane: "kenari"}}, []quota.Line{tc.line}, wideNow())
			if len(rows) != 1 {
				t.Fatalf("rows = %d, want one", len(rows))
			}
			if got := plainText(rows[0].state); got != tc.want || !hasYellowPart(rows[0].state, tc.want) {
				t.Errorf("single row state = %q, want %q in yellow", got, tc.want)
			}
		})
		t.Run(tc.name+"/account", func(t *testing.T) {
			failed := tc.line
			failed.Account = "B"
			ok := quota.Line{Lane: "kenari", Account: "A", Window: "5h", UsedPct: 54, HasUsedPct: true}
			rows := providerRows([]board.Provider{{Model: "kenari/m", Lane: "kenari"}}, []quota.Line{ok, failed}, wideNow())
			if len(rows) != 1 || len(rows[0].accounts) != 2 {
				t.Fatalf("account rows = %+v, want two accounts", rows)
			}
			byName := map[string]accountRow{}
			for _, a := range rows[0].accounts {
				byName[a.name] = a
			}
			if got := plainText(byName["B"].state); got != tc.want || !hasYellowPart(byName["B"].state, tc.want) {
				t.Errorf("account B state = %q, want %q in yellow", got, tc.want)
			}
		})
	}
}
