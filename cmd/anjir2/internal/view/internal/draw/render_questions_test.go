package draw

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRenderShowsQuestionsSection: the open decisions are items of the needs-you
// box, with the question and the answer command; no frame draws the old
// "Questions waiting for the user" heading. A board whose only needs item is a
// stopped task draws no decision item.
func TestRenderShowsQuestionsSection(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, now := fixture()
	// fixture()'s stopped T-4 draws the box; its title carries no count of
	// decisions.
	out := Render(s, 80, 40, now, false)
	title := slices.IndexFunc(strings.Split(out, "\n"), func(l string) bool { return strings.HasPrefix(l, "╭─ ! needs you") })
	if title < 0 || strings.Contains(strings.Split(out, "\n")[title], "decision") {
		t.Errorf("the stop-only frame draws a decision item:\n%s", out)
	}
	s.Questions = []string{"D-3 log in to the portal", "D-5 second"}
	out = Render(s, 80, 40, now, false)
	for _, want := range []string{
		"! needs you ─ 2 decisions · 1 stop",
		"? D-3",
		"log in to the portal",
		`anjir2 decision answer D-3 "<answer>" --by user`,
		"? D-5",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("frame lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Questions waiting for the user") {
		t.Errorf("frame draws the old questions section:\n%s", out)
	}
}
