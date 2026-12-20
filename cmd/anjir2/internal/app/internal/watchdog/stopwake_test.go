package watchdog

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// stopWakeBase builds an Input whose wake facts are due at once: the manager
// idles 25 minutes with one active ticket, the threshold is 20 minutes and two
// attempts, and no open task or live run distracts the other rows.
func stopWakeBase(now time.Time) Input {
	idleSince := now.Add(-25 * time.Minute)
	return Input{
		Now:                now,
		ManagerIdle:        true,
		ActiveTasks:        1,
		ManagerIdleSince:   idleSince,
		ManagerWakeAfter:   20 * time.Minute,
		ManagerWakeRetries: 2,
		ManagerWakePeriod:  idleSince,
	}
}

func TestEvaluate_StopWakeFires(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	t.Run("due", func(t *testing.T) {
		in := stopWakeBase(now)
		actions := Evaluate(in)
		if len(actions) != 1 {
			t.Fatalf("expected 1 action, got %d: %+v", len(actions), actions)
		}
		a := actions[0]
		if a.Kind != "wake" {
			t.Errorf("Kind = %q, want wake", a.Kind)
		}
		if a.Text != ManagerWakeText {
			t.Errorf("Text = %q, want ManagerWakeText whole", a.Text)
		}
		if a.Reason != "manager idle with active tickets, no TERHALANG report" {
			t.Errorf("Reason = %q", a.Reason)
		}
		if a.Pane != "" || a.RunID != 0 || a.Task != "" {
			t.Errorf("the wake names no pane, run or task: %+v", a)
		}
		if !a.WakePeriod.Equal(in.ManagerIdleSince) {
			t.Errorf("WakePeriod = %v, want the episode start %v", a.WakePeriod, in.ManagerIdleSince)
		}
	})

	t.Run("not yet due", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerIdleSince = now.Add(-19 * time.Minute)
		in.ManagerWakePeriod = in.ManagerIdleSince
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("expected no action before the threshold, got %+v", actions)
		}
	})

	t.Run("row off without threshold", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakeAfter = 0
		in.ManagerWakePeriod = time.Time{}
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("zero threshold must switch the row off, got %+v", actions)
		}
	})

	t.Run("not idle", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerIdle = false
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a working manager is not woken, got %+v", actions)
		}
	})

	t.Run("no active ticket", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ActiveTasks = 0
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("no active ticket, no wake, got %+v", actions)
		}
	})

	t.Run("ready counts active", func(t *testing.T) {
		// A ready-only repository: OpenTasks counts 0, ActiveTasks counts 1.
		in := stopWakeBase(now)
		in.OpenTasks = 0
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "wake" {
			t.Fatalf("a ready task is active for the wake rule, got %+v", actions)
		}
	})

	t.Run("unknown idle start", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerIdleSince = time.Time{}
		in.ManagerWakePeriod = time.Time{}
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("an unknown idle start is unknown idle, got %+v", actions)
		}
	})

	t.Run("run gap is not idle", func(t *testing.T) {
		// The row (f) clock: idleness runs from managerIdleStart, so a run that
		// was live 10 minutes ago resets the wake clock.
		in := stopWakeBase(now)
		in.LastRunLive = now.Add(-10 * time.Minute)
		in.ManagerWakePeriod = in.LastRunLive
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a gap after a live run is not 20 idle minutes, got %+v", actions)
		}
	})

	t.Run("stale episode facts", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakePeriod = now.Add(-90 * time.Minute)
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("facts dated from another episode must not fire, got %+v", actions)
		}
	})

	t.Run("further wake paced by last row", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 1
		in.ManagerLastWake = now.Add(-10 * time.Minute)
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a second wake waits another full threshold, got %+v", actions)
		}
		in.ManagerLastWake = now.Add(-20 * time.Minute)
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "wake" {
			t.Fatalf("a second wake is due after another full threshold, got %+v", actions)
		}
	})

	t.Run("failed first attempt paces too", func(t *testing.T) {
		// T-1290 finding 2 as the rule sees it: a failed Prompt spends no
		// attempt (ManagerWakes stays 0) but writes a wake-related row
		// (ManagerLastWake stored), so the row paces whenever one is known,
		// before any attempt was ever accepted — never one wake per tick.
		in := stopWakeBase(now)
		in.ManagerLastWake = now.Add(-5 * time.Minute) // a first failed row
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a failed row must pace the next wake even with no accepted attempt, got %+v", actions)
		}
		in.ManagerLastWake = now.Add(-20 * time.Minute)
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "wake" {
			t.Fatalf("after a full threshold past a failed row the wake is due, got %+v", actions)
		}
	})

	t.Run("true first attempt fires unpaced", func(t *testing.T) {
		// No wake-related row at all (zero ManagerLastWake, zero ManagerWakes):
		// the first attempt may fire on the tick the threshold is due.
		in := stopWakeBase(now)
		in.ManagerWakes = 0
		in.ManagerLastWake = time.Time{}
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "wake" {
			t.Fatalf("a true first attempt wakes at the threshold, got %+v", actions)
		}
	})

	t.Run("unknown last row fails closed", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 1
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("attempts spent with no known last row: no wake, got %+v", actions)
		}
	})

	t.Run("open decision holds", func(t *testing.T) {
		in := stopWakeBase(now)
		in.DecisionOpen = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("an open decision or wait mark holds the wake, got %+v", actions)
		}
	})
}

