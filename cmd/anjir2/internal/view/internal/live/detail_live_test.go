package live

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/draw"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/view/internal/term"

	"github.com/mfh7/anjir/v2/internal/board"
)

// fakeDetail is a DetailFunc that records the ids it is asked for and returns
// text or err.
type fakeDetail struct {
	calls []string
	text  string
	err   error
}

func (f *fakeDetail) fn(id string) (string, error) {
	f.calls = append(f.calls, id)
	return f.text, f.err
}

// testLoop is a live loop of a 100 by 6 terminal (a text room of four rows)
// that reads its snapshot from *snap and draws to out.
func testLoop(snap *board.Snapshot, d DetailFunc, out *bytes.Buffer) *liveLoop {
	l := &liveLoop{
		read:   func() board.Snapshot { return *snap },
		detail: d,
		size:   func() (int, int) { return 100, 6 },
		out:    out,
		now:    frameNow,
		v:      draw.View{CanDetail: d != nil},
	}
	l.reload()
	return l
}

// sixLines is a text of six lines: in a room of four rows it scrolls to 2.
const sixLines = "one\ntwo\nthree\nfour\nfive\nsix"

// TestLiveEnterLoadsOnceAndKeysDoNotReload: Enter opens the selected task's
// detail and loads its text once; the scroll keys and Esc redraw without
// calling the loader; Esc goes back to the list and q quits.
func TestLiveEnterLoadsOnceAndKeysDoNotReload(t *testing.T) {
	snap := frameSnapshot()
	f := &fakeDetail{text: sixLines}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)

	out.Reset()
	if l.key(term.KeyEnter) {
		t.Fatal("Enter quits")
	}
	if l.v.Mode != draw.ModeDetail || l.v.Open != "T-4" {
		t.Fatalf("Enter: mode %v open %q, want the T-4 detail", l.v.Mode, l.v.Open)
	}
	if !slices.Equal(f.calls, []string{"T-4"}) {
		t.Errorf("loader calls %v, want [T-4] once", f.calls)
	}
	if out.Len() == 0 {
		t.Error("Enter did not redraw")
	}

	for range 3 {
		out.Reset()
		l.key(term.KeyDown)
		if out.Len() == 0 {
			t.Error("Down did not redraw")
		}
	}
	if l.v.DetailTop != 2 {
		t.Errorf("DetailTop %d after Down past the end, want 2", l.v.DetailTop)
	}
	if !strings.Contains(out.String(), "3-6/6") {
		t.Errorf("last frame lacks its status 3-6/6:\n%s", out.String())
	}

	if l.key(term.KeyEsc) {
		t.Fatal("Esc in the detail view quits")
	}
	if l.v.Mode != draw.ModeList || l.v.Selected != "T-4" {
		t.Errorf("Esc: mode %v selected %q, want the list with T-4 selected", l.v.Mode, l.v.Selected)
	}
	if len(f.calls) != 1 {
		t.Errorf("loader calls %v after the keys, want one", f.calls)
	}
	if !l.key(term.KeyQ) {
		t.Error("q in the list does not quit")
	}
}

// TestLiveTickReloadsDetail: each tick in the detail view calls the loader
// again; a longer text keeps DetailTop, a shorter one clamps it.
func TestLiveTickReloadsDetail(t *testing.T) {
	snap := frameSnapshot()
	f := &fakeDetail{text: sixLines}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)
	l.key(term.KeyEnter)
	l.key(term.KeyDown)
	l.key(term.KeyDown)

	f.text = "1\n2\n3\n4\n5\n6\n7\n8\n9\n10"
	l.tick()
	if !slices.Equal(f.calls, []string{"T-4", "T-4"}) {
		t.Errorf("loader calls %v, want the tick to call it again", f.calls)
	}
	if l.v.DetailTop != 2 {
		t.Errorf("longer text: DetailTop %d, want 2 kept", l.v.DetailTop)
	}

	f.text = "a\nb"
	l.tick()
	if l.v.DetailTop != 0 {
		t.Errorf("shorter text: DetailTop %d, want 0", l.v.DetailTop)
	}
	if l.text != "a\nb" {
		t.Errorf("text %q, want the reloaded text", l.text)
	}
}

