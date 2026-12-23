package draw

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The needs-you box goldens come from the D-628 mockup's Main and Busy frames,
// through one command (run 2026-11-23), which makes every box golden of BL4:
//
//	cd <D-628 mockup project dir> && python3 -I -c "
//	import subprocess
//	R=lambda f:[l[4:-1] for l in subprocess.run(['python3','-I','../rows.py',f+'.dc.html'],capture_output=True,text=True).stdout.splitlines()]
//	top=lambda t,w:'╭─ '+t+' '+'─'*(w-5-len(t))+'╮'
//	box=lambda c,w:'│ '+c.ljust(w-4)+' │'
//	def wrap(t,n):
//	 o=[];c=''
//	 for x in t.split(' '):
//	  if c and len(c)+1+len(x)>n: o.append(c);c=x
//	  else: c=(c+' '+x) if c else x
//	 return o+[c]
//	M,B,N,BN=R('Main'),R('Busy'),R('Narrow'),R('BusyNarrow')
//	m=M[3:10];m[0]=top('! needs you ─ 1 stop',110)
//	b=B[3:17];b[1]=b[1].replace('asked by architect · ',' '*21);b[8]=box('  next  anjir2 continue T-566  picks it up at review      anjir2 close T-566  ends it',110)
//	n=N[4:14]
//	w=wrap('provider error: \"The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use\"; no reviewer lane left',48)
//	bn=BN[4:23];bn[0]=top('! needs you ─ 1 decision · 2 stops',60);bn[1]=bn[1].replace('architect · ',' '*12)
//	bn=bn[:8]+[box('  why   '+w[0],60)]+[box(' '*8+x,60) for x in w[1:]]+[box('  next  anjir2 continue T-566  at review',60),box('        anjir2 close T-566     ends it',60)]+bn[12:]
//	h=B[18:23];h[2]=box(h[2][2:-2].replace(' for 5 min','').replace(', no key sent*','').rstrip(),110)
//	hn=BN[23:30];hn[2]=box(hn[2][2:-2].replace('stops','stops it').rstrip(),60);hn[3]=box(hn[3][2:-2].replace('O3 frozen 5 min · notice only*','O3 frozen behind a timer · notice only').rstrip(),60)
//	for k,L in (('mainNeedsGolden',m),('busyNeedsGolden',b),('narrowNeedsGolden',n),('busyNarrowNeedsGolden',bn),('busyHeadsUpGolden',h),('busyNarrowHeadsUpGolden',hn)):
//	 print(k);[print('    '+repr(x)) for x in L]
//	"
//
// The two wide boxes below are its first two groups; the narrow ones belong to
// BL4b2 and the heads-up ones to BL4c. Its derivations are the architect's
// answers Q3-Q13: the title carries the non-zero counts, no asker is drawn (no
// ledger field holds one), T-566's "waits for D-614" is a BL7d item, and a stop
// keeps its own words at every width.
var (
	mainNeedsGolden = []string{
		`╭─ ! needs you ─ 1 stop ─────────────────────────────────────────────────────────────────────────────────────╮`,
		`│ ■ T-571  LANDMODE L4b1 "board ready row"                             stopped 05:39 at review · after 30m13 │`,
		`│   why   user USR-2498: no board UI change from words only; mockup first, execute only after the user       │`,
		`│         approves the mockup                                                                                │`,
		`│   cause outside (stopped from outside the flow) · worktree kept · tip 9e9c7cb tested ✓                     │`,
		`│   next  anjir2 continue T-571  picks it up at review      anjir2 close T-571  ends it                      │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	busyNeedsGolden = []string{
		`╭─ ! needs you ─ 1 decision · 2 stops ───────────────────────────────────────────────────────────────────────╮`,
		`│ ? D-614  decision waits for you                                                                     3m ago │`,
		`│         T-566 DEGEN1a (836 changed lines > the 600 GLM cap, Sol out): how is it reviewed and landed?       │`,
		`│   answer anjir2 decision answer D-614 "<answer>" --by user                                                 │`,
		`│                                                                                                            │`,
		`│ ■ T-566  DEGEN1a "odd detection"                                 stopped at review · cause outside · 22m08 │`,
		`│   why   provider error: "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the      │`,
		`│         use"; no reviewer lane left                                                                        │`,
		`│   next  anjir2 continue T-566  picks it up at review      anjir2 close T-566  ends it                      │`,
		`│                                                                                                            │`,
		`│ ✗ T-565  LANDMODE L4a2c1 "apply crash safety"                      apply stopped · main checkout untouched │`,
		`│   why   apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written         │`,
		`│   next  anjir2 show T-565  read the conflict, then continue or close                                       │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
)

// needsMainSnap is the Main frame's board with the stop data the ledger holds for
// T-571: its stop event 6186, cause 6187, escalate 6188 and checkpoint 6165. Why
// is the 6186 line with its "stop (outside): SIGTERM to client pid 80902: "
// prefix stripped.
func needsMainSnap() board.Snapshot {
	s := mainTicketsSnap()
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			it := &s.Groups[gi].Items[i]
			if it.ID == "T-571" {
				it.Stop = board.Stop{
					Why:          `user USR-2498: no board UI change from words only; mockup first, execute only after the user approves the mockup`,
					From:         "stop",
					At:           time.Date(2026, 11, 22, 5, 39, 0, 0, wideZone()),
					Cause:        "outside",
					WorktreeKept: true,
					Tip:          "9e9c7cbc",
					TipStage:     "tested",
				}
			}
		}
	}
	return s
}

// needsBusySnap is the Busy frame's board with its open decision D-614 (asked 3m
// before the frame) and the stop data of its two stopped tasks: T-566's escalate
// line 6092, cut by G1's rule, and T-565's apply refusal.
func needsBusySnap() board.Snapshot {
	s := busyDetailSnap()
	s.Questions = []string{`D-614 T-566 DEGEN1a (836 changed lines > the 600 GLM cap, Sol out): how is it reviewed and landed?`}
	s.Asked = []time.Time{busyNow().Add(-3 * time.Minute)}
	for gi := range s.Groups {
		for i := range s.Groups[gi].Items {
			it := &s.Groups[gi].Items[i]
			switch it.ID {
			case "T-566":
				it.Stop = board.Stop{
					Why:          `provider error: "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"; no reviewer lane left`,
					From:         "escalate",
					Cause:        "outside",
					WorktreeKept: true,
				}
			case "T-565":
				it.Stop = board.Stop{
					Why:  "apply refused: git apply found conflicts in internal/flow/continue.go; nothing was written",
					From: "escalate",
				}
			}
		}
	}
	return s
}

// needsTaskSnap is a board whose only task is in NEEDS YOU.
func needsTaskSnap(it board.Item) board.Snapshot {
	return board.Snapshot{Groups: []board.Group{{Name: board.GroupNeeds, Items: []board.Item{it}}}}
}

// needsBoxText is a box row's content with its borders and its padding left out.
func needsBoxText(t *testing.T, r row) string {
	t.Helper()
	inner, ok := strings.CutPrefix(plainText(r.parts), "│ ")
	if !ok {
		t.Fatalf("row %q is not a box row", plainText(r.parts))
	}
	inner, ok = strings.CutSuffix(inner, " │")
	if !ok {
		t.Fatalf("row %q does not close its box", plainText(r.parts))
	}
	return strings.TrimRight(inner, " ")
}

// needsRowWith is the first row of box whose text holds want.
func needsRowWith(t *testing.T, box []row, want string) row {
	t.Helper()
	for _, r := range box {
		if strings.Contains(plainText(r.parts), want) {
			return r
		}
	}
	t.Fatalf("no row holds %q:\n%s", want, strings.Join(plainBox(box), "\n"))
	return row{}
}

// TestNeedsBoxMatchesMockup: the whole needs-you box at 110 columns is the
// mockup's box, byte for byte, row count included.
func TestNeedsBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name   string
		snap   board.Snapshot
		now    time.Time
		golden []string
	}{
		{"Main", needsMainSnap(), wideNow(), mainNeedsGolden},
		{"Busy", needsBusySnap(), busyNow(), busyNeedsGolden},
	}
	for _, tc := range cases {
		got := plainBox(needsBox(tc.snap, 110, tc.now))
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

// TestNeedsBoxForms: the four task forms and their rows. A stop `anjir2 stop`
// wrote shows its clock and a cause row, a stop the flow wrote puts the cause in
// the head, an api-block task draws no command, and a failed land draws the show
// command, naming the conflict only when the apply refused one.
func TestNeedsBoxForms(t *testing.T) {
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
			"stopped 05:39 at review · after 1m00",
			[]string{
				"  why   user USR-2498: mockup first",
				"  cause outside (stopped from outside the flow) · worktree kept · tip 9e9c7cb tested ✓",
				"  next  anjir2 continue T-1  picks it up at review      anjir2 close T-1  ends it",
			},
		},
		{
			"user form without values",
			board.Stop{From: "stop"},
			false, false, false,
			"stopped",
			[]string{
				"  cause not set",
				"  next  anjir2 continue T-1  picks it up      anjir2 close T-1  ends it",
			},
		},
		{
			"flow form",
			board.Stop{Why: "no reviewer lane left", From: "escalate", Cause: "outside"},
			false, true, true,
			"stopped at review · cause outside · 1m00",
			[]string{
				"  why   no reviewer lane left",
				"  next  anjir2 continue T-1  picks it up at review      anjir2 close T-1  ends it",
			},
		},
		{
			"flow form without a cause",
			board.Stop{Why: "the worker went away", From: "escalate"},
			false, true, true,
			"stopped at review · 1m00",
			[]string{
				"  why   the worker went away",
				"  next  anjir2 continue T-1  picks it up at review      anjir2 close T-1  ends it",
			},
		},
		{
			"api form",
			board.Stop{Why: "api error: provider 1308", From: "api-block"},
			false, true, true,
			"api error at review · 1m00",
			[]string{"  why   api error: provider 1308"},
		},
		{
			"api form without a stage",
			board.Stop{Why: "api error: provider 1308", From: "api-block"},
			false, false, true,
			"api error · 1m00",
			[]string{"  why   api error: provider 1308"},
		},
		{
			"apply form",
			board.Stop{Why: "apply refused: git apply found conflicts in x.go; nothing was written", From: "escalate"},
			true, true, true,
			"apply stopped · main checkout untouched",
			[]string{
				"  why   apply refused: git apply found conflicts in x.go; nothing was written",
				"  next  anjir2 show T-1  read the conflict, then continue or close",
			},
		},
		{
			"apply form without a refusal",
			board.Stop{Why: "the apply broke", From: "escalate"},
			true, true, true,
			"apply stopped",
			[]string{
				"  why   the apply broke",
				"  next  anjir2 show T-1  read why it stopped, then continue or close",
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
			box := needsBox(needsTaskSnap(it), 110, now)
			if len(box) != len(tc.rows)+3 {
				t.Fatalf("the box has %d rows, want %d:\n%s",
					len(box), len(tc.rows)+3, strings.Join(plainBox(box), "\n"))
			}
			head := needsBoxText(t, box[1])
			glyph, _ := rowGlyph(it)
			if !strings.HasSuffix(head, tc.head) || !strings.HasPrefix(head, glyph+" "+it.ID) ||
				!strings.Contains(head, it.Title) {
				t.Errorf("head = %q, want %q and %q, ending %q", head, glyph+" "+it.ID, it.Title, tc.head)
			}
			for i, want := range tc.rows {
				if got := needsBoxText(t, box[i+2]); got != want {
					t.Errorf("row %d = %q\nwant %q", i+2, got, want)
				}
			}
		})
	}
}

// TestNeedsBoxTitleCounts: the title carries the non-zero counts, the decisions
// first, singular for one. A board with nothing to show draws no box.
func TestNeedsBoxTitleCounts(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name               string
		decisions, stopped int
		want               string
	}{
		{"nothing", 0, 0, ""},
		{"one decision", 1, 0, "! needs you ─ 1 decision"},
		{"two decisions", 2, 0, "! needs you ─ 2 decisions"},
		{"one stop", 0, 1, "! needs you ─ 1 stop"},
		{"two stops", 0, 2, "! needs you ─ 2 stops"},
		{"two decisions and one stop", 2, 1, "! needs you ─ 2 decisions · 1 stop"},
		{"one decision and two stops", 1, 2, "! needs you ─ 1 decision · 2 stops"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := board.Snapshot{}
			var items []board.Item
			for i := 0; i < tc.decisions; i++ {
				s.Questions = append(s.Questions, fmt.Sprintf("D-%d what now?", i+1))
				s.Asked = append(s.Asked, now.Add(-time.Minute))
			}
			for i := 0; i < tc.stopped; i++ {
				items = append(items, board.Item{
					ID: fmt.Sprintf("T-%d", i+1), Title: "a stopped task", Status: "stopped",
				})
			}
			if len(items) > 0 {
				s.Groups = []board.Group{{Name: board.GroupNeeds, Items: items}}
			}
			box := needsBox(s, 110, now)
			if tc.want == "" {
				if box != nil {
					t.Fatalf("the box has %d rows, want none", len(box))
				}
				return
			}
			top := plainText(box[0].parts)
			if !strings.HasPrefix(top, "╭─ "+tc.want+" ") || Cells(top) != 110 {
				t.Errorf("title = %q, want %q at 110 cells", top, "╭─ "+tc.want+" …")
			}
		})
	}
}

// TestNeedsBoxWrapsWhy: the reason wraps greedily at the box's text column, takes
// at most three rows, and its last row ends in "…" when text is left.
func TestNeedsBoxWrapsWhy(t *testing.T) {
	now := wideNow()
	whyRows := func(why string, width int) []row {
		t.Helper()
		box := needsBox(needsTaskSnap(board.Item{
			ID: "T-1", Title: "a stopped task", Status: "stopped",
			Created: now.Add(-time.Minute), Finished: now,
			Stages: []board.Stage{{Name: "review", State: board.StateFailed}},
			Stop:   board.Stop{Why: why, From: "escalate"},
		}), width, now)
		// The top border, the head, the why block, the next row and the bottom.
		if len(box) < 4 {
			t.Fatalf("the box has %d rows", len(box))
		}
		return box[2 : len(box)-2]
	}

	// The real reason of T-566 at 49 cells of text: three rows, no cut.
	why := `provider error: "The ChatGPT user has reached their Subscription Sharing usage limit. Ask the use"; no reviewer lane left`
	want := []string{
		`provider error: "The ChatGPT user has reached`,
		`their Subscription Sharing usage limit. Ask the`,
		`use"; no reviewer lane left`,
	}
	rows := whyRows(why, 61)
	if len(rows) != len(want) {
		t.Fatalf("the why block has %d rows, want %d:\n%s", len(rows), len(want), strings.Join(plainBox(rows), "\n"))
	}
	for i, r := range rows {
		gutter := needsGutter
		if i == 0 {
			gutter = "  why   "
		}
		if got := needsBoxText(t, r); got != gutter+want[i] {
			t.Errorf("row %d = %q\nwant %q", i, got, gutter+want[i])
		}
	}

	// A longer reason keeps three rows, and the third takes what is left.
	long := strings.TrimSpace(strings.Repeat("the worker went away without a word; ", 12))
	rows = whyRows(long, 61)
	if len(rows) != needsWhyMax {
		t.Fatalf("the long why block has %d rows, want %d", len(rows), needsWhyMax)
	}
	if last := needsBoxText(t, rows[needsWhyMax-1]); !strings.HasSuffix(last, "…") || Cells(last) != 57 {
		t.Errorf("the last row = %q, want 57 cells ending in an ellipsis", last)
	}

	// A word wider than the text column is cut by cells, and the row stays
	// inside the box.
	rows = whyRows(strings.Repeat("x", 200), 61)
	if len(rows) != 1 {
		t.Fatalf("the one-word why block has %d rows, want 1", len(rows))
	}
	if text := needsBoxText(t, rows[0]); !strings.HasPrefix(text, "  why   xxx") ||
		!strings.HasSuffix(text, "…") || Cells(text) != 57 {
		t.Errorf("the one-word row = %q, want 57 cells from \"  why   xxx\" to an ellipsis", text)
	}
}