func TestEvaluate_StopWakeRetryCap(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	wantReason := func(in Input) string {
		return "manager idle with active tickets after " +
			strconv.Itoa(in.ManagerWakeRetries) + " wakes (since " +
			in.ManagerWakePeriod.Format(time.RFC3339) + ")"
	}

	t.Run("attempts spent escalate", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 2
		in.ManagerLastWake = now.Add(-25 * time.Minute)
		actions := Evaluate(in)
		if len(actions) != 1 {
			t.Fatalf("expected 1 action, got %+v", actions)
		}
		a := actions[0]
		if a.Kind != "stopwake-escalate" {
			t.Errorf("Kind = %q, want stopwake-escalate", a.Kind)
		}
		if a.Reason != wantReason(in) {
			t.Errorf("Reason = %q, want %q", a.Reason, wantReason(in))
		}
		if a.Text != "" || !a.WakePeriod.Equal(in.ManagerWakePeriod) {
			t.Errorf("escalate carries no text and the episode period: %+v", a)
		}
	})

	t.Run("one attempt left still wakes", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 1
		in.ManagerLastWake = now.Add(-20 * time.Minute)
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "wake" {
			t.Fatalf("a free attempt wakes, never escalates: %+v", actions)
		}
	})

	t.Run("zero retries never types", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakeRetries = 0
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Kind != "stopwake-escalate" {
			t.Fatalf("retries 0: the exhausted escalate stands, got %+v", actions)
		}
		if !strings.Contains(actions[0].Reason, "after 0 wakes (since ") {
			t.Errorf("Reason = %q", actions[0].Reason)
		}
	})

	t.Run("re-offered while spent", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 2
		first := Evaluate(in)
		in2 := in
		in2.Now = in.Now.Add(5 * time.Minute)
		second := Evaluate(in2)
		if len(first) != 1 || len(second) != 1 || second[0].Kind != "stopwake-escalate" {
			t.Fatalf("the rule re-offers the escalate; the executor gates it once per episode: %v %v", first, second)
		}
	})

	t.Run("spent but not due", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerWakes = 2
		in.ManagerIdleSince = now.Add(-10 * time.Minute)
		in.ManagerWakePeriod = in.ManagerIdleSince
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("before the threshold nothing fires even with attempts spent, got %+v", actions)
		}
	})
}

func TestEvaluate_ManagerBlockedHolds(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	t.Run("blocked holds the wake", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerBlocked = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a readable TERHALANG block holds the wake, got %+v", actions)
		}
	})

	t.Run("blocked skips the unreasoned row", func(t *testing.T) {
		in := stopWakeBase(now)
		in.OpenTasks = 2
		in.UnreasonedIdle = now.Add(-5 * time.Minute)
		base := Evaluate(in)
		if len(base) != 2 || base[0].Text != UnreasonedNudgeText {
			t.Fatalf("without the block the unreasoned row and the wake both act, got %+v", base)
		}
		in.ManagerBlocked = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("the block must also skip the unreasoned nudge, got %+v", actions)
		}
	})

	t.Run("blocked skips row f", func(t *testing.T) {
		in := stopWakeBase(now)
		in.OpenTasks = 2
		in.StallAfter = 10 * time.Minute
		base := Evaluate(in)
		if len(base) != 2 || base[0].Text != "what next?" {
			t.Fatalf("without the block row (f) and the wake both act, got %+v", base)
		}
		in.ManagerBlocked = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("the block must also skip the row (f) nudge, got %+v", actions)
		}
	})

	t.Run("blocked skips the stop nudge", func(t *testing.T) {
		in := stopWakeBase(now)
		in.OpenTasks = 2
		in.NewestStatus = "stopped"
		in.NewestFinished = "T-9"
		base := Evaluate(in)
		if len(base) != 2 || base[0].Reason != "manager idle with no open task after T-9" ||
			base[1].Kind != "wake" {
			t.Fatalf("without the block the stopped-task nudge and the wake act, got %+v", base)
		}
		in.ManagerBlocked = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("the block must skip the stop nudge too, got %+v", actions)
		}
	})

	t.Run("blocked does not hold the all-idle row", func(t *testing.T) {
		// The reachable C4 case: a blocked fact with active work (ActiveTasks
		// stays 1) — the wake is held, the all-idle row still fires.
		in := stopWakeBase(now)
		in.ManagerBlocked = true
		in.IdlePeriod = now.Add(-30 * time.Minute)
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Reason != "everything is idle with no open task" {
			t.Fatalf("the no-open-task branch is not gated by ManagerBlocked, got %+v", actions)
		}
	})

	t.Run("blocked does not hold run rows", func(t *testing.T) {
		// ActiveTasks stays 1: a blocked manager with active work never gates
		// the writer/reviewer rows (issue acceptance 3).
		in := stopWakeBase(now)
		in.ManagerBlocked = true
		in.Runs = []Run{{RunID: 7, Task: "T-7", Pane: "writer", Status: "idle",
			LastOutput: now.Add(-30 * time.Minute)}}
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Reason != "agent idle without report" {
			t.Fatalf("run rows are not gated by ManagerBlocked, got %+v", actions)
		}
	})
}

