package herdr

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestMutationsRebalanceAfterSuccess(t *testing.T) {
	layout1 := `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`
	c, f := newFake(t, reply{out: splitReply}, reply{out: layout1})
	id, err := c.NewPane(context.Background(), "/tmp/x")
	if err != nil || id != "w8:pG" {
		t.Fatalf("NewPane=(%q,%v)", id, err)
	}
	if len(f.calls) != 2 || !equalArgs(f.calls[1], []string{"pane", "layout", "--pane", id}) {
		t.Fatalf("NewPane calls=%v", f.calls)
	}

	before := `{"result":{"layout":{"panes":[{"pane_id":"closing","rect":{"x":0,"y":0,"width":100,"height":50}},{"pane_id":"stay","rect":{"x":0,"y":50,"width":100,"height":50}}]}}}`
	after := `{"result":{"layout":{"panes":[{"pane_id":"stay","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`
	c, f = newFake(t, reply{out: before}, reply{out: `{"result":{"type":"ok"}}`}, reply{out: after})
	if err := c.ClosePane(context.Background(), "closing"); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 || !equalArgs(f.calls[1], []string{"pane", "close", "closing"}) || !equalArgs(f.calls[2], []string{"pane", "layout", "--pane", "stay"}) {
		t.Fatalf("ClosePane calls=%v", f.calls)
	}
}

func TestClosePaneIgnoresRebalanceError(t *testing.T) {
	before := `{"result":{"layout":{"panes":[{"pane_id":"closing","rect":{"x":0,"y":0,"width":100,"height":50}},{"pane_id":"stay","rect":{"x":0,"y":50,"width":100,"height":50}}]}}}`
	gone := errors.New(`herdr: {"error":{"code":"pane_not_found","message":"pane not found"}}`)
	c, f := newFake(t, reply{out: before}, reply{out: `{"result":{"type":"ok"}}`}, reply{err: gone})
	if err := c.ClosePane(context.Background(), "closing"); err != nil {
		t.Fatalf("ClosePane=%v, want nil", err)
	}
	if len(f.calls) < 2 || !equalArgs(f.calls[1], []string{"pane", "close", "closing"}) {
		t.Fatalf("ClosePane calls=%v", f.calls)
	}
}

func TestNewPaneIgnoresRebalanceError(t *testing.T) {
	boom := errors.New("resize boom")
	multi := `{"result":{"layout":{"panes":[{"pane_id":"a","rect":{"x":0,"y":0,"width":100,"height":20}},{"pane_id":"w8:pG","rect":{"x":0,"y":20,"width":100,"height":80}}]}}}`
	c, _ := newFake(t, reply{out: splitReply}, reply{out: multi}, reply{err: boom})
	id, err := c.NewPane(context.Background(), "/tmp/x")
	if id != "w8:pG" || err != nil {
		t.Fatalf("NewPane=(%q,%v)", id, err)
	}
}

func TestNewPaneTabIgnoresRebalanceError(t *testing.T) {
	boom := errors.New("resize boom")
	multi := `{"result":{"layout":{"panes":[{"pane_id":"a","rect":{"x":0,"y":0,"width":100,"height":20}},{"pane_id":"w8:pT","rect":{"x":0,"y":20,"width":100,"height":80}}]}}}`
	c, _ := newFake(t,
		reply{err: errors.New("split boom")},
		reply{out: tabReply}, reply{out: multi}, reply{err: boom})
	id, err := c.NewPane(context.Background(), "/tmp/x")
	if id != "w8:pT" || err != nil {
		t.Fatalf("NewPane=(%q,%v)", id, err)
	}
}

func TestRebalanceErrorTextIncludesResize(t *testing.T) { // ensure wrapped operation context remains useful
	boom := errors.New("resize boom")
	f := simColumn([]int{20, 80})
	f.failResize = boom
	err := New(f).Rebalance(context.Background(), "p0")
	if err == nil || !strings.Contains(err.Error(), "pane resize") {
		t.Fatal(fmt.Errorf("error=%v", err))
	}
}