// TestLiveLoaderErrorIsShown: a failing loader shows "error: <message>" in the
// view, does not quit, and Esc still goes back.
func TestLiveLoaderErrorIsShown(t *testing.T) {
	snap := frameSnapshot()
	f := &fakeDetail{err: errors.New("no task T-4")}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)
	out.Reset()
	if l.key(term.KeyEnter) {
		t.Fatal("a failed load quits")
	}
	if l.text != "error: no task T-4" {
		t.Errorf("text %q, want the error line", l.text)
	}
	if !strings.Contains(out.String(), "error: no task T-4") {
		t.Errorf("frame lacks the error:\n%s", out.String())
	}
	l.key(term.KeyEsc)
	if l.v.Mode != draw.ModeList {
		t.Error("Esc after an error does not go back")
	}
}

// TestLiveTaskGoneShowsTheError: when the task leaves the ledger, the next tick
// shows the loader's error, and Esc still goes back.
func TestLiveTaskGoneShowsTheError(t *testing.T) {
	snap := frameSnapshot()
	f := &fakeDetail{text: sixLines}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)
	l.key(term.KeyEnter)

	snap = board.Snapshot{Repo: snap.Repo}
	f.text, f.err = "", errors.New("no task T-4")
	l.tick()
	if !strings.Contains(out.String(), "error: no task T-4") {
		t.Errorf("frame after the task is gone lacks the error:\n%s", out.String())
	}
	if l.key(term.KeyEsc) || l.v.Mode != draw.ModeList {
		t.Error("Esc does not go back once the task is gone")
	}
}

// TestLiveCtrlCQuitsFromDetail: Ctrl-C quits from the detail view.
func TestLiveCtrlCQuitsFromDetail(t *testing.T) {
	snap := frameSnapshot()
	f := &fakeDetail{text: sixLines}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)
	l.key(term.KeyEnter)
	if !l.key(term.KeyQuit) {
		t.Error("Ctrl-C in the detail view does not quit")
	}
}

// TestLiveNilDetailAndEmptyListDoNothing: with no detail function Enter opens
// nothing, and Enter on an empty list opens nothing and calls no loader.
func TestLiveNilDetailAndEmptyListDoNothing(t *testing.T) {
	snap := frameSnapshot()
	var out bytes.Buffer
	l := testLoop(&snap, nil, &out)
	l.key(term.KeyEnter)
	if l.v.Mode != draw.ModeList {
		t.Errorf("Enter with no detail function: mode %v, want the list", l.v.Mode)
	}

	empty := board.Snapshot{Repo: snap.Repo}
	f := &fakeDetail{text: sixLines}
	l = testLoop(&empty, f.fn, &out)
	l.key(term.KeyEnter)
	if l.v.Mode != draw.ModeList || len(f.calls) != 0 {
		t.Errorf("Enter on an empty list: mode %v, loader calls %v, want nothing", l.v.Mode, f.calls)
	}
}

// TestLiveListEscAndCtrlCQuit: in the list Ctrl-C quits as q does, and Esc does
// nothing: it is the footer's way back, not a quit.
func TestLiveListEscAndCtrlCQuit(t *testing.T) {
	snap := frameSnapshot()
	var out bytes.Buffer
	l := testLoop(&snap, nil, &out)
	if l.key(term.KeyEsc) {
		t.Error("list: Esc quits")
	}
	if l.v.Mode != draw.ModeList {
		t.Errorf("list: Esc left the list: mode %v", l.v.Mode)
	}
	if !l.key(term.KeyQuit) {
		t.Error("list: Ctrl-C does not quit")
	}
	if !testLoop(&snap, nil, &out).key(term.KeyQ) {
		t.Error("list: q does not quit")
	}
}

// TestLiveDetailShowsTheTextByteForByte: the lines of the detail view, as the
// frame draws them without wrapping, are the loader's text byte for byte.
func TestLiveDetailShowsTheTextByteForByte(t *testing.T) {
	snap := frameSnapshot()
	text := "alpha\nbeta gamma\n\ndelta \"quoted\" ü\n"
	f := &fakeDetail{text: text}
	var out bytes.Buffer
	l := testLoop(&snap, f.fn, &out)
	l.size = func() (int, int) { return 100, 40 }
	l.key(term.KeyEnter)

	rows := strings.Split(draw.RenderDetail(l.v.Open, l.text, 0, 100, 40, false), "\n")
	n := len(draw.WrapDetail(text, 100))
	if got := strings.Join(rows[1:1+n], "\n"); got != text {
		t.Errorf("the lines shown are %q, want the text %q", got, text)
	}
}
