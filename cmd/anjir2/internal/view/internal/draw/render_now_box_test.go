package draw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// nowIdleGolden is the approved Idle frame's now box at 110 columns (D-628),
// byte for byte; nowQuietGolden is the same box on a board with no landing.
var (
	nowIdleGolden = []string{
		`╭─ now ──────────────────────────────────────────────────────────────────────────────────────────────────────╮`,
		`│ ✓ All quiet. No ticket runs, none is stopped, no decision waits for you.                                   │`,
		`│   last landing 10m ago: T-570 96ad306 DEGEN1b2 "odd run-pane action" · flow · review ok zai/glm-5.3        │`,
		`│   start the next one from the manager pane; this board updates every second                                │`,
		`╰────────────────────────────────────────────────────────────────────────────────────────────────────────────╯`,
	}
	nowQuietGolden = []string{nowIdleGolden[0], nowIdleGolden[1], nowIdleGolden[3], nowIdleGolden[4]}
)

// TestIdleFrameMatchesMockup: an idle wide frame with nothing to ask draws,
// under the blank row below the strip, the now box, the seats and providers
// pair and the landed box, each under a blank row, as the approved Idle frame
// at 110 by 26 does.
func TestIdleFrameMatchesMockup(t *testing.T) {
	s := withLandings(sidesIdleSnap(), landedMainSnap())
	lines := strings.Split(RenderView(s, View{}, 110, 26, providersIdleNow(), false), "\n")
	want := slices.Concat([]string{""}, nowIdleGolden, []string{""},
		sidesPairRows(idleSeatsGolden, idleProvidersOffGolden), []string{""}, landedMainGolden)
	if len(lines) != 26 {
		t.Fatalf("the frame is %d lines, want 26:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if got := lines[2:25]; !slices.Equal(got, want) {
		t.Errorf("the idle body differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestNowBoxRows: the landing line names the newest landing with its age, its
// kind and the landed box's review text with no dot after "review ok"; a board
// with no landing draws no landing line, and a landing of unknown time no age.
func TestNowBoxRows(t *testing.T) {
	now := providersIdleNow()
	at := now.Add(-3 * time.Hour)
	one := landedFlow("T-9", "abc1234", "one", at, time.Minute)
	one.Tier = "one-shot"
	bare := landedFlow("T-9", "abc1234", "bare", at, time.Minute)
	bare.Reviewer = ""
	cases := []struct {
		name string
		l    []board.Landing
		want string
	}{
		{"hand", []board.Landing{landedHand("T-9", "abc1234", "hand", at, time.Minute)},
			"  last landing 3h ago: T-9 abc1234 hand · by hand"},
		{"one-shot", []board.Landing{one}, "  last landing 3h ago: T-9 abc1234 one · flow · one-shot"},
		{"no model", []board.Landing{bare}, "  last landing 3h ago: T-9 abc1234 bare · flow · review ok"},
		{"no time", []board.Landing{landedFlow("T-9", "abc1234", "t", time.Time{}, 0)},
			"  last landing: T-9 abc1234 t · flow · review ok zai/glm-5.3"},
		{"none", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := plainBox(nowBox(board.Snapshot{Landed: tc.l}, 110, now))
			if tc.want == "" {
				if !slices.Equal(got, nowQuietGolden) {
					t.Errorf("the box differs\n got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(nowQuietGolden, "\n"))
				}
				return
			}
			if len(got) != 5 {
				t.Fatalf("the box is %d rows, want 5:\n%s", len(got), strings.Join(got, "\n"))
			}
			if want := "│ " + padCells(tc.want, 106) + " │"; got[2] != want {
				t.Errorf("landing line\n got: %q\nwant: %q", got[2], want)
			}
		})
	}
}

// TestNowBoxOnlyWhenQuiet: no frame draws the now box while something waits
// or runs, nor a frame too narrow for the tickets box.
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
		{"narrow", withLandings(sidesIdleSnap(), landedMainSnap()), 60},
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
	frame := RenderView(s, View{}, 110, 20, providersIdleNow(), false)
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
