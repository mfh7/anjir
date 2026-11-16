package loop_test

import (
	"errors"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

func newManagerDialogFixture(t *testing.T) *observerFixture {
	t.Helper()
	f := newObserverFixture(t, time.Date(2026, 11, 13, 20, 0, 0, 0, time.UTC))
	f.manager.configured = true
	f.manager.pane = "w1:p1"
	return f
}

func TestObserverManagerDialogOnlyWhenBlocked(t *testing.T) {
	f := newManagerDialogFixture(t)
	f.panes.tails["w1:p1"] = "Which colour?\n1. Blue\n2. Green"
	for _, status := range []string{"idle", "working", "done", "unknown", ""} {
		f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: status}
		if res := f.tick(t); res.ManagerDialog != nil {
			t.Fatalf("status %q: ManagerDialog = %+v, want nil", status, res.ManagerDialog)
		}
	}
	if len(f.panes.tailed) != 0 {
		t.Fatalf("tails read = %v, want none unless blocked", f.panes.tailed)
	}

	f.manager.state = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
	res := f.tick(t)
	md := res.ManagerDialog
	if md == nil || md.Pane != "w1:p1" || md.Question == nil || len(md.Question.Options) != 2 || md.Question.Worktree != "" {
		t.Fatalf("ManagerDialog = %+v, want the two-option dialog of pane w1:p1", md)
	}
}

func TestObserverManagerDialogPermissionKind(t *testing.T) {
	f := newManagerDialogFixture(t)
	f.manager.state = loop.PaneState{Exists: true, Status: "blocked"}
	f.panes.tails["w1:p1"] = "Do you want to proceed?\n1. Yes\n2. No"
	if md := f.tick(t).ManagerDialog; md == nil || md.Question.Kind != "permission" {
		t.Fatalf("ManagerDialog = %+v, want a permission question", md)
	}
}

func TestObserverManagerDialogUnreadableTail(t *testing.T) {
	f := newManagerDialogFixture(t)
	f.manager.state = loop.PaneState{Exists: true, Status: "blocked"}
	f.panes.tailErr["w1:p1"] = errors.New("boom")
	md := f.tick(t).ManagerDialog
	if md == nil || md.Question != nil || md.ReadErr == "" {
		t.Fatalf("ManagerDialog = %+v, want a read error and no question", md)
	}
}

// TestObserverManagerDialogNeverReadsTheArchitect: a blocked architect pane is
// neither asked for its state nor for its tail by the manager dialog step.
func TestObserverManagerDialogNeverReadsTheArchitect(t *testing.T) {
	f := newManagerDialogFixture(t)
	f.panes.states["w1:p9"] = loop.PaneState{Exists: true, HasAgent: true, Status: "blocked"}
	f.panes.tails["w1:p9"] = "Which colour?\n1. Blue\n2. Green"
	f.manager.state = loop.PaneState{Exists: true, Status: "idle"}
	for i := 0; i < 3; i++ {
		if res := f.tick(t); res.ManagerDialog != nil {
			t.Fatalf("ManagerDialog = %+v, want nil while only the architect is blocked", res.ManagerDialog)
		}
	}
	f.manager.state = loop.PaneState{Exists: true, Status: "blocked"}
	f.panes.tails["w1:p1"] = "Which size?\n1. S\n2. L"
	f.tick(t)
	for _, p := range f.panes.tailed {
		if p == "w1:p9" {
			t.Fatalf("tails read = %v, want the architect pane never read", f.panes.tailed)
		}
	}
}

// TestObserverManagerDialogTooLong: a tail longer than the kept text is marked
// too long, a short one is not.
func TestObserverManagerDialogKeepsTheFullTail(t *testing.T) {
	f := newManagerDialogFixture(t)
	f.manager.state = loop.PaneState{Exists: true, Status: "blocked"}
	long := "May I push these changes?\n"
	for i := 0; i < 30; i++ {
		long += "a harmless detail line here\n"
	}
	long += "1. Blue\n2. Green"
	f.panes.tails["w1:p1"] = long
	md := f.tick(t).ManagerDialog
	if md == nil || !md.TooLong || md.Question == nil {
		t.Fatalf("ManagerDialog = %+v, want TooLong", md)
	}
	f.panes.tails["w1:p1"] = "Which colour?\n1. Blue\n2. Green"
	if md := f.tick(t).ManagerDialog; md == nil || md.TooLong {
		t.Fatalf("ManagerDialog = %+v, want a short dialog not marked too long", md)
	}
}
