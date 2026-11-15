package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestWaitRecordsOpenTaskOnly: the wait is stored for an open task and refused
// for a blank text, an unknown task and a closed one.
func TestWaitRecordsOpenTaskOnly(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := l.NewTask("t", "one-shot", "b"); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.SetStatus("T-2", "done"); err != nil {
		t.Fatal(err)
	}
	l.Close()

	a := New(Opts{})
	line, err := a.Wait(repo, "T-1", "  review\nit ")
	if err != nil || !strings.HasPrefix(line, "recorded: waiting for T-1 at ") || !strings.HasSuffix(line, ": review it") {
		t.Fatalf("line %q err %v", line, err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		v, ok, _ := l.Setting(board.WaitKey("manager"))
		task, _, text, parsed := board.ParseWait(v)
		if !ok || !parsed || task != "T-1" || text != "review it" {
			t.Errorf("stored %q", v)
		}
	})
	for _, c := range []struct{ task, text, want string }{
		{"T-1", " \n", "blank"}, {"T-9", "x", "unknown task"}, {"T-2", "x", "not open"},
	} {
		if _, err := a.Wait(repo, c.task, c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", c.task, err, c.want)
		}
	}
}
