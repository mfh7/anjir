package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// nowIdleGolden is the approved Idle frame's now box at 110 columns (D-628),
// with the landing's title on its own row as the BOARDCUT mockup draws it
// (Proposal B), byte for byte; nowQuietGolden is the same box on a board with
// no landing.
var (
	nowIdleGolden = []string{
		`╭─ now ──────────────────────────────────────────────────────────────────────────────────────────────────────╮`,
		`│ ✓ All quiet. No ticket runs, none is stopped, no decision waits for you.                                   │`,
		`│   last landing 10m ago: T-570 96ad306                                                                      │`,
		`│     DEGEN1b2 "odd run-pane action"                                                                         │`,
		`│   start the next one from the manager pane; this board updates every second                                │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	nowQuietGolden = []string{nowIdleGolden[0], nowIdleGolden[1], nowIdleGolden[4], nowIdleGolden[5]}
)

// nowBoardcutGolden is the now box of Proposal B of the approved BOARDCUT
// mockup (msgs/BOARDCUT-mockup-architect.md) at 120 columns, byte for byte.
var nowBoardcutGolden = []string{
	`╭─ now ────────────────────────────────────────────────────────────────────────────────────────────────────────────────╮`,
	`│ ✓ All quiet. No ticket runs, none is stopped, no decision waits for you.                                             │`,
	`│   last landing 2h ago: T-785 528780a                                                                                 │`,
	`│     # QDATA8: a harness table takes kind, and the usage and provider-error readers follow the kind, not the name     │`,
	`│   start the next one from the manager pane; this board updates every second                                          │`,
	`╰──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
}

// TestNowBoxMatchesBoardcutMockup: the newest landing of the mockup's board
// draws the mockup's now box: the task and its commit on one row, the whole
// title under it.
func TestNowBoxMatchesBoardcutMockup(t *testing.T) {
	now := providersIdleNow()
	l := landedFlow("T-785", "528780a", "# QDATA8: a harness table takes kind, and the usage and provider-error readers follow the kind, not the name", now.Add(-2*time.Hour), 18*time.Minute)
	l.Reviewer = "openai/gpt-6.1-sol"
	if got := plainBox(nowBox(board.Snapshot{Landed: []board.Landing{l}}, 120, now)); !slices.Equal(got, nowBoardcutGolden) {
		t.Errorf("the now box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(nowBoardcutGolden, "\n"))
	}
}

// TestIdleFrameMatchesMockup: an idle wide frame with nothing to ask draws,
// under the blank row below the strip, the now box, the seats and providers
// pair and the landed box, each under a blank row, as the approved Idle frame
// at 110 by 26 does, one row taller for the landing's title row (BOARDCUT B)
// and one more since chatgpt's two accounts take a row each (BOARDCUT A).
func TestIdleFrameMatchesMockup(t *testing.T) {
	s := withLandings(sidesIdleSnap(), landedMainSnap())
	lines := strings.Split(RenderView(s, View{}, 110, 28, providersIdleNow(), false), "\n")
	want := slices.Concat([]string{""}, nowIdleGolden, []string{""},
		sidesPairRows(idleSeatsGolden, idleProvidersOffGolden), []string{""}, landedMainGolden)
	if len(lines) != 28 {
		t.Fatalf("the frame is %d lines, want 28:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if got := lines[2:27]; !slices.Equal(got, want) {
		t.Errorf("the idle body differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestNowBoxRows: a wide box names the newest landing with its age, its task
// and its commit on one row and the title under it, wrapped at blanks onto at
// most two rows, the second cut with "…"; a board with no landing draws no
// landing rows, and a landing of unknown time no age. A narrow box keeps the
// one wrapped line with the kind and the landed box's review text, with no dot
// after "review ok".
func TestNowBoxRows(t *testing.T) {
	now := providersIdleNow()
	at := now.Add(-3 * time.Hour)
	long := strings.Repeat("word ", 50)
	one := landedFlow("T-9", "abc1234", "one", at, time.Minute)
	one.Tier = "one-shot"
	bare := landedFlow("T-9", "abc1234", "bare", at, time.Minute)
	bare.Reviewer = ""
	cases := []struct {
		name  string
		l     []board.Landing
		width int
		want  []string
	}{
		{"short", []board.Landing{landedHand("T-9", "abc1234", "hand", at, time.Minute)}, 110,
			[]string{"  last landing 3h ago: T-9 abc1234", "    hand"}},
		{"no time", []board.Landing{landedFlow("T-9", "abc1234", "t", time.Time{}, 0)}, 110,
			[]string{"  last landing: T-9 abc1234", "    t"}},
		{"no title", []board.Landing{landedFlow("T-9", "abc1234", "", at, 0)}, 110,
			[]string{"  last landing 3h ago: T-9 abc1234"}},
		{"two rows", []board.Landing{landedFlow("T-9", "abc1234", strings.Repeat("word ", 30), at, 0)}, 110,
			[]string{"  last landing 3h ago: T-9 abc1234", "    " + strings.TrimSpace(strings.Repeat("word ", 20)), "    " + strings.TrimSpace(strings.Repeat("word ", 10))}},
		{"cut", []board.Landing{landedFlow("T-9", "abc1234", long, at, 0)}, 110,
			[]string{"  last landing 3h ago: T-9 abc1234", "    " + strings.TrimSpace(strings.Repeat("word ", 20)), "    " + strings.Repeat("word ", 20) + "w…"}},
		{"narrow hand", []board.Landing{landedHand("T-9", "abc1234", "hand", at, time.Minute)}, 60,
			[]string{"  last landing 3h ago: T-9 abc1234 hand · by hand"}},
		{"narrow one-shot", []board.Landing{one}, 60, []string{"  last landing 3h ago: T-9 abc1234 one · flow · one-shot"}},
		{"narrow no model", []board.Landing{bare}, 60, []string{"  last landing 3h ago: T-9 abc1234 bare · flow · review", "  ok"}},
		{"narrow no time", []board.Landing{landedFlow("T-9", "abc1234", "t", time.Time{}, 0)}, 60,
			[]string{"  last landing: T-9 abc1234 t · flow · review ok", "  zai/glm-5.3"}},
		{"none", nil, 110, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := plainBox(nowBox(board.Snapshot{Landed: tc.l}, tc.width, now))
			if tc.want == nil {
				if !slices.Equal(got, nowQuietGolden) {
					t.Errorf("the box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(nowQuietGolden, "\n"))
				}
				return
			}
			quiet := 2
			if tc.width < wideWidth {
				quiet = 3
			}
			var want []string
			for _, w := range tc.want {
				want = append(want, "│ "+padCells(w, tc.width-4)+" │")
			}
			if len(got) < quiet+len(want) || !slices.Equal(got[quiet:quiet+len(want)], want) || !strings.Contains(got[quiet+len(want)], "start the next one") {
				t.Errorf("landing rows differ\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// TestNowBoxOnlyWhenQuiet: no frame draws the now box while something waits
// or runs, nor a wide frame too narrow for the tickets box.
func TestNowBoxOnlyWhenQuiet(t *testing.T) {
	asked := withLandings(sidesIdleSnap(), landedMainSnap())
	asked.Questions = []string{"D-1 a question"}
	waits := withLandings(sidesIdleSnap(), landedMainSnap())
	waits.Groups = append(waits.Groups, board.Group{Name: board.GroupNeeds,
		Waits: []board.Line{{Kind: "escalate", Text: "manager waits"}}})
	cases := []struct {
		name  string
		snap  board.Snapshot
		width int
	}{
		{"open decision", asked, 110},
		{"seat wait", waits, 110},
		{"open tasks", withLandings(sidesMainSnap(), landedMainSnap()), 110},
		{"below the tickets box", withLandings(sidesIdleSnap(), landedMainSnap()), 90},
		{"narrow seat wait", waitingIdle(withLandings(sidesIdleSnap(), landedMainSnap())), 60},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if frame := RenderView(tc.snap, View{}, tc.width, 60, providersIdleNow(), false); strings.Contains(frame, "╭─ now") {
				t.Errorf("the frame draws the now box:\n%s", frame)
			}
		})
	}
}

// TestIdleFrameFitKeepsNowBox: a short idle frame gives up its gaps and then
// landed rows from the bottom, and keeps every row of the now box.
func TestIdleFrameFitKeepsNowBox(t *testing.T) {
	s := withLandings(sidesIdleSnap(), landedMainSnap())
	frame := RenderView(s, View{}, 110, 22, providersIdleNow(), false)
	lines := strings.Split(frame, "\n")
	first := slices.Index(lines, nowIdleGolden[0])
	if first < 0 || first+len(nowIdleGolden) > len(lines) || !slices.Equal(lines[first:first+len(nowIdleGolden)], nowIdleGolden) {
		t.Fatalf("the short frame lost a now box row:\n%s", frame)
	}
	if n := strings.Count(frame, "review ok · zai/glm-5.3"); n != 2 {
		t.Errorf("the short frame keeps %d landed flow rows, want the top 2:\n%s", n, frame)
	}
	if strings.Contains(frame, "02:44  T-565") {
		t.Errorf("the short frame keeps the bottom landed row:\n%s", frame)
	}
}

// nowNarrowGolden is the now box of the approved 60-column idle frame
// (msgs/BL6e-idle-narrow-mockup.md, D-1253 a), byte for byte;
// idleNarrowSidesGolden is that frame's seats and providers boxes without the
// providers off-hours row, which no narrow box draws (D-852, D-1266 a).
var (
	nowNarrowGolden = []string{
		`╭─ now ────────────────────────────────────────────────────╮`,
		`│ ✓ All quiet. No ticket runs, none is stopped, no         │`,
		`│   decision waits for you.                                │`,
		`│   last landing 10m ago: T-570 96ad306 DEGEN1b2           │`,
		`│   "odd run-pane action" · flow · review ok zai/glm-5.3   │`,
		`│   start the next one from the manager pane; this         │`,
		`│   board updates every second                             │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
	idleNarrowSidesGolden = []string{
		`╭─ seats ──────────────────────────────────────────────────╮`,
		`│ ● manager       opus-5-5            working              │`,
		`│ ○ architect     opus-5-5            idle                 │`,
		`│ ○ code-reviewer –                   idle                 │`,
		`│ ○ code-writer   –                   idle                 │`,
		`╰──────────────────────────────────────────────────────────╯`,
		`╭─ providers ──────────────────────────────────────────────╮`,
		`│ ✗ chatgpt   blocked since 11-21 21:22                    │`,
		`│     codex   0% 5h · 100% 1wk                             │`,
		`│     pi      unreadable (HTTP 401)                        │`,
		`│ ✓ zai       0/2000 5h · 10004/10000 1wk                  │`,
		`│ ✓ kenari    1% 1mo · 4% 1wk                              │`,
		`╰──────────────────────────────────────────────────────────╯`,
	}
)

// waitingIdle is s with a seat wait, so an idle frame of it is not quiet.
func waitingIdle(s board.Snapshot) board.Snapshot {
	s.Groups = append(slices.Clone(s.Groups), board.Group{Name: board.GroupNeeds,
		Waits: []board.Line{{Kind: "escalate", Text: "manager waits for the user (dialog open)"}}})
	return s
}

// TestIdleNarrowFrameMatchesMockup: an idle 60-column frame with nothing to ask
// draws, under the blank row below the strip, the now box, a blank row, the
// seats box, the providers box and the landed box, as the approved frame does.
func TestIdleNarrowFrameMatchesMockup(t *testing.T) {
	s := withLandings(sidesIdleSnap(), landedMainSnap())
	lines := strings.Split(RenderView(s, View{}, 60, 35, providersIdleNow(), false), "\n")
	want := slices.Concat([]string{""}, nowNarrowGolden, []string{""}, idleNarrowSidesGolden, landedNarrowGolden)
	if len(lines) != 35 {
		t.Fatalf("the frame is %d lines, want 35:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if got := lines[3:34]; !slices.Equal(got, want) {
		t.Errorf("the idle narrow body differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestNowBoxNarrowWraps: a narrow now box wraps its lines at blanks under a
// two-blank indent and keeps a quoted phrase whole; no row is cut, down to 40
// columns, and the start line breaks after "this" as drawn.
func TestNowBoxNarrowWraps(t *testing.T) {
	s := board.Snapshot{Landed: landedMainSnap().Landed}
	got := plainBox(nowBox(s, 40, providersIdleNow()))
	want := []string{
		`╭─ now ────────────────────────────────╮`,
		`│ ✓ All quiet. No ticket runs, none is │`,
		`│   stopped, no decision waits for     │`,
		`│   you.                               │`,
		`│   last landing 10m ago: T-570        │`,
		`│   96ad306 DEGEN1b2                   │`,
		`│   "odd run-pane action" · flow ·     │`,
		`│   review ok zai/glm-5.3              │`,
		`│   start the next one from the        │`,
		`│   manager pane; this                 │`,
		`│   board updates every second         │`,
		`╰──────────────────────────────────────╯`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the 40-column now box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	words := nowWords([]part{{`DEGEN1b2 "odd run-pane action" x`, ""}, {`"open`, ""}, {"tail", ""}})
	var texts []string
	for _, w := range words {
		texts = append(texts, w.text)
	}
	if want := []string{"DEGEN1b2", `"odd run-pane action"`, "x", `"open`, "tail"}; !slices.Equal(texts, want) {
		t.Errorf("words %q, want %q: a quote is closed within its own part", texts, want)
	}
}

// TestIdleNarrowFitKeepsNowBox: a short idle narrow frame gives up the gaps,
// then the landed rows from the bottom, then the providers box, then the seats
// box, and keeps every row of the now box, in a compact frame too.
func TestIdleNarrowFitKeepsNowBox(t *testing.T) {
	s := withLandings(sidesIdleSnap(), landedMainSnap())
	for _, tc := range []struct {
		height                   int
		landed, providers, seats bool
	}{
		{34, true, true, true},
		{30, true, true, true},
		{26, false, true, true},
		{19, false, false, true},
		{13, false, false, false},
	} {
		frame := RenderView(s, View{}, 60, tc.height, providersIdleNow(), false)
		lines := strings.Split(frame, "\n")
		first := slices.Index(lines, nowNarrowGolden[0])
		if first < 0 || first+len(nowNarrowGolden) > len(lines) || !slices.Equal(lines[first:first+len(nowNarrowGolden)], nowNarrowGolden) {
			t.Fatalf("60x%d lost a now box row:\n%s", tc.height, frame)
		}
		for _, box := range []struct {
			title string
			want  bool
		}{{"╭─ landed", tc.landed}, {"╭─ providers", tc.providers}, {"╭─ seats", tc.seats}} {
			if strings.Contains(frame, box.title) != box.want {
				t.Errorf("60x%d: %q drawn %v, want %v:\n%s", tc.height, box.title, !box.want, box.want, frame)
			}
		}
	}
}
