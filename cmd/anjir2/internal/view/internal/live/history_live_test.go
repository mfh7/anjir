package live

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// TestLiveHistoryOpensDetailAndBack: h draws the history; Down and Enter open
// the detail of the second landing's task and load its text once; Esc draws
// the history again without a load, and a second Esc the board.
func TestLiveHistoryOpensDetailAndBack(t *testing.T) {
	snap := frameSnapshot()
	snap.History = []board.Landing{{Task: "T-9", Title: "newest"}, {Task: "T-8", Title: "older"}}
	f := &fakeDetail{text: sixLines}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)

	out.Reset()
	if l.key(term.KeyH) || l.v.Mode != draw.ModeHistory || !strings.Contains(out.String(), "landed history · 2 landings") {
		t.Fatalf("h: mode %v, frame %q; want the history drawn", l.v.Mode, out.String())
	}
	l.key(term.KeyDown)
	out.Reset()
	if l.key(term.KeyEnter) || l.v.Mode != draw.ModeDetail || l.v.Open != "T-8" || !slices.Equal(f.calls, []string{"T-8"}) {
		t.Fatalf("Enter: mode %v open %q calls %v, want T-8's detail loaded once", l.v.Mode, l.v.Open, f.calls)
	}
	if !strings.Contains(out.String(), "T-8  (detail)") {
		t.Errorf("Enter drew %q, want the detail of T-8", out.String())
	}
	out.Reset()
	if l.key(term.KeyEsc) || l.v.Mode != draw.ModeHistory || l.v.HistSel != 1 || !strings.Contains(out.String(), "▶") || len(f.calls) != 1 {
		t.Fatalf("Esc: mode %v sel %d calls %v frame %q, want the history at row 1, no load", l.v.Mode, l.v.HistSel, f.calls, out.String())
	}
	out.Reset()
	if err := l.tick(); err != nil || !strings.Contains(out.String(), "landed history") || len(f.calls) != 1 {
		t.Fatalf("tick in the history: err %v calls %v, want a redraw of the history and no load", err, f.calls)
	}
	out.Reset()
	if l.key(term.KeyEsc) || l.v.Mode != draw.ModeList || strings.Contains(out.String(), "landed history") {
		t.Fatalf("second Esc: mode %v, want the board", l.v.Mode)
	}
}