func TestEvaluate_ManagerAPIErrorHoldsWake(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	t.Run("provider hold holds the wake", func(t *testing.T) {
		in := stopWakeBase(now)
		in.ManagerAPIError = true
		if actions := Evaluate(in); len(actions) != 0 {
			t.Fatalf("a non-empty seat api-error holds the wake, got %+v", actions)
		}
	})

	t.Run("hold is wake-only", func(t *testing.T) {
		// Row (f) keeps its own rules: the #60 hold gates the wake only.
		in := stopWakeBase(now)
		in.OpenTasks = 2
		in.StallAfter = 10 * time.Minute
		in.ManagerAPIError = true
		actions := Evaluate(in)
		if len(actions) != 1 || actions[0].Text != "what next?" {
			t.Fatalf("the api-error hold is wake-only, row (f) must stand: %+v", actions)
		}
	})

	t.Run("without the hold both act", func(t *testing.T) {
		in := stopWakeBase(now)
		in.OpenTasks = 2
		in.StallAfter = 10 * time.Minute
		actions := Evaluate(in)
		if len(actions) != 2 || actions[1].Kind != "wake" {
			t.Fatalf("without the api-error fact both rows act: %+v", actions)
		}
	})
}

func TestEvaluate_StopWakeEscalateKind(t *testing.T) {
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	if n := len([]rune(ManagerWakeText)); n != 263 {
		t.Errorf("ManagerWakeText is %d runes, want 263", n)
	}
	if EventManagerWake != "manager-wake" {
		t.Errorf("EventManagerWake = %q", EventManagerWake)
	}
	if strings.HasPrefix(EventManagerWake, EventManagerNudge) {
		t.Error("a manager-wake row must not read as a manager-nudge: row (f)'s cap math counts that prefix only")
	}
	// C5's stale decider matches the first 32 runes of the text after trimming
	// the shared-seat tag; pin the prefix here so it cannot drift.
	if got := string([]rune(ManagerWakeText)[:32]); got != "anjir2: a ticket is still active" {
		t.Errorf("stale prefix = %q", got)
	}
	// The binding prompt, asserted against a literal written in THIS test and
	// not derived from the production const: an edit anywhere in the text
	// fails, even at equal rune length.
	const wantPrompt = "anjir2: a ticket is still active and you idle with no TERHALANG report: do the next step now, or stop in the blocked format: TERHALANG: <one sentence: the cause> BUTUH: <one sentence: the decision or access needed> SUDAH DICOBA: <what was tried, with each result>"
	if ManagerWakeText != wantPrompt {
		t.Errorf("ManagerWakeText drifted from the binding literal:\n got %q\nwant %q", ManagerWakeText, wantPrompt)
	}

	wake := Evaluate(stopWakeBase(now))
	if len(wake) != 1 || wake[0].Kind != "wake" || wake[0].Text != wantPrompt {
		t.Fatalf("wake kind string and typed text: %+v", wake)
	}
	in := stopWakeBase(now)
	in.ManagerWakes = 2
	in.ManagerLastWake = now.Add(-25 * time.Minute)
	esc := Evaluate(in)
	if len(esc) != 1 || esc[0].Kind != "stopwake-escalate" {
		t.Fatalf("escalate kind string: %+v", esc)
	}
	if !strings.HasPrefix(esc[0].Reason, "manager idle with active tickets after ") {
		t.Errorf("escalate prefix = %q", esc[0].Reason)
	}

	// Every pre-existing action leaves WakePeriod zero.
	old := Input{Now: now, StallAfter: 10 * time.Minute, ManagerIdle: true,
		OpenTasks: 2, ManagerIdleSince: now.Add(-25 * time.Minute)}
	actions := Evaluate(old)
	if len(actions) != 1 || actions[0].Kind != "nudge" || !actions[0].WakePeriod.IsZero() {
		t.Fatalf("row (f) is unchanged and carries no wake period: %+v", actions)
	}
}
