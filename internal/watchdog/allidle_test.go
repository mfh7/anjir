package watchdog

import (
	"testing"
	"time"
)

// TestEvaluateAllIdleRow: the row nudges only with a due period, no open task
// and an idle manager; it never escalates, and it settles the newest finished
// task so the old row does not follow it.
func TestEvaluateAllIdleRow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	start := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	base := Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start, NewestFinished: "T-5", NudgedAfter: "T-5"}

	got := Evaluate(base)
	if len(got) != 1 || got[0].Kind != "nudge" || got[0].Text != IdleNudgeText || !got[0].IdlePeriod.Equal(start) || got[0].FinishedID != "" {
		t.Fatalf("actions = %+v, want one all-idle nudge", got)
	}

	pending := base
	pending.NudgedAfter = "T-4"
	got = Evaluate(pending)
	if len(got) != 1 || got[0].FinishedID != "T-5" || !got[0].IdlePeriod.Equal(start) {
		t.Fatalf("actions = %+v, want one nudge that settles T-5", got)
	}

	for name, mutate := range map[string]func(*Input){
		"no period":    func(in *Input) { in.IdlePeriod = time.Time{} },
		"open task":    func(in *Input) { in.OpenTasks = 1 },
		"manager busy": func(in *Input) { in.ManagerIdle = false },
	} {
		in := base
		mutate(&in)
		for _, a := range Evaluate(in) {
			if a.Text == IdleNudgeText {
				t.Errorf("%s: unexpected all-idle nudge %+v", name, a)
			}
		}
	}
}

// TestEvaluateAllIdleWithLiveIdleWorker: a live worker whose pane is idle does
// not stop the all-idle nudge; the old finished-task row still needs no run.
func TestEvaluateAllIdleWithLiveIdleWorker(t *testing.T) {
	start := time.Date(2026, 11, 14, 21, 18, 0, 0, time.UTC)
	in := Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start, Runs: []Run{{Task: "T-9", Status: "idle", ReportFiled: true}}}
	var nudges int
	for _, a := range Evaluate(in) {
		if a.Text == IdleNudgeText {
			nudges++
		}
	}
	if nudges != 1 {
		t.Fatalf("all-idle nudges = %d, want 1", nudges)
	}
}

// TestAllIdleNamesStillStopped: the all-idle text lists the tasks still
// stopped, and is the constant alone when none is.
func TestAllIdleNamesStillStopped(t *testing.T) {
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	in := Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start}
	if got := Evaluate(in); len(got) != 1 || got[0].Text != IdleNudgeText {
		t.Fatalf("none stopped: %+v, want the constant alone", got)
	}
	in.Stopped = []StoppedTask{{ID: "T-9", Reason: "stalled twice"}, {ID: "T-7"}}
	want := IdleNudgeText + "; still stopped: T-9 (stalled twice), T-7"
	if got := Evaluate(in); len(got) != 1 || got[0].Text != want {
		t.Fatalf("two stopped: %+v, want text %q", got, want)
	}
}