// TestNeedsBoxAge: a decision shows how long ago it was asked, in minutes under
// an hour, hours under two days and days from there; no time, no age.
func TestNeedsBoxAge(t *testing.T) {
	now := wideNow()
	cases := []struct {
		name  string
		asked time.Time
		want  string
	}{
		{"just asked", now.Add(-30 * time.Second), "0m ago"},
		{"three minutes", now.Add(-3 * time.Minute), "3m ago"},
		{"an hour less a second", now.Add(-time.Hour + time.Second), "59m ago"},
		{"an hour", now.Add(-time.Hour), "1h ago"},
		{"two days less an hour", now.Add(-47 * time.Hour), "47h ago"},
		{"two days", now.Add(-48 * time.Hour), "2d ago"},
		{"unknown", time.Time{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := board.Snapshot{Questions: []string{"D-614 how is it landed?"}}
			if !tc.asked.IsZero() {
				s.Asked = []time.Time{tc.asked}
			}
			box := needsBox(s, 110, now)
			if len(box) < 4 {
				t.Fatalf("the box has %d rows", len(box))
			}
			got, gotSGR := "", ""
			for _, p := range box[1].parts {
				if strings.HasSuffix(p.text, " ago") {
					got, gotSGR = p.text, p.sgr
				}
			}
			if got != tc.want || (got != "" && gotSGR != dim) {
				t.Errorf("the age is %q (%q), want %q (%q)", got, gotSGR, tc.want, dim)
			}
		})
	}
}

