package app

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestFlowDepsOddOutputReadsNewestMark: flowDeps wires the odd-output source, and
// that source reads the newest odd mark of the exact pane through the loop's
// reader.
func TestFlowDepsOddOutputReadsNewestMark(t *testing.T) {
	l := boardTestLedger(t)
	id, err := l.NewTask("odd panes", "one-shot", "b-odd")
	if err != nil {
		t.Fatalf("new task: %v", err)
	}
	if err := l.AddEvent(id, "watchdog", "odd-output p1 O1: degenerate output [run:3]"); err != nil {
		t.Fatal(err)
	}
	wantID, err := l.LastEventID(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "watchdog", "odd-output p1 O2: cycling screen [run:3]"); err != nil {
		t.Fatal(err)
	}
	newest, err := l.LastEventID(id)
	if err != nil {
		t.Fatal(err)
	}
	if newest <= wantID {
		t.Fatalf("event ids = %d then %d, want the second newer", wantID, newest)
	}

	a := New(Opts{HarnessOverrides: filepath.Join(t.TempDir(), "none.toml")})
	d, err := a.flowDeps(l, t.TempDir(), config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.OddOutput == nil {
		t.Fatal("flowDeps: OddOutput is nil")
	}
	mark, ok, err := d.OddOutput(id, "p1")
	if err != nil || !ok || mark.ID != newest || mark.Kind != "O2" {
		t.Fatalf("p1: %+v, %v, %v; want the newest mark O2", mark, ok, err)
	}
	if mark, ok, err := d.OddOutput(id, "p2"); err != nil || ok || mark != (flow.OddMark{}) {
		t.Fatalf("p2: %+v, %v, %v; want no mark and no error", mark, ok, err)
	}
	if mark, ok, err := oddOutputSource(nil)("T-1", "p1"); err != nil || ok || mark != (flow.OddMark{}) {
		t.Fatalf("nil ledger: %+v, %v, %v; want no mark and no error", mark, ok, err)
	}
}
