package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The narrow needs-you boxes come from the D-628 mockup's Narrow and BusyNarrow
// frames through the same command as the wide ones; it and its derivations are
// quoted above mainNeedsGolden in render_needs_box_test.go.
var (
	narrowNeedsGolden = []string{
		`╭─ ! needs you ─ 1 stop ───────────────────────────────────╮`,
		`│ ■ T-571                          stopped 05:39 at review │`,
		`│   LANDMODE L4b1 "board ready row" · 30m13                │`,
		`│   why   user USR-2498: no board UI change from words     │`,
		`│         only; mockup first, execute only after the user  │`,
		`│         approves the mockup                              │`,
		`│   cause outside · worktree kept                          │`,
		`│   next  anjir2 continue T-571  at review                 │`,
		`│         anjir2 close T-571     ends it                   │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	busyNarrowNeedsGolden = []string{
		`╭─ ! needs you ─ 1 decision · 2 stops ─────────────────────╮`,
		`│ ? D-614  decision                                 3m ago │`,
		`│   T-566 DEGEN1a (836 changed lines > the 600 GLM cap,    │`,
		`│   Sol out): how is it reviewed and landed?               │`,
		`│   anjir2 decision answer D-614 "…" --by user             │`,
		`│                                                          │`,
		`│ ■ T-566                                stopped at review │`,
		`│   DEGEN1a "odd detection" · outside · 22m08              │`,
		`│   why   provider error: "The ChatGPT user has reached    │`,
		`│         their Subscription Sharing usage limit. Ask the  │`,
		`│         use"; no reviewer lane left                      │`,
		`│   next  anjir2 continue T-566  at review                 │`,
		`│         anjir2 close T-566     ends it                   │`,
		`│                                                          │`,
		`│ ✗ T-565                                    apply stopped │`,
		`│   LANDMODE L4a2c1 "apply crash safety"                   │`,
		`│   why   apply refused: git apply found conflicts in      │`,
		`│         internal/flow/continue.go; nothing was written   │`,
		`│   next  anjir2 show T-565 then continue/close            │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// TestNarrowNeedsBoxMatchesMockup: the needs-you box at 60 columns is the
// mockup's narrow box, byte for byte, row count included.
func TestNarrowNeedsBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		now    time.Time
		golden []string
	}{
		{"Narrow", needsMainSnap(), wideNow(), narrowNeedsGolden},
		{"BusyNarrow", needsBusySnap(), busyNow(), busyNarrowNeedsGolden},
	}
	for _, tc := range cases {
		got := plainBox(needsBox(tc.snap, 60, tc.now))
		if len(got) != len(tc.golden) {
			t.Fatalf("%s: the box has %d rows, want %d:\n%s",
				tc.name, len(got), len(tc.golden), strings.Join(got, "\n"))
		}
		if !slices.Equal(got, tc.golden) {
			t.Errorf("%s: box rows differ\n got:\n%s\nwant:\n%s",
				tc.name, strings.Join(got, "\n"), strings.Join(tc.golden, "\n"))
		}
	}
}

// TestNarrowNeedsBoxForms: the four narrow task forms and their missing parts. A
// stop `anjir2 stop` wrote keeps a cause row, a flow stop's cause sits in the
// title row, an api-block task draws no command, and a failed land draws the one
// show row.
func TestNarrowNeedsBoxForms(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name  string
		stop  board.Stop
		land  bool // the land stage failed; else the review did
		stage bool // a stage failed at all
		total bool // the ledger knows the creation time, so the total is 1m00
		head  string
		rows  []string
	}{
		{
			"user form with every value",
			board.Stop{
				Why: "user USR-2498: mockup first", From: "stop", At: now.Add(-2 * time.Minute),
				Cause: "outside", WorktreeKept: true, Tip: "9e9c7cbc", TipStage: "tested",
			},
			false, true, true,
			"stopped 05:39 at review",
			[]string{
				"  a stopped task · 1m00",
				"  why   user USR-2498: mockup first",
				"  cause outside · worktree kept",
				"  next  anjir2 continue T-1  at review",
				"        anjir2 close T-1     ends it",
			},
		},
		{
			"user form without values",
			board.Stop{From: "stop"},
			false, false, false,
			"stopped",
			[]string{
				"  a stopped task",
				"  cause not set",
				"  next  anjir2 continue T-1",
				"        anjir2 close T-1     ends it",
			},
		},
		{
			"flow form with a cause",
			board.Stop{Why: "no reviewer lane left", From: "escalate", Cause: "outside"},
			false, true, true,
			"stopped at review",
			[]string{
				"  a stopped task · outside · 1m00",
				"  why   no reviewer lane left",
				"  next  anjir2 continue T-1  at review",
				"        anjir2 close T-1     ends it",
			},
		},
		{
			"flow form without a cause",
			board.Stop{Why: "the worker went away", From: "escalate"},
			false, true, true,
			"stopped at review",
			[]string{
				"  a stopped task · 1m00",
				"  why   the worker went away",
				"  next  anjir2 continue T-1  at review",
				"        anjir2 close T-1     ends it",
			},
		},
		{
			"api form",
			board.Stop{Why: "api error: provider 1308", From: "api-block"},
			false, true, true,
			"api error at review",
			[]string{
				"  a stopped task · 1m00",
				"  why   api error: provider 1308",
			},
		},
		{
			"api form without a failed stage",
			board.Stop{Why: "api error: provider 1308", From: "api-block"},
			false, false, true,
			"api error",
			[]string{
				"  a stopped task · 1m00",
				"  why   api error: provider 1308",
			},
		},
		{
			"apply form with a refusal",
			board.Stop{Why: "apply refused: git apply found conflicts in x.go; nothing was written", From: "escalate"},
			true, true, true,
			"apply stopped",
			[]string{
				"  a stopped task",
				"  why   apply refused: git apply found conflicts in",
				"        x.go; nothing was written",
				"  next  anjir2 show T-1 then continue/close",
			},
		},
		{
			"apply form without a refusal",
			board.Stop{Why: "the apply broke", From: "escalate"},
			true, true, true,
			"apply stopped",
			[]string{
				"  a stopped task",
				"  why   the apply broke",
				"  next  anjir2 show T-1 then continue/close",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			it := board.Item{
				ID: "T-1", Title: "a stopped task", Status: "stopped", Stop: tc.stop,
				Line: board.Line{Kind: "escalate", Text: "[cause: outside] review: blocking"},
			}
			if tc.total {
				it.Created, it.Finished = now.Add(-time.Minute), now
			}
			switch {
			case tc.land:
				it.Stages = []board.Stage{
					{Name: "review", State: board.StateDone},
					{Name: "land", State: board.StateFailed},
				}
			case tc.stage:
				it.Stages = []board.Stage{{Name: "review", State: board.StateFailed, Start: now.Add(-time.Minute)}}
			}
			box := needsBox(needsTaskSnap(it), 60, now)
			if len(box) != len(tc.rows)+3 {
				t.Fatalf("the box has %d rows, want %d:\n%s",
					len(box), len(tc.rows)+3, strings.Join(plainBox(box), "\n"))
			}
			head := needsBoxText(t, box[1])
			glyph, _ := rowGlyph(it)
			if !strings.HasPrefix(head, glyph+" "+it.ID) || !strings.HasSuffix(head, tc.head) ||
				strings.Contains(head, it.Title) {
				t.Errorf("head = %q, want %q, ending %q and holding no title", head, glyph+" "+it.ID, tc.head)
			}
			for i, want := range tc.rows {
				if got := needsBoxText(t, box[i+2]); got != want {
					t.Errorf("row %d = %q\nwant %q", i+2, got, want)
				}
			}
		})
	}
}

// TestNarrowNeedsBoxWidths: every row of the narrow box is exactly its width in
// cells from 12 to 60, whatever the titles hold, and 60 is where the form
// switches: the head keeps its title at 61 but not at 60.
func TestNarrowNeedsBoxWidths(t *testing.T) {
	now := wideNow()
	emoji := board.Snapshot{
		Questions: []string{`D-614 監視ボードの準備はどうやって確認しますか? (836 changed lines > the 600 GLM cap, Sol out): how is it reviewed and landed?`},
		Asked:     []time.Time{now.Add(-3 * time.Minute)},
		Groups: []board.Group{{Name: board.GroupNeeds, Items: []board.Item{
			{
				ID: "T-571", Title: `📦📦 board ready row 📦📦`, Status: "stopped",
				Created: now.Add(-time.Minute), Finished: now,
				Stages: []board.Stage{{Name: "review", State: board.StateFailed}},
				Stop:   board.Stop{Why: "監視ボードの準備 📦📦 " + strings.Repeat("長い理由 ", 20), From: "escalate"},
			},
			{
				ID: "T-572", Title: `監視ボードの準備と確認`, Status: "stopped",
				Created: now.Add(-2 * time.Minute), Finished: now,
				Stop: board.Stop{From: "stop", Cause: "outside", WorktreeKept: true},
			},
		}}},
	}
	snaps := []struct {
		name string
		snap board.Snapshot
		now  time.Time
	}{
		{"Busy", needsBusySnap(), busyNow()},
		{"Main", needsMainSnap(), wideNow()},
		{"emoji", emoji, now},
	}
	for _, tc := range snaps {
		for width := 12; width <= 60; width++ {
			box := needsBox(tc.snap, width, tc.now)
			if len(box) == 0 {
				t.Fatalf("%s at %d: the box is empty", tc.name, width)
			}
			for i, r := range box {
				text := plainText(r.parts)
				if got := Cells(text); got != width {
					t.Errorf("%s at %d: row %d is %d cells: %q", tc.name, width, i, got, text)
				}
				if strings.ContainsRune(text, '\uFFFD') {
					t.Errorf("%s at %d: row %d holds a broken rune: %q", tc.name, width, i, text)
				}
			}
		}
	}

	// The switch's boundary: the decision's title and the task's title are in the
	// head at 61 and out of it at 60.
	decisionHead := func(width int) string {
		return plainText(needsBox(needsBusySnap(), width, busyNow())[1].parts)
	}
	if strings.Contains(decisionHead(60), "decision waits for you") {
		t.Errorf("at 60 the decision head holds the wide title: %q", decisionHead(60))
	}
	if !strings.Contains(decisionHead(61), "decision waits for you") {
		t.Errorf("at 61 the decision head holds no wide title: %q", decisionHead(61))
	}
	taskHead := func(width int) string {
		it := board.Item{ID: "T-1", Title: "a stopped task", Status: "stopped", Stop: board.Stop{From: "stop"}}
		return plainText(needsBox(needsTaskSnap(it), width, wideNow())[1].parts)
	}
	if strings.Contains(taskHead(60), "a stopped task") {
		t.Errorf("at 60 the task head holds the title: %q", taskHead(60))
	}
	if !strings.Contains(taskHead(61), "a stopped task") {
		t.Errorf("at 61 the task head holds no title: %q", taskHead(61))
	}
}

// TestNarrowNeedsBoxColor: every narrow part keeps its style, and colour never
// changes the text of a row.
func TestNarrowNeedsBoxColor(t *testing.T) {
	box := needsBox(needsBusySnap(), 60, busyNow())

	// The title is bold red, its count red, and both borders red.
	if !hasPart(box[0].parts, "! needs you", ticketRed) ||
		!hasPart(box[0].parts, " ─ 1 decision · 2 stops", red) ||
		!hasPart(box[0].parts, "╭─ ", red) {
		t.Errorf("the top row keeps no styles: %q", box[0].parts)
	}
	if bottom := box[len(box)-1].parts; len(bottom) != 1 || bottom[0].sgr != red {
		t.Errorf("the bottom border is not red: %q", bottom)
	}

	// The decision: the glyph and id bold red, the short title bold, the age dim
	// and the answer command cyan.
	for _, w := range []struct{ row, text, sgr string }{
		{"? D-614", "? D-614", ticketRed},
		{"? D-614", "  decision", bold},
		{"? D-614", "3m ago", dim},
		{"anjir2 decision answer", `anjir2 decision answer D-614 "…" --by user`, ticketCyan},
		{"stopped at review", "stopped at review", ticketRed},
		{`DEGEN1a "odd detection"`, `DEGEN1a "odd detection"`, bold},
		{`DEGEN1a "odd detection"`, " · outside · 22m08", dim},
		{"provider error", "  why   ", dim},
		{"anjir2 continue T-566", "  next  ", dim},
		{"anjir2 continue T-566", "anjir2 continue T-566", ticketCyan},
		{"anjir2 continue T-566", "  at review", dim},
		{"anjir2 close T-566", "anjir2 close T-566", ticketCyan},
		{"anjir2 close T-566", "     ends it", dim},
		{"apply stopped", "apply stopped", ticketRed},
		{"anjir2 show T-565", "anjir2 show T-565", ticketCyan},
		{"anjir2 show T-565", " then continue/close", dim},
	} {
		if r := needsRowWith(t, box, w.row); !hasPart(r.parts, w.text, w.sgr) {
			t.Errorf("the row with %q has no %q in %q: %q", w.row, w.text, w.sgr, r.parts)
		}
	}

	// The user form: the clock in the red phrase, the title bold with its total
	// dim, the cause yellow, the label and the kept worktree dim.
	main := needsBox(needsMainSnap(), 60, wideNow())
	for _, w := range []struct{ row, text, sgr string }{
		{"stopped 05:39", "stopped 05:39 at review", ticketRed},
		{`LANDMODE L4b1 "board ready row"`, `LANDMODE L4b1 "board ready row"`, bold},
		{`LANDMODE L4b1 "board ready row"`, " · 30m13", dim},
		{"  cause ", "  cause ", dim},
		{"  cause ", "outside", yellow},
		{"  cause ", " · worktree kept", dim},
	} {
		if r := needsRowWith(t, main, w.row); !hasPart(r.parts, w.text, w.sgr) {
			t.Errorf("the row with %q has no %q in %q: %q", w.row, w.text, w.sgr, r.parts)
		}
	}

	// Colour never changes the text of a row.
	for _, b := range [][]row{box, main} {
		for i, r := range b {
			plain := plainText(r.parts)
			if got := sgrRE.ReplaceAllString(fit(r.parts, 60, true), ""); got != plain {
				t.Errorf("row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
			}
		}
	}
}
