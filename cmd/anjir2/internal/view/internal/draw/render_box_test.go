package draw

import (
	"strings"
	"testing"
)

// The plain rows below are the approved mockup's box rows, copied with the
// extractor named above each frame. The extractor prints "<width>|<row>|", so
// the golden is the row text between the bars.

// Main.dc.html, 110 wide:
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I ../rows.py Main.dc.html | sed -n '4p;10p;12p;23p;25p;28p;30p'
const (
	mainNeedsTop = "╭─ ! needs you ─ 1 stop · 0 decisions · 0 odd output ────────────────────────────────────────────────────────╮"
	mainBoxFoot  = "╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯"
	mainTickets  = "╭─ tickets · 2 open ─────────────────────────────────────────────────────────────────────────────────────────╮"
	mainPairTop  = "╭─ seats · who works ────────────────────────────────╮  ╭─ providers · quota and errors ─────────────────────╮"
	mainPairRow  = "│ ○ architect      claude opus-5-5     idle          │  │ ✗ zai/glm-5.3        blocked since 05:17 · 1308    │"
	mainPairFoot = "╰────────────────────────────────────────────────────╯  ╰────────────────────────────────────────────────────╯"
	mainLanded   = "╭─ landed · 7 today, newest first ───────────────────────────────────────────────────────────────────────────╮"
)

// Idle.dc.html, 110 wide:
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I ../rows.py Idle.dc.html | sed -n '4p'
const (
	idleNowTop = "╭─ now ──────────────────────────────────────────────────────────────────────────────────────────────────────╮"
)

// Busy.dc.html, 110 wide:
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I ../rows.py Busy.dc.html | sed -n '19p;43p'
const (
	busyHeadsUpTop = "╭─ heads-up ─ nothing to do yet, watch ──────────────────────────────────────────────────────────────────────╮"
	busyPairTop    = "╭─ seats ────────────────────────────────────────────────────────────╮  ╭─ providers ────────────────────────╮"
)

// Narrow.dc.html, 60 wide:
//
//	cd ~/work/anjir2-bootstrap/mockup-D628/project && python3 -I ../rows.py Narrow.dc.html | sed -n '5p;14p;16p;29p;30p;35p'
const (
	narrowNeedsTop   = "╭─ ! needs you ─ 1 stop ───────────────────────────────────╮"
	narrowNeedsFoot  = "╰──────────────────────────────────────────────────────────╯"
	narrowTicketsTop = "╭─ tickets · 2 open ───────────────────────────────────────╮"
	narrowSeatsTop   = "╭─ seats ──────────────────────────────────────────────────╮"
	narrowSeatRow    = "│ ● manager       opus-5-5         working                 │"
	narrowProvTop    = "╭─ providers ──────────────────────────────────────────────╮"
)

func TestBoxRowsMatchMockup(t *testing.T) {
	cases := []struct {
		name  string
		got   row
		width int
		want  string
	}{
		{
			"Main needs top",
			boxTop([]part{{"! needs you", bold}, {" ─ 1 stop · 0 decisions · 0 odd output", dim}}, 110, red),
			110, mainNeedsTop,
		},
		{"Main needs foot", boxBottom(110, red), 110, mainBoxFoot},
		{"Main tickets top", boxTop([]part{{"tickets · 2 open", bold}}, 110, dim), 110, mainTickets},
		{"Main landed top", boxTop([]part{{"landed · 7 today, newest first", bold}}, 110, dim), 110, mainLanded},
		{"Idle now top", boxTop([]part{{"now", bold}}, 110, green), 110, idleNowTop},
		{"Busy heads-up top", boxTop([]part{{"heads-up ─ nothing to do yet, watch", bold}}, 110, yellow), 110, busyHeadsUpTop},
		{
			"Narrow needs top",
			boxTop([]part{{"! needs you", bold}, {" ─ 1 stop", dim}}, 60, red),
			60, narrowNeedsTop,
		},
		{"Narrow needs foot", boxBottom(60, red), 60, narrowNeedsFoot},
		{"Narrow tickets top", boxTop([]part{{"tickets · 2 open", bold}}, 60, dim), 60, narrowTicketsTop},
		{"Narrow seats top", boxTop([]part{{"seats", bold}}, 60, dim), 60, narrowSeatsTop},
		{"Narrow seats row", boxRow([]part{{"● manager       opus-5-5         working", ""}}, 60, dim), 60, narrowSeatRow},
		{"Narrow providers top", boxTop([]part{{"providers", bold}}, 60, dim), 60, narrowProvTop},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text := plainText(c.got.parts)
			if text != c.want {
				t.Errorf("row = %q\nwant %q", text, c.want)
			}
			if got := Cells(text); got != c.width {
				t.Errorf("row is %d cells wide, want %d", got, c.width)
			}
		})
	}
}

