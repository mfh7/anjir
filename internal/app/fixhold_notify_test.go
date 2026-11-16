package app

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// TestFlowDepsArchitectNotify: the notifier refuses an empty pane and sends the
// line to the architect pane otherwise.
func TestFlowDepsArchitectNotify(t *testing.T) {
	s := &noticeSender{}
	useNoticeSender(t, s)
	repo := t.TempDir()
	l := mustLedger(t, repo)
	d, err := New(Opts{}).flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.ArchitectNotify == nil {
		t.Fatal("ArchitectNotify is nil")
	}
	if err := d.ArchitectNotify(context.Background(), "line"); err == nil || err.Error() != "no architect seat" {
		t.Fatalf("no pane: error = %v, want no architect seat", err)
	}
	if len(s.calls) != 0 {
		t.Fatalf("no pane: calls = %+v, want none", s.calls)
	}

	if err := l.SetSetting(architectPaneKey, "arch-pane"); err != nil {
		t.Fatal(err)
	}
	if err := d.ArchitectNotify(context.Background(), "line"); err != nil {
		t.Fatalf("notify: %v", err)
	}
	if len(s.calls) != 1 || s.calls[0].pane != "arch-pane" || s.calls[0].text != "line" {
		t.Fatalf("calls = %+v, want one to arch-pane with the line", s.calls)
	}
}
