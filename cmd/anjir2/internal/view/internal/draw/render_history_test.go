package draw

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestRenderHistoryMockupRows: the history frame of the mockup's landings at
// 120 by 12, the second row selected: the five flow rows are the mockup's rows
// (msgs/BOARDCUT-mockup-architect.md, Proposal D), the hand landing reads
// "by hand", the rest of the room is blank, the bottom border names "2 of 6"
// and the footer the keys.
func TestRenderHistoryMockupRows(t *testing.T) {
	now := time.Date(2026, 11, 27, 6, 0, 0, 0, historyZone)
	got := strings.Split(RenderHistory(historySnapshot(), View{HistSel: 1, CanDetail: true}, 120, 12, now, false), "\n")
	blank := "│" + strings.Repeat(" ", 118) + "│"
	want := []string{
		"╭─ landed history · 6 landings, newest first ──────────────────────────────────────────────────────────────────────────╮",
		"│ 2026-11-27 02:50  T-785  528780a  18m07  ok gpt-6.1-sol  # QDATA8: a harness table takes kind, and the usage and pr… │",
		"│▶2026-11-27 02:17  T-784  ad622a5  12m33  ok gpt-6.1-sol  # QDATA7b: a [provider.<name>] table with cmd reads that p… │",
		"│ 2026-11-27 01:38  T-782  e5e8dcd  17m08  ok gpt-6.1-sol  # QDATA7a: a [provider.<name>] table in quota.toml adds a … │",
		"│ 2026-11-27 01:10  T-781  9df4a86  19m09  ok gpt-6.1-sol  # SRCWIRE: the built-in credential sources and try_first a… │",
		"│ 2026-11-27 01:05  T-780  0d7f5ff  16m35  ok gpt-6.1-sol  # QDATA5: anthropic quota read through the provider table … │",
		"│ 2026-11-13 10:02  T-2    f76c0f1         by hand         Seat labels                                                 │",
		blank, blank, blank,
		"╰─────────────────────────────────────────────────────── 2 of 6 ───────────────────────────────────────────────────────╯",
		" ↑↓ select   PgUp/PgDn page   Home/End   enter details   esc close   q quit",
	}
	if len(got) != len(want) {
		t.Fatalf("frame has %d rows, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d:\n got %q\nwant %q", i, got[i], want[i])
		}
	}

	colored := strings.Split(RenderHistory(historySnapshot(), View{HistSel: 1}, 120, 12, now, true), "\n")
	if !strings.Contains(colored[2], reverseSGR) || strings.Contains(colored[1], reverseSGR) {
		t.Errorf("color: the selected row, and only it, is in reverse video:\n%q\n%q", colored[1], colored[2])
	}
	if last := colored[len(colored)-1]; strings.Contains(last, "enter details") {
		t.Errorf("footer without a detail function = %q, want no enter hint", last)
	}

	empty := strings.Split(RenderHistory(board.Snapshot{}, View{}, 60, 5, now, false), "\n")
	if len(empty) != 5 || !strings.Contains(empty[0], "0 landings") || !strings.Contains(empty[1], "nothing landed yet") || empty[3] != "╰"+strings.Repeat("─", 58)+"╯" {
		t.Errorf("empty history:\n%s", strings.Join(empty, "\n"))
	}
}

// TestHistoryKeys: h opens the history at its first landing; the keys move the
// selection within the landings and keep it in the room; Enter opens the
// selected task's detail, and going back from it returns to the history at the
// same row; Esc closes the history and q quits from it.
func TestHistoryKeys(t *testing.T) {
	s := historySnapshot()
	v := View{CanDetail: true, HistSel: 4}
	press := func(k term.Key) bool {
		t.Helper()
		next, quit := v.Apply(k, s, 3)
		v = next
		return quit
	}
	if press(term.KeyH) || v.Mode != ModeHistory || v.HistSel != 0 || v.HistTop != 0 {
		t.Fatalf("h: %+v, want the history at its first landing", v)
	}
	for _, tc := range []struct {
		key      term.Key
		sel, top int
	}{
		{term.KeyDown, 1, 0}, {term.KeyDown, 2, 0}, {term.KeyDown, 3, 1},
		{term.KeyPageDown, 5, 3}, {term.KeyDown, 5, 3}, {term.KeyPageUp, 3, 3},
		{term.KeyHome, 0, 0}, {term.KeyUp, 0, 0}, {term.KeyEnd, 5, 3},
	} {
		if press(tc.key) || v.Mode != ModeHistory || v.HistSel != tc.sel || v.HistTop != tc.top {
			t.Fatalf("key %v: sel %d top %d mode %v, want sel %d top %d in the history", tc.key, v.HistSel, v.HistTop, v.Mode, tc.sel, tc.top)
		}
	}
	press(term.KeyUp)
	if press(term.KeyEnter) || v.Mode != ModeDetail || v.Open != "T-780" {
		t.Fatalf("Enter: mode %v open %q, want the detail of T-780", v.Mode, v.Open)
	}
	if press(term.KeyEsc) || v.Mode != ModeHistory || v.HistSel != 4 || v.Open != "" {
		t.Fatalf("Esc in the detail: %+v, want the history at row 4", v)
	}
	press(term.KeyEnter)
	if press(term.KeyQ) || v.Mode != ModeHistory {
		t.Fatalf("q in the detail: mode %v, want the history", v.Mode)
	}
	if press(term.KeyEsc) || v.Mode != ModeList {
		t.Fatalf("Esc in the history: mode %v, want the list", v.Mode)
	}
	press(term.KeyH)
	if !press(term.KeyQ) {
		t.Fatal("q in the history does not quit")
	}

	v = View{Mode: ModeHistory}
	if press(term.KeyEnter) || v.Mode != ModeHistory {
		t.Fatalf("Enter without a detail function: mode %v, want the history", v.Mode)
	}
	v = View{CanDetail: true, Mode: ModeHistory}
	s = board.Snapshot{}
	if press(term.KeyEnter) || press(term.KeyDown) || v.Mode != ModeHistory || v.HistSel != 0 {
		t.Fatalf("empty history: %+v, want the history, nothing opened", v)
	}
	v = View{CanDetail: true}
	if press(term.KeyEnter); v.Mode == ModeHistory {
		t.Fatal("Enter in the list opened the history")
	}
}