func TestBoxPairMatchesMockup(t *testing.T) {
	seat := boxRow([]part{{"○ architect      claude opus-5-5     idle", ""}}, 54, dim)
	prov := boxRow([]part{{"✗ zai/glm-5.3        blocked since 05:17 · 1308", ""}}, 54, dim)
	pair := boxPair(
		[]row{boxTop([]part{{"seats · who works", bold}}, 54, dim), seat, boxBottom(54, dim)},
		[]row{boxTop([]part{{"providers · quota and errors", bold}}, 54, dim), prov, boxBottom(54, dim)},
		54, 110,
	)
	want := []string{mainPairTop, mainPairRow, mainPairFoot}
	if len(pair) != len(want) {
		t.Fatalf("pair has %d rows, want %d", len(pair), len(want))
	}
	for i, w := range want {
		if got := plainText(pair[i].parts); got != w {
			t.Errorf("row %d = %q\nwant %q", i, got, w)
		}
	}

	busy := boxPair(
		[]row{boxTop([]part{{"seats", bold}}, 70, dim)},
		[]row{boxTop([]part{{"providers", bold}}, 38, dim)},
		70, 110,
	)
	if len(busy) != 1 {
		t.Fatalf("busy pair has %d rows, want 1", len(busy))
	}
	if got := plainText(busy[0].parts); got != busyPairTop {
		t.Errorf("busy pair = %q\nwant %q", got, busyPairTop)
	}
}

func TestBoxCutsByCells(t *testing.T) {
	wide := strings.Repeat("x", 100)

	top := boxTop([]part{{wide, ""}}, 20, "")
	if got := plainText(top.parts); got != "╭─ "+strings.Repeat("x", 14)+"… ╮" {
		t.Errorf("cut title = %q", got)
	}
	if got := Cells(plainText(top.parts)); got != 20 {
		t.Errorf("cut title is %d cells wide, want 20", got)
	}

	content := boxRow([]part{{wide, ""}}, 20, "")
	if got := plainText(content.parts); got != "│ "+strings.Repeat("x", 15)+"… │" {
		t.Errorf("cut content = %q", got)
	}
	if got := Cells(plainText(content.parts)); got != 20 {
		t.Errorf("cut content is %d cells wide, want 20", got)
	}

	// A wide emoji is never cut in half: with six cells of room, two fit and
	// the ellipsis takes the fifth, leaving one blank of padding.
	emoji := boxRow([]part{{"📦📦📦📦📦", ""}}, 10, "")
	if got := plainText(emoji.parts); got != "│ 📦📦…  │" {
		t.Errorf("cut emoji = %q", got)
	}
	if got := Cells(plainText(emoji.parts)); got != 10 {
		t.Errorf("cut emoji row is %d cells wide, want 10", got)
	}
	for _, r := range plainText(emoji.parts) {
		if r == '\uFFFD' {
			t.Errorf("cut emoji left a broken rune in %q", plainText(emoji.parts))
		}
	}
}

func TestCutPartsEll(t *testing.T) {
	t.Run("exact-fill-then-overflow", func(t *testing.T) {
		// The first piece fills the width exactly, so the cut has no cell of
		// its own: without the fix the row reads "abc" and the dropped "de"
		// is invisible.
		got := plainText(cutPartsEll([]part{{"abc", ""}, {"de", ""}}, 3))
		if got != "ab…" {
			t.Errorf("cut = %q, want %q", got, "ab…")
		}
		if cells := Cells(got); cells != 3 {
			t.Errorf("cut is %d cells wide, want 3", cells)
		}
	})

	t.Run("wide-rune-at-cut", func(t *testing.T) {
		// A two-cell rune that holds the last kept cell goes whole: the row
		// never exceeds the width, never splits a rune and still ends in "…".
		cases := []struct {
			name  string
			parts []part
			width int
			want  string
		}{
			{"after-the-fill", []part{{"a📦", ""}, {"x", ""}}, 3, "a…"},
			{"in-the-last-piece", []part{{"ab", ""}, {"📦", ""}}, 3, "ab…"},
		}
		for _, c := range cases {
			t.Run(c.name, func(t *testing.T) {
				got := plainText(cutPartsEll(c.parts, c.width))
				if got != c.want {
					t.Errorf("cut = %q, want %q", got, c.want)
				}
				if cells := Cells(got); cells > c.width {
					t.Errorf("cut is %d cells wide, want at most %d", cells, c.width)
				}
				if !strings.HasSuffix(got, "…") {
					t.Errorf("cut %q does not end in an ellipsis", got)
				}
				if strings.ContainsRune(got, '\uFFFD') {
					t.Errorf("cut %q holds a broken rune", got)
				}
			})
		}
	})
}

func TestBoxColor(t *testing.T) {
	r := boxTop([]part{{"! needs you", bold}, {" ─ 1 stop", dim}}, 40, red)
	if len(r.parts) < 3 {
		t.Fatalf("box top has %d parts, want the border and the title", len(r.parts))
	}
	if r.parts[0].sgr != red {
		t.Errorf("border sgr = %q, want %q", r.parts[0].sgr, red)
	}
	if r.parts[1].sgr != bold {
		t.Errorf("title name sgr = %q, want %q", r.parts[1].sgr, bold)
	}
	if r.parts[2].sgr != dim {
		t.Errorf("title detail sgr = %q, want %q", r.parts[2].sgr, dim)
	}
	for _, i := range []int{3, 4, 5} {
		if r.parts[i].sgr != red {
			t.Errorf("border part %d sgr = %q, want %q", i, r.parts[i].sgr, red)
		}
	}

	plain := fit(r.parts, 40, false)
	if plain != plainText(r.parts) {
		t.Errorf("plain row = %q, want %q", plain, plainText(r.parts))
	}
	if strings.ContainsRune(plain, '\x1b') {
		t.Errorf("plain row holds an escape: %q", plain)
	}
	colored := fit(r.parts, 40, true)
	if !strings.Contains(colored, red+"╭─ "+reset) {
		t.Errorf("colored row has no colored border: %q", colored)
	}
	if !strings.Contains(colored, bold+"! needs you"+reset) {
		t.Errorf("colored row has no bold title: %q", colored)
	}
}
