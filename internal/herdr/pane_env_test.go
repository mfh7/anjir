package herdr

import (
	"context"
	"errors"
	"testing"
)

func TestNewPaneProjectEnv(t *testing.T) {
	env := []string{"FIRST=one", "SECOND="}

	t.Run("split", func(t *testing.T) {
		c, f := newFake(t, reply{out: splitReply}, reply{out: singlePaneLayout})
		c.PaneEnv = env
		id, err := c.NewPane(context.Background(), "/tmp/x")
		if err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if id != "w8:pG" {
			t.Fatalf("pane id = %q, want w8:pG", id)
		}
		want := []string{"pane", "split", "--current", "--direction", "right", "--ratio", "0.5",
			"--cwd", "/tmp/x", "--env", "DISABLE_AUTO_UPDATE=true",
			"--env", "FIRST=one", "--env", "SECOND=", "--no-focus"}
		if len(f.calls) != 2 || !equalArgs(f.calls[0], want) {
			t.Fatalf("args = %v, want %v", f.calls, want)
		}
	})

	t.Run("tab fallback", func(t *testing.T) {
		c, f := newFake(t,
			reply{err: errors.New("split boom")},
			reply{out: tabReply},
			reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pT","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`})
		c.PaneEnv = env
		id, err := c.NewPane(context.Background(), "/tmp/x")
		if err != nil {
			t.Fatalf("NewPane: %v", err)
		}
		if id != "w8:pT" {
			t.Fatalf("pane id = %q, want w8:pT", id)
		}
		want := []string{"tab", "create", "--cwd", "/tmp/x", "--env", "DISABLE_AUTO_UPDATE=true",
			"--env", "FIRST=one", "--env", "SECOND=", "--no-focus"}
		if len(f.calls) != 3 || !equalArgs(f.calls[1], want) {
			t.Fatalf("args = %v, want second call %v", f.calls, want)
		}
	})
}
