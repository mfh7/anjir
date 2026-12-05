package layout

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// TestLayoutKeyAccountLabel: lines without an account are labelled with the
// lane alone (D-1998).
func TestLayoutKeyAccountLabel(t *testing.T) {
	lines := []quota.Line{
		pct("kenari", "", "1mo", 7.8, at(25, 18), "api", "ok"),
		{Lane: "zai", Window: "5h", Used: 120, Limit: 1000, HasUsed: true,
			Resets: at(25, 18), Source: "api", State: "ok"},
	}
	got := Frame(Input{Lines: lines, Width: 100, Now: now})
	for _, want := range []string{"\nKenari  updated 14:08:26  ok\n", "\nGLM  ok\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("frame lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, " pi") {
		t.Errorf("frame names the pi harness:\n%s", got)
	}
}
