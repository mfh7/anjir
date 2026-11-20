package draw

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderShowsQuestionsSection(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, now := fixture()
	if strings.Contains(Render(s, 80, 40, now, false), "Questions waiting") {
		t.Fatal("section shown with no question")
	}
	s.Questions = []string{"D-3 log in to the portal", "D-5 second"}
	out := Render(s, 80, 40, now, false)
	for _, want := range []string{"Questions waiting for the user", "D-3 log in to the portal", "D-5 second"} {
		if !strings.Contains(out, want) {
			t.Errorf("frame lacks %q:\n%s", want, out)
		}
	}
}
