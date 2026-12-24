package app

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// stoppedBrief records a stopped task titled title whose brief round blocked.
func stoppedBrief(t *testing.T, l *ledger.Ledger, title string) string {
	t.Helper()
	id, err := l.NewTask(title, flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
		t.Fatal(err)
	}
	return id
}

// repeatRefusal is the exact refusal of a new brief round for the title of id.
func repeatRefusal(id string) string {
	return "run: " + id + " has the same title and stopped on a blocking brief review that no run answered; fix the brief once and launch it with --brief-fixed " + id + ", or close " + id + " before a new brief round"
}

// TestBriefRepeatRefusedUntilAnswered: briefLane refuses a new brief round for
// the title of a stopped task whose blocking brief verdict is unanswered, and
// passes every other case (GitHub issue #6).
func TestBriefRepeatRefusedUntilAnswered(t *testing.T) {
	ctx := context.Background()

	t.Run("same title refused", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "# CAP: x")
		_, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "patched", BriefOnly: true})
		if err == nil || err.Error() != repeatRefusal(id) {
			t.Fatalf("briefLane error = %v, want %q", err, repeatRefusal(id))
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "patched"}); err == nil || err.Error() != repeatRefusal(id) {
			t.Fatalf("full run error = %v, want %q", err, repeatRefusal(id))
		}
	})
	t.Run("other title passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "# CAP: x")
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: y", Prompt: "p", BriefOnly: true}); err != nil {
			t.Fatalf("briefLane: %v", err)
		}
	})
	t.Run("brief-fixed passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "# CAP: x")
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "patched", BriefFixed: id}); err != nil {
			t.Fatalf("briefLane with --brief-fixed: %v", err)
		}
	})
	t.Run("answered passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "# CAP: x")
		other, err := e.l.NewTask("# CAP: x", flow.TierOneShot, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.l.AddEvent(other, "verdict", "brief: gaps of "+id+" answered"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "p"}); err != nil {
			t.Fatalf("briefLane after the answer: %v", err)
		}
	})
	t.Run("claimed passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "# CAP: x")
		if won, err := e.l.Claim(flow.BriefFixedKey(id), "T-99", time.Hour); err != nil || !won {
			t.Fatalf("Claim = %v, %v", won, err)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "p"}); err != nil {
			t.Fatalf("briefLane after the claim: %v", err)
		}
	})
	t.Run("closed passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id := stoppedBrief(t, e.l, "# CAP: x")
		if err := e.l.SetStatus(id, "closed"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "p"}); err != nil {
			t.Fatalf("briefLane after the close: %v", err)
		}
	})
	t.Run("other stop passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		id, err := e.l.NewTask("# CAP: x", flow.TierOneShot, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.l.SetStatus(id, "stopped"); err != nil {
			t.Fatal(err)
		}
		if err := e.l.AddEvent(id, "verdict", "brief: OK"); err != nil {
			t.Fatal(err)
		}
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "p"}); err != nil {
			t.Fatalf("briefLane after a non-brief stop: %v", err)
		}
	})
	t.Run("empty title passes", func(t *testing.T) {
		e := newBriefLaneEnv(t)
		stoppedBrief(t, e.l, "")
		if _, err := e.a.briefLane(ctx, e.l, e.p, flow.Request{Prompt: "p"}); err != nil {
			t.Fatalf("briefLane with no title: %v", err)
		}
	})
}

// TestBriefRepeatAfterCorrection: a stopped task whose brief blocked and then
// passed does not hold back a new run with its title.
func TestBriefRepeatAfterCorrection(t *testing.T) {
	e := newBriefLaneEnv(t)
	id, err := e.l.NewTask("# CAP: x", flow.TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"brief: blocking: no timeout named", "brief: OK"} {
		if err := e.l.AddEvent(id, "verdict", line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.a.briefLane(context.Background(), e.l, e.p, flow.Request{Title: "# CAP: x", Prompt: "p"}); err != nil {
		t.Fatalf("briefLane after the correction: %v", err)
	}
}

// TestRunBriefOnlyRepeatStartsNothing: through App.Run, a repeat whose
// earlier checks all pass (a brief-only run, or a full run with its architect
// OK) is refused with the repeat text before any task is recorded or any worker
// runs; a full run without an OK is refused by the OK guard first, which also
// starts nothing.
func TestRunBriefOnlyRepeatStartsNothing(t *testing.T) {
	file, _ := briefSHAs(briefTask)
	for _, tt := range []struct {
		name      string
		briefOnly bool
		ok        bool
		want      func(first string) string
	}{
		{"brief-only repeat", true, false, repeatRefusal},
		{"full run with OK repeat", false, true, repeatRefusal},
		{"full run without OK: the OK guard wins", false, false, func(string) string { return briefRefusal(briefTask) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var first string
			a, repo, _, ran := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
				first = stoppedBrief(t, l, "Brief")
				if tt.ok {
					addBriefOK(t, l, file[:8])
				}
			})
			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask, BriefOnly: tt.briefOnly})
			if want := tt.want(first); err == nil || err.Error() != want {
				t.Fatalf("Run error = %v, want %q", err, want)
			}
			if id != "" || taskCount(t, repo) != 1 || *ran {
				t.Errorf("refused run left id %q, %d tasks (want the first only), ran %v", id, taskCount(t, repo), *ran)
			}
		})
	}
}
