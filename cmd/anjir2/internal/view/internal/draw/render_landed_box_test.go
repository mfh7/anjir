package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// The landed box goldens are the approved frames' landed boxes (D-628: Main
// and Busy at 110 columns, Narrow and BusyNarrow at 60) with two changes: a
// hand landing reads "by hand" ("hand" narrow) with no star and no "D-6xx · 2
// GLM hand reads" text, which has no source; and every relaunch reads "(brief
// gaps)" (D-1251 a), so the Main golden's second pair is plural too. The wide
// boxes then take BOARDCUT C's review column ("ok <model>", no "flow" column)
// and title (" · h history").
var (
	landedMainGolden = []string{
		`╭─ landed · 7 today, newest first · h history ───────────────────────────────────────────────────────────────╮`,
		`│ 04:20  T-570  96ad306  DEGEN1b2 "odd run-pane action"                                    28m00  ok glm-5.3 │`,
		`│ 03:55  T-567  c406582  LANDMODE L4a2c2 "apply parallel safety"                           47m44  ok glm-5.3 │`,
		`│ 03:47  T-569  9075d2b  DEGEN1b1 "odd mark"                                               30m01  ok glm-5.3 │`,
		`│ 02:57  T-566  debfc40  DEGEN1a "odd detection"                                           38m19  by hand    │`,
		`│ 02:44  T-565  797fba5  LANDMODE L4a2c1 "apply crash safety"                              49m07  by hand    │`,
		`│ not landed  T-568 → relaunched as T-569 (brief gaps)   T-564 → relaunched as T-565 (brief gaps)            │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	landedBusyGolden = []string{
		`╭─ landed · newest first · h history ────────────────────────────────────────────────────────────────────────╮`,
		`│ 01:34  T-563  1f9c27c  LANDMODE L4a2b2 "apply write"                                     42m59  by hand    │`,
		`│ 23:44  T-560  40c8d79  LANDMODE L4a2a "apply plumbing"                                   56m15  by hand    │`,
		`│ 22:34  T-559  98843d2  STOPCAUSE                                                         52m50  ok glm-5.3 │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	landedNarrowGolden = []string{
		`╭─ landed · 7 today ───────────────────────────────────────╮`,
		`│ 04:20 T-570 96ad306 DEGEN1b2 "odd run-pane action"       │`,
		`│ 03:55 T-567 c406582 LANDMODE L4a2c2 "apply parall…       │`,
		`│ 03:47 T-569 9075d2b DEGEN1b1 "odd mark"                  │`,
		`│ 02:57 T-566 debfc40 DEGEN1a "odd detection"        hand  │`,
		`│ 02:44 T-565 797fba5 LANDMODE L4a2c1 "apply crash … hand  │`,
		`│ not landed  T-568→T-569  T-564→T-565 (relaunched)        │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	landedBusyNarrowGolden = []string{
		`╭─ landed ─────────────────────────────────────────────────╮`,
		`│ 01:34 T-563 1f9c27c LANDMODE L4a2b2 "apply write"  hand  │`,
		`│ 23:44 T-560 40c8d79 LANDMODE L4a2a "apply plumbin… hand  │`,
		`│ 22:34 T-559 98843d2 STOPCAUSE                            │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// landedAt is a landing time of the frames' day, 2026-11-22, in the frames'
// zone; a negative day is the day before.
func landedAt(day, hour, minute int) time.Time {
	return time.Date(2026, 11, 22+day, hour, minute, 0, 0, wideZone())
}

// landedFlow is a flow landing reviewed by zai/glm-5.3, as the frames' are.
func landedFlow(id, sha, title string, at time.Time, took time.Duration) board.Landing {
	return board.Landing{At: at, Task: id, Title: title, SHA: sha, Took: took,
		Tier: "reviewed", ReviewOK: true, Reviewer: "zai/glm-5.3"}
}

// landedHand is a hand landing.
func landedHand(id, sha, title string, at time.Time, took time.Duration) board.Landing {
	return board.Landing{At: at, Task: id, Title: title, SHA: sha, Took: took,
		Tier: "reviewed", ByHand: true}
}

// landedMainSnap is the Main frame's landings at wideNow: three flow and two
// hand landings, seven today, and two relaunches.
func landedMainSnap() board.Snapshot {
	return board.Snapshot{
		LandedToday: 7,
		Landed: []board.Landing{
			landedFlow("T-570", "96ad306", `DEGEN1b2 "odd run-pane action"`, landedAt(0, 4, 20), 28*time.Minute),
			landedFlow("T-567", "c406582", `LANDMODE L4a2c2 "apply parallel safety"`, landedAt(0, 3, 55), 47*time.Minute+44*time.Second),
			landedFlow("T-569", "9075d2b", `DEGEN1b1 "odd mark"`, landedAt(0, 3, 47), 30*time.Minute+time.Second),
			landedHand("T-566", "debfc40", `DEGEN1a "odd detection"`, landedAt(0, 2, 57), 38*time.Minute+19*time.Second),
			landedHand("T-565", "797fba5", `LANDMODE L4a2c1 "apply crash safety"`, landedAt(0, 2, 44), 49*time.Minute+7*time.Second),
		},
		Relaunched: []board.Relaunch{{From: "T-568", To: "T-569"}, {From: "T-564", To: "T-565"}},
	}
}

// landedBusySnap is the Busy frame's landings at busyNow: none today, two of
// them the evening before.
func landedBusySnap() board.Snapshot {
	return board.Snapshot{
		Landed: []board.Landing{
			landedHand("T-563", "1f9c27c", `LANDMODE L4a2b2 "apply write"`, landedAt(0, 1, 34), 42*time.Minute+59*time.Second),
			landedHand("T-560", "40c8d79", `LANDMODE L4a2a "apply plumbing"`, landedAt(-1, 23, 44), 56*time.Minute+15*time.Second),
			landedFlow("T-559", "98843d2", "STOPCAUSE", landedAt(-1, 22, 34), 52*time.Minute+50*time.Second),
		},
	}
}

// TestLandedBoxMatchesMockup: the landed box of the Main and Busy boards is the
// approved frames' box at 110 columns in the wide form and at 60 in the narrow
// one, row for row.
func TestLandedBoxMatchesMockup(t *testing.T) {
	cases := []struct {
		name  string
		snap  board.Snapshot
		now   time.Time
		width int
		want  []string
	}{
		{"Main", landedMainSnap(), wideNow(), 110, landedMainGolden},
		{"Busy", landedBusySnap(), busyNow(), 110, landedBusyGolden},
		{"Narrow", landedMainSnap(), wideNow(), 60, landedNarrowGolden},
		{"BusyNarrow", landedBusySnap(), busyNow(), 60, landedBusyNarrowGolden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := plainBox(landedBox(tc.snap, tc.width, tc.now))
			if !slices.Equal(got, tc.want) {
				t.Errorf("landed box\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			for i, r := range got {
				if n := Cells(r); n != tc.width {
					t.Errorf("row %d is %d cells, want %d: %q", i, n, tc.width, r)
				}
			}
		})
	}
}

// TestLandedRowText: the forms of one row that no frame shows: a one-shot
// task, an OK review whose lane named no model, a review that was not OK, no
// commit, an unknown took time, a took time of 100 hours or more, a landing
// older than a day whose model has no provider, a long model that widens the
// review column, a model over landedReviewMax cut with "…", a one-shot hand
// landing, and a task id
// longer than five cells, which widens the id column of every row.
func TestLandedRowText(t *testing.T) {
	now := wideNow()
	at := landedAt(0, 4, 20)
	cases := []struct {
		name string
		l    board.Landing
		want string
	}{
		{"one-shot", board.Landing{At: at, Task: "T-1", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "one-shot"},
			"04:20  T-1    abcdef1  fix" + strings.Repeat(" ", 65) + "1m00   one-shot"},
		{"review ok, no model", board.Landing{At: at, Task: "T-2", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "reviewed", ReviewOK: true},
			"04:20  T-2    abcdef1  fix" + strings.Repeat(" ", 65) + "1m00   ok"},
		{"review not ok", board.Landing{At: at, Task: "T-3", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "reviewed", Reviewer: "m"},
			"04:20  T-3    abcdef1  fix" + strings.Repeat(" ", 65) + "1m00"},
		{"no commit, no took", board.Landing{At: at, Task: "T-4", Title: "fix", Tier: "reviewed", ByHand: true},
			"04:20  T-4             fix" + strings.Repeat(" ", 65) + "       by hand"},
		{"took 100 hours", board.Landing{At: at, Task: "T-6", Title: "fix", SHA: "abcdef1", Took: 100 * time.Hour, Tier: "one-shot"},
			"04:20  T-6    abcdef1  fix" + strings.Repeat(" ", 65) + ">99h   one-shot"},
		{"took 99h59", board.Landing{At: at, Task: "T-7", Title: "fix", SHA: "abcdef1", Took: 100*time.Hour - time.Minute, Tier: "one-shot"},
			"04:20  T-7    abcdef1  fix" + strings.Repeat(" ", 65) + "99h59  one-shot"},
		{"older than a day", board.Landing{At: landedAt(-1, 5, 41), Task: "T-5", Title: "fix", SHA: "abcdef1", Took: 2 * time.Hour, Tier: "reviewed", ReviewOK: true, Reviewer: "m"},
			"11-21  T-5    abcdef1  fix" + strings.Repeat(" ", 65) + "2h00   ok m"},
		{"long model", board.Landing{At: at, Task: "T-8", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "reviewed", ReviewOK: true, Reviewer: "anthropic/claude-opus-5-5"},
			"04:20  T-8    abcdef1  fix" + strings.Repeat(" ", 55) + "1m00   ok claude-opus-5-5"},
		{"model over 22 cells", board.Landing{At: at, Task: "T-10", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "reviewed", ReviewOK: true, Reviewer: "anthropic/claude-opus-5-5-20261101"},
			"04:20  T-10   abcdef1  fix" + strings.Repeat(" ", 51) + "1m00   ok claude-opus-5-5-20…"},
		{"hand one-shot", board.Landing{At: at, Task: "T-9", Title: "fix", SHA: "abcdef1", Took: time.Minute, Tier: "one-shot", ByHand: true},
			"04:20  T-9    abcdef1  fix" + strings.Repeat(" ", 65) + "1m00   by hand"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			box := plainBox(landedBox(board.Snapshot{Landed: []board.Landing{tc.l}}, 110, now))
			if len(box) != 3 {
				t.Fatalf("box has %d rows, want 3:\n%s", len(box), strings.Join(box, "\n"))
			}
			if got := strings.TrimRight(strings.TrimSuffix(strings.TrimPrefix(box[1], "│ "), " │"), " "); got != tc.want {
				t.Errorf("row\n got %q\nwant %q", got, tc.want)
			}
		})
	}
	wideID := board.Snapshot{Landed: []board.Landing{
		{At: at, Task: "T-1000", Title: "a", SHA: "abcdef1"},
		{At: at, Task: "T-9", Title: "b", SHA: "abcdef1"},
	}}
	box := plainBox(landedBox(wideID, 110, now))
	if !strings.HasPrefix(box[1], "│ 04:20  T-1000  abcdef1  a ") || !strings.HasPrefix(box[2], "│ 04:20  T-9     abcdef1  b ") {
		t.Errorf("the id column is not as wide as its longest id:\n%s", strings.Join(box, "\n"))
	}
}

// TestLandedBoxForm: the wide form needs landedMinTitle title cells, so with
// these rows' review column of 10 cells a box of 66 cells or more is wide and
// a narrower one narrow; a box of 30 cells or
// less has no room for a title, and it draws nothing, as a board with no
// landing does.
func TestLandedBoxForm(t *testing.T) {
	s, now := landedMainSnap(), wideNow()
	for _, tc := range []struct {
		width int
		title string
	}{
		{110, "╭─ landed · 7 today, newest first · h history ─"},
		{66, "╭─ landed · 7 today, newest first · h history ─"},
		{65, "╭─ landed · 7 today ─"},
		{60, "╭─ landed · 7 today ─"},
		{31, "╭─ landed · 7 today ─"},
	} {
		box := plainBox(landedBox(s, tc.width, now))
		if len(box) != 8 || !strings.HasPrefix(box[0], tc.title) {
			t.Errorf("width %d: %d rows, want 8 rows under %q:\n%s", tc.width, len(box), tc.title, strings.Join(box, "\n"))
		}
	}
	if box := landedBox(s, 30, now); box != nil {
		t.Errorf("width 30 draws a box with no title room:\n%s", strings.Join(plainBox(box), "\n"))
	}
	if box := landedBox(board.Snapshot{LandedToday: 3}, 110, now); box != nil {
		t.Errorf("a board with no landing draws a box:\n%s", strings.Join(plainBox(box), "\n"))
	}
}

// TestLandedBoxColor: the frames' colours: the time, the took time, the review
// text and the relaunch words dim, the task bold, the commit magenta, "by
// hand" yellow, the relaunched task plain; and the plain text is the same with
// colours.
func TestLandedBoxColor(t *testing.T) {
	box := landedBox(landedMainSnap(), 110, wideNow())
	style := func(r row, text string) (string, bool) {
		for _, p := range r.parts {
			if strings.TrimRight(p.text, " ") == text {
				return p.sgr, true
			}
		}
		return "", false
	}
	for _, tc := range []struct {
		row  int
		text string
		sgr  string
	}{
		{0, "landed", bold},
		{0, " · 7 today, newest first", dim},
		{1, "04:20", dim},
		{1, "T-570", bold},
		{1, "96ad306", landedSHASgr},
		{1, "28m00", dim},
		{0, " · h history", dim},
		{1, "ok glm-5.3", dim},
		{4, "by hand", yellow},
		{6, "T-568", ""},
		{6, "not landed", dim},
	} {
		if got, ok := style(box[tc.row], tc.text); !ok || got != tc.sgr {
			t.Errorf("row %d %q: style %q (found %v), want %q", tc.row, tc.text, got, ok, tc.sgr)
		}
	}
}

// TestLandedBoxFitsRowByRow: in a landed section the fit gives up the content
// rows from the bottom, the relaunch row first, and the borders with the last
// one (dropOneLandedRow).
func TestLandedBoxFitsRowByRow(t *testing.T) {
	box := landedBox(landedMainSnap(), 110, wideNow())
	secs := []section{{rows: box, step: stepLanded}}
	if got := plainBox(fitSections(secs, 7)); !slices.Equal(got, slices.Delete(slices.Clone(landedMainGolden), 6, 7)) {
		t.Errorf("7 rows: the relaunch row is not the first to go:\n%s", strings.Join(got, "\n"))
	}
	if got := fitSections(secs, 2); len(got) != 0 {
		t.Errorf("2 rows: %d rows left, want none:\n%s", len(got), strings.Join(plainBox(got), "\n"))
	}
}

// TestLandedBoxMatchesBoardcutMockup: the mockup's landings at 120 columns draw
// Proposal C's landed box and footer; titles end three cells earlier than the
// mockup, whose rows are wider than its border.
func TestLandedBoxMatchesBoardcutMockup(t *testing.T) {
	s := board.Snapshot{
		LandedToday: 6,
		Landed:      historySnapshot().History[:5],
		Relaunched:  []board.Relaunch{{From: "T-783", To: "T-784"}, {From: "T-779", To: "T-780"}},
	}
	now := time.Date(2026, 11, 27, 6, 0, 0, 0, historyZone)
	want := []string{
		"╭─ landed · 6 today, newest first · h history ─────────────────────────────────────────────────────────────────────────╮",
		"│ 02:50  T-785  528780a  # QDATA8: a harness table takes kind, and the usage and provider-erro…  18m07  ok gpt-6.1-sol │",
		"│ 02:17  T-784  ad622a5  # QDATA7b: a [provider.<name>] table with cmd reads that provider's q…  12m33  ok gpt-6.1-sol │",
		"│ 01:38  T-782  e5e8dcd  # QDATA7a: a [provider.<name>] table in quota.toml adds a quota provi…  17m08  ok gpt-6.1-sol │",
		"│ 01:10  T-781  9df4a86  # SRCWIRE: the built-in credential sources and try_first are read fro…  19m09  ok gpt-6.1-sol │",
		"│ 01:05  T-780  0d7f5ff  # QDATA5: anthropic quota read through the provider table and the gen…  16m35  ok gpt-6.1-sol │",
		"│ not landed  T-783 → relaunched as T-784 (brief gaps)   T-779 → relaunched as T-780 (brief gaps)                      │",
		"╰──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╯",
	}
	if got := plainBox(landedBox(s, 120, now)); !slices.Equal(got, want) {
		t.Errorf("landed box\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := footerLastLine(frameSnapshot(), View{Pane: "wC:p1"}, 120, 40), " ↑↓ select   enter details   h history   esc back   q quit"+strings.Repeat(" ", 41)+"board wC:p1 · 120×40"; got != want {
		t.Errorf("footer\n got %q\nwant %q", got, want)
	}
}

// TestLandedReviewWidthKeepsDroppedRows: landedBox measures the review column
// over every landing of the box before the fit drops rows (requirement 2), so a
// landing the fit hides still sets the width and the shown rows do not shift
// with the frame's height.
func TestLandedReviewWidthKeepsDroppedRows(t *testing.T) {
	s := landedMainSnap()
	s.Landed = slices.Clone(s.Landed)
	s.Landed[4] = landedFlow("T-565", "797fba5", `LANDMODE L4a2c1 "apply crash safety"`, landedAt(0, 2, 44), 49*time.Minute+7*time.Second)
	s.Landed[4].Reviewer = "anthropic/claude-opus-5-5-20261101"
	box := landedBox(s, 110, wideNow())
	got := plainBox(fitSections([]section{{rows: box, step: stepLanded}}, 5))
	want := slices.Concat(plainBox(box)[:4], plainBox(box)[7:])
	if !slices.Equal(got, want) {
		t.Fatalf("5 rows: not the box's first three landings\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !strings.HasSuffix(got[1], "ok glm-5.3             │") {
		t.Errorf("T-570's review column is not 22 cells wide although T-565 is hidden:\n%s", got[1])
	}
	if strings.Contains(strings.Join(got, "\n"), "T-565") {
		t.Errorf("T-565 is still shown:\n%s", strings.Join(got, "\n"))
	}
}
