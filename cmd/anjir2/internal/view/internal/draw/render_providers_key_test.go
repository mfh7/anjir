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
