package draw

import (
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestProviderAccountRowsKeyAccount: an account row without an account is named
// after its lane (D-1998).
func TestProviderAccountRowsKeyAccount(t *testing.T) {
	usage := []quota.Line{
		{Lane: "kenari", Window: "1mo", UsedPct: 7.8, HasUsedPct: true},
		{Lane: "kenari", Account: "opencode", Reason: "no-key"},
	}
	rows := providerRows([]board.Provider{{Model: "kenari/glm-5-3", Lane: "kenari"}}, usage, wideNow())
	if len(rows) != 1 {
		t.Fatalf("the rows are %d, want one", len(rows))
	}
	var got []string
	for _, a := range rows[0].accounts {
		got = append(got, a.name+": "+plainText(a.state))
	}
	if want := []string{"kenari: 7% 1mo", "opencode: unreadable (no-key)"}; !slices.Equal(got, want) {
		t.Errorf("the account rows are %q, want %q", got, want)
	}
}

// TestProviderRowsEnded: an ended row reads "subscription not active" in
// yellow, both as a lane's single row and as one account row among others.
func TestProviderRowsEnded(t *testing.T) {
	hasYellow := func(parts []part, text string) bool {
		for _, p := range parts {
			if p.text == text && p.sgr == yellow {
				return true
			}
		}
		return false
	}
	endedText := "subscription not active"

	single := providerRows([]board.Provider{{Model: "kenari/m", Lane: "kenari"}},
		[]quota.Line{quota.FailedLine("kenari", "", "not-subscribed")}, wideNow())
	if len(single) != 1 || plainText(single[0].state) != endedText || !hasYellow(single[0].state, endedText) {
		t.Errorf("single row state = %q, want %q in yellow", plainText(single[0].state), endedText)
	}

	usage := []quota.Line{
		{Lane: "openai", Account: "A", Window: "5h", UsedPct: 54, HasUsedPct: true},
		quota.FailedLine("openai", "B", "not-subscribed"),
	}
	rows := providerRows([]board.Provider{{Model: "openai/gpt-6.1-sol", Lane: "openai"}}, usage, wideNow())
	if len(rows) != 1 || len(rows[0].accounts) != 2 {
		t.Fatalf("account rows = %+v, want two accounts", rows)
	}
	byName := map[string]accountRow{}
	for _, a := range rows[0].accounts {
		byName[a.name] = a
	}
	if got := plainText(byName["A"].state); got != "54% 5h" {
		t.Errorf("account A state = %q, want 54%% 5h", got)
	}
	if got := plainText(byName["B"].state); got != endedText || !hasYellow(byName["B"].state, endedText) {
		t.Errorf("account B state = %q, want %q in yellow", got, endedText)
	}
}
