package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// stoppedTask creates a task and leaves it stopped.
func stoppedTask(t *testing.T, l *ledger.Ledger, title string) string {
	t.Helper()
	id, err := l.NewTask(title, "one-shot", "t/"+title)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCloseCauseRecordsEvent(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
	})
	if err := New(Opts{}).CloseWithCause(repo, "T-1", "writer", "the writer broke it"); err != nil {
		t.Fatalf("CloseWithCause: %v", err)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		task, err := l.Task("T-1")
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != "closed" {
			t.Fatalf("status = %q, want closed", task.Status)
		}
		events, err := l.Events("T-1")
		if err != nil {
			t.Fatal(err)
		}
		var causes, closes []string
		for _, e := range events {
			switch e.Kind {
			case "cause":
				causes = append(causes, e.Line)
			case "close":
				closes = append(closes, e.Line)
			}
		}
		if len(causes) != 1 || causes[0] != "writer" {
			t.Fatalf("cause events = %q, want one writer", causes)
		}
		if len(closes) != 1 || closes[0] != "the writer broke it" {
			t.Fatalf("close events = %q, want the reason", closes)
		}
	})
}

func TestCloseCauseRefusesUnknown(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
	})
	err := New(Opts{}).CloseWithCause(repo, "T-1", "bogus", "")
	if err == nil {
		t.Fatal("unknown cause: want an error")
	}
	for _, want := range []string{"brief", "scope", "design", "writer", "outside"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want the cause list with %q", err, want)
		}
	}
	if !strings.Contains(err.Error(), "unknown cause") {
		t.Errorf("error = %q, want the unknown cause before the empty reason", err)
	}
	if err := New(Opts{}).CloseWithCause(repo, "T-1", "scope", ""); err == nil {
		t.Fatal("empty reason: want an error")
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		task, err := l.Task("T-1")
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != "stopped" {
			t.Fatalf("status = %q, want stopped", task.Status)
		}
		events, err := l.Events("T-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 0 {
			t.Fatalf("events = %+v, want none", events)
		}
	})
}

func TestCloseCauseChecksBeforeLedger(t *testing.T) {
	repo := t.TempDir()
	if err := New(Opts{}).CloseWithCause(repo, "T-1", "bogus", ""); err == nil || !strings.Contains(err.Error(), "unknown cause") {
		t.Fatalf("unknown cause error = %v, want the unknown cause first", err)
	}
	if err := New(Opts{}).CloseWithCause(repo, "T-1", "scope", ""); err == nil || !strings.Contains(err.Error(), "reason is empty") {
		t.Fatalf("empty reason error = %v, want a refusal before the ledger opens", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
		t.Fatalf("ledger stat = %v, want no ledger file", err)
	}
}

func TestCloseCauseNeedsStopped(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		if _, err := l.NewTask("open", "one-shot", "t/open"); err != nil {
			t.Fatal(err)
		}
		done, err := l.NewTask("done", "one-shot", "t/done")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(done, "done"); err != nil {
			t.Fatal(err)
		}
	})
	for _, id := range []string{"T-1", "T-2"} {
		if err := New(Opts{}).CloseWithCause(repo, id, "scope", "why"); err == nil {
			t.Fatalf("%s: want a refusal", id)
		}
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		for id, want := range map[string]string{"T-1": "open", "T-2": "done"} {
			task, err := l.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			if task.Status != want {
				t.Fatalf("%s status = %q, want %q", id, task.Status, want)
			}
			events, err := l.Events(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(events) != 0 {
				t.Fatalf("%s events = %+v, want none", id, events)
			}
		}
	})
}

func TestStatusShowsCause(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	withLedger(t, repo, func(l *ledger.Ledger) {
		scope := stoppedTask(t, l, "scope stop")
		unset := stoppedTask(t, l, "unset stop")
		stoppedTask(t, l, "no cause")
		if _, err := l.NewTask("open task", "one-shot", "t/open"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(scope, "cause", "scope"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(unset, "cause", "unset"); err != nil {
			t.Fatal(err)
		}
	})
	got := runStatus(t, repo)
	for _, want := range []string{
		"T-1  stopped  scope stop (cause: scope)\n",
		"T-2  stopped  unset stop (cause not set)\n",
		"T-3  stopped  no cause (cause not set)\n",
		"T-4  open  open task\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("status lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "T-4  open  open task (cause") {
		t.Errorf("an open task carries a cause suffix:\n%s", got)
	}
}