// TestNeedsBoxCutsByCells: every row of the box is exactly the box's width in
// cells, at every width the wide frame has, whatever the titles hold.
func TestNeedsBoxCutsByCells(t *testing.T) {
	now := wideNow()
	s := board.Snapshot{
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
	for width := 61; width <= 140; width++ {
		box := needsBox(s, width, now)
		if len(box) == 0 {
			t.Fatalf("at %d: the box is empty", width)
		}
		for i, r := range box {
			text := plainText(r.parts)
			if got := Cells(text); got != width {
				t.Errorf("at %d: row %d is %d cells: %q", width, i, got, text)
			}
			if strings.ContainsRune(text, '\uFFFD') {
				t.Errorf("at %d: row %d holds a broken rune: %q", width, i, text)
			}
		}
	}
}

// TestNeedsBoxRowsHaveNoID: no row of the box carries an id or the marks of a task
// row, so the selection stays in the tickets box and the fit drops no needs row.
func TestNeedsBoxRowsHaveNoID(t *testing.T) {
	cases := []struct {
		name  string
		snap  board.Snapshot
		width int
		now   time.Time
	}{
		{"Main", needsMainSnap(), 110, wideNow()},
		{"Busy", needsBusySnap(), 110, busyNow()},
		{"Busy narrow", needsBusySnap(), 61, busyNow()},
	}
	for _, tc := range cases {
		for i, r := range needsBox(tc.snap, tc.width, tc.now) {
			if r.id != "" || r.title || r.heading || r.selected || r.full || r.drop != dropNone {
				t.Errorf("%s row %d: id %q, title %v, heading %v, selected %v, full %v, drop %v",
					tc.name, i, r.id, r.title, r.heading, r.selected, r.full, r.drop)
			}
		}
	}
}

// TestNeedsBoxColor: every part of the box keeps its style, and colour never
// changes the text of a row.
func TestNeedsBoxColor(t *testing.T) {
	box := needsBox(needsBusySnap(), 110, busyNow())

	// The title is bold red, its count red, and both borders red.
	if !hasPart(box[0].parts, "! needs you", ticketRed) || !hasPart(box[0].parts, " ─ 1 decision · 2 stops", red) ||
		!hasPart(box[0].parts, "╭─ ", red) {
		t.Errorf("the top row keeps no styles: %q", box[0].parts)
	}
	if bottom := box[len(box)-1].parts; len(bottom) != 1 || bottom[0].sgr != red {
		t.Errorf("the bottom border is not red: %q", bottom)
	}

	// The pieces of each row: the glyphs and the red phrases bold red, the
	// words bold, the labels and the details dim, the commands cyan.
	for _, w := range []struct{ row, text, sgr string }{
		{"decision waits for you", "? D-614", ticketRed},
		{"decision waits for you", "decision waits for you", bold},
		{"decision waits for you", "3m ago", dim},
		{"anjir2 decision answer", "  answer ", dim},
		{"anjir2 decision answer", `anjir2 decision answer D-614 "<answer>" --by user`, ticketCyan},
		{"stopped at review", "stopped at review", ticketRed},
		{"stopped at review", " · cause outside · 22m08", dim},
		{"provider error", "  why   ", dim},
		{"anjir2 continue T-566", "  next  ", dim},
		{"anjir2 continue T-566", "anjir2 continue T-566", ticketCyan},
		{"anjir2 continue T-566", "anjir2 close T-566", ticketCyan},
		{"apply stopped", "apply stopped", ticketRed},
		{"apply stopped", " · main checkout untouched", dim},
		{"anjir2 show T-565", "anjir2 show T-565", ticketCyan},
	} {
		if r := needsRowWith(t, box, w.row); !hasPart(r.parts, w.text, w.sgr) {
			t.Errorf("the row with %q has no %q in %q: %q", w.row, w.text, w.sgr, r.parts)
		}
	}

	// The user form: the clock in the red phrase, the cause yellow, the gloss
	// unstyled and the kept worktree and tip dim.
	main := needsBox(needsMainSnap(), 110, wideNow())
	if r := needsRowWith(t, main, "stopped 05:39"); !hasPart(r.parts, "stopped 05:39 at review", ticketRed) {
		t.Errorf("the clock is not in the red phrase: %q", r.parts)
	}
	cause := needsRowWith(t, main, "  cause ").parts
	if !hasPart(cause, "  cause ", dim) || !hasPart(cause, "outside", yellow) ||
		!hasPart(cause, " (stopped from outside the flow)", "") || !hasPart(cause, " · worktree kept", dim) ||
		!hasPart(cause, " · tip 9e9c7cb tested ✓", dim) {
		t.Errorf("the cause row keeps no styles: %q", cause)
	}

	// Colour never changes the text of a row.
	for i, r := range box {
		plain := plainText(r.parts)
		if got := sgrRE.ReplaceAllString(fit(r.parts, 110, true), ""); got != plain {
			t.Errorf("row %d: colours change the text\n got: %q\nwant: %q", i, got, plain)
		}
	}
}

// TestDecisionRowsKeepLongWord: a word wider than the box, such as a path in the
// question, is broken across rows in the wide and the narrow form, never cut.
func TestDecisionRowsKeepLongWord(t *testing.T) {
	path := "/work/" + strings.Repeat("abcdefghi/", 20) + "end"
	line := "D-7 read " + path + " first?"
	for name, rows := range map[string][]row{
		"wide":   needsDecisionRows(line, time.Time{}, 100, 7, time.Time{}),
		"narrow": narrowNeedsDecisionRows(line, time.Time{}, 60, time.Time{}),
	} {
		var text strings.Builder
		for _, r := range rows[1 : len(rows)-1] { // without the head and the answer row
			text.WriteString(strings.TrimSpace(strings.Trim(plainText(r.parts), "│")))
		}
		if got := text.String(); !strings.Contains(got, path) || !strings.HasSuffix(got, "first?") {
			t.Errorf("%s: question rows hold %q, want the whole path and the words after it", name, got)
		}
	}
}

// TestWrapWholeWideRune: a two-cell rune ends the breaking of its word only in a
// room of one cell; in a room of two cells the whole word is kept.
func TestWrapWholeWideRune(t *testing.T) {
	if got, want := wrapWhole("🐕abc d", 1), []string{"🐕abc", "d"}; !slices.Equal(got, want) {
		t.Errorf("room 1: %q, want %q", got, want)
	}
	if got, want := wrapWhole("🐕abc d", 2), []string{"🐕", "ab", "c", "d"}; !slices.Equal(got, want) {
		t.Errorf("room 2: %q, want %q", got, want)
	}
}
