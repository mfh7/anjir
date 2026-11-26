package draw

import (
	"strings"
	"testing"
	"time"
)

// TestWideHeaderLogo: the first row of a wide frame and the first header line of
// a narrow one start with the bear, a blank and the six letters of "AnjiR!",
// each letter in its own colour (D-846, D-57); the left group is cut from its
// right end, so the repository, the branch and the sha go before the logo.
func TestWideHeaderLogo(t *testing.T) {
	now := wideNow()
	s := wideSnapAt("96ad306", 7*time.Second, now)
	logo := "\x1b[1;33mʕ•ᴥ•ʔ\x1b[0m "
	for _, l := range logoLetters {
		logo += l.sgr + l.ch + "\x1b[0m"
	}
	repo := "\x1b[1m anjir2\x1b[0m"

	wide := strings.Split(Render(s, 110, 37, now, true), "\n")[0]
	if !strings.HasPrefix(wide, logo+repo) {
		t.Errorf("wide header\n got: %q\nwant prefix: %q", wide, logo+repo)
	}
	narrow := fit(narrowHeaderRows(s, 60, now)[0].parts, 60, true)
	if !strings.HasPrefix(narrow, logo+repo) {
		t.Errorf("narrow header line 1\n got: %q\nwant prefix: %q", narrow, logo+repo)
	}

	// A narrow line cuts the repository, the branch and the sha; the logo stays
	// whole until the line is too short for it.
	for _, c := range []struct {
		width int
		want  string
	}{
		{30, "ʕ•ᴥ•ʔ AnjiR! anjir2  …   05:41"},
		{24, "ʕ•ᴥ•ʔ AnjiR! an…   05:41"},
		{21, "ʕ•ᴥ•ʔ AnjiR!…   05:41"},
	} {
		line := plainRow(narrowHeaderRows(s, c.width, now)[0])
		if line != c.want {
			t.Errorf("%d cells\n got: %q\nwant: %q", c.width, line, c.want)
		}
	}

	// A left group wider than the line is cut with "…" after the logo.
	long := wideSnapAt("96ad306", 7*time.Second, now)
	long.Repo = "/x/" + strings.Repeat("r", 100)
	want := "ʕ•ᴥ•ʔ AnjiR! " + strings.Repeat("r", 31) + "…   🐕 7s   05:41"
	if got := wideHeader(long, 61, 24, now); got != want {
		t.Errorf("61 cells, long left group\n got: %q\nwant: %q", got, want)
	}
}
