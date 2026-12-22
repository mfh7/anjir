package watchdog

import (
	"strings"
	"testing"
	"time"
)

// finishedFixture is an idle manager with no open task and no run, after a
// finished task. The clock is fixed by the test, not by the wall clock.
func finishedFixture(now time.Time) Input {
	return Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		OpenTasks:        0,
		ManagerIdleSince: now.Add(-20 * time.Minute),
		NewestFinished:   "T-5",
	}
}

// TestEvaluate_RowF_NoOpenTask_Finished is the table for row (f) with no open
// task (D-10): one nudge per finished task, after the stall bound, and never
// an escalate.
func TestEvaluate_RowF_NoOpenTask_Finished(t *testing.T) {
	now := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		mutate  func(in *Input)
		wantNum int
		wantAct string
	}{
		{
			name:    "nudges after the bound with the exact text",
			mutate:  func(in *Input) {},
			wantNum: 1,
			wantAct: "nudge",
		},
		{
			name: "no nudge before 60 s",
			mutate: func(in *Input) {
				in.ManagerIdleSince = now.Add(-59 * time.Second)
			},
			wantNum: 0,
		},
		{
			name: "same id already stored: no nudge",
			mutate: func(in *Input) {
				in.NudgedAfter = "T-5"
			},
			wantNum: 0,
		},
		{
			name: "newer finished id nudges again",
			mutate: func(in *Input) {
				in.NewestFinished = "T-6"
				in.NudgedAfter = "T-5"
			},
			wantNum: 1,
			wantAct: "nudge",
		},
		{
			name: "differing ids nudge; numeric order of T-100 over T-99 is the observer's job",
			mutate: func(in *Input) {
				in.NewestFinished = "T-100"
				in.NudgedAfter = "T-99"
			},
			wantNum: 1,
			wantAct: "nudge",
		},
		{
			name: "no finished task yet: no nudge",
			mutate: func(in *Input) {
				in.NewestFinished = ""
			},
			wantNum: 0,
		},
		{
			name: "a live run: no nudge from this branch",
			mutate: func(in *Input) {
				in.Runs = []Run{{RunID: 1, Task: "T-7", Pane: "p1", Status: "working"}}
			},
			wantNum: 0,
		},
		{
			name: "manager not idle: no nudge",
			mutate: func(in *Input) {
				in.ManagerIdle = false
			},
			wantNum: 0,
		},
		{
			name: "zero ManagerIdleSince: no nudge",
			mutate: func(in *Input) {
				in.ManagerIdleSince = time.Time{}
			},
			wantNum: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := finishedFixture(now)
			tt.mutate(&in)
			actions := Evaluate(in)
			if len(actions) != tt.wantNum {
				t.Fatalf("got %d actions, want %d: %+v", len(actions), tt.wantNum, actions)
			}
			if tt.wantNum == 0 {
				return
			}
			got := actions[0]
			if got.Kind != tt.wantAct {
				t.Fatalf("Kind = %q, want %q", got.Kind, tt.wantAct)
			}
			wantID := in.NewestFinished
			if want := "what next? (" + wantID + " finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"; got.Text != want {
				t.Errorf("Text = %q, want %q", got.Text, want)
			}
			if got.Reason != "manager idle with no open task after "+wantID {
				t.Errorf("Reason = %q", got.Reason)
			}
			if got.FinishedID != wantID {
				t.Errorf("FinishedID = %q, want %q", got.FinishedID, wantID)
			}
			if got.Pane != "" {
				t.Errorf("Pane = %q, want empty (manager nudge)", got.Pane)
			}
		})
	}
}

// TestEvaluate_RowF_NoOpenTask_Wait is the timing of the no-open-task nudge
// (D-14): 60 s after the manager starts waiting, or the full stall bound while
// the manager screen shows background work. A custom StallAfter is honoured.
func TestEvaluate_RowF_NoOpenTask_Wait(t *testing.T) {
	start := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		stallAfter time.Duration
		background bool
		idle       time.Duration
		wantNudge  bool
	}{
		{"59 s without background: none", 0, false, 59 * time.Second, false},
		{"60 s exactly without background: nudge", 0, false, 60 * time.Second, true},
		{"5 min with background: none", 0, true, 5 * time.Minute, false},
		{"9m59s with background: none", 0, true, 10*time.Minute - time.Second, false},
		{"10 min with background: nudge", 0, true, 10 * time.Minute, true},
		{"custom StallAfter 3 min, background: none at 2m59s", 3 * time.Minute, true, 3*time.Minute - time.Second, false},
		{"custom StallAfter 3 min, background: nudge at 3 min", 3 * time.Minute, true, 3 * time.Minute, true},
		{"custom StallAfter 3 min, no background: nudge at 60 s", 3 * time.Minute, false, 60 * time.Second, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := start.Add(tt.idle)
			in := finishedFixture(now)
			in.StallAfter = tt.stallAfter
			in.ManagerBackground = tt.background
			in.ManagerIdleSince = start
			got := Evaluate(in)
			if gotNudge := len(got) == 1 && got[0].Kind == "nudge"; gotNudge != tt.wantNudge {
				t.Fatalf("after %v: nudge = %v, want %v: %+v", tt.idle, gotNudge, tt.wantNudge, got)
			}
		})
	}
}

// TestEvaluate_RowF_NoOpenTask_BackgroundNeverEscalates proves a manager with
// background work also never escalates on this branch.
func TestEvaluate_RowF_NoOpenTask_BackgroundNeverEscalates(t *testing.T) {
	start := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	for _, nudges := range []int{0, 1, 5} {
		for _, idle := range []time.Duration{time.Minute, 10 * time.Minute, 20 * time.Minute, 2 * time.Hour} {
			in := finishedFixture(start.Add(idle))
			in.ManagerBackground = true
			in.ManagerIdleSince = start
			in.ManagerNudges = nudges
			for _, a := range Evaluate(in) {
				if a.Kind == "escalate" {
					t.Fatalf("nudges=%d after %v with background: escalate %+v", nudges, idle, a)
				}
			}
		}
	}
}

// TestEvaluate_RowF_NoOpenTask_NeverEscalates proves the branch never escalates,
// however long the manager stays idle and however many nudges the episode has
// counted.
func TestEvaluate_RowF_NoOpenTask_NeverEscalates(t *testing.T) {
	start := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	bound := 10 * time.Minute
	for _, nudges := range []int{0, 1, 5} {
		for step := range 100 {
			now := start.Add(time.Duration(step) * bound / 10)
			in := finishedFixture(now)
			in.StallAfter = bound
			in.ManagerIdleSince = start
			in.ManagerNudges = nudges
			for _, a := range Evaluate(in) {
				if a.Kind == "escalate" {
					t.Fatalf("nudges=%d after %v: escalate %+v; row (f) with no open task must never escalate", nudges, now.Sub(start), a)
				}
			}
		}
		// Ten times the bound is well past any escalate point of row (f).
		in := finishedFixture(start.Add(10 * bound))
		in.StallAfter = bound
		in.ManagerIdleSince = start
		in.ManagerNudges = nudges
		for _, a := range Evaluate(in) {
			if a.Kind == "escalate" {
				t.Fatalf("nudges=%d at 10x bound: escalate %+v", nudges, a)
			}
		}
	}
}

// TestEvaluate_RowF_OpenTasks_Unchanged keeps the open-task row exactly as it
// was: a nudge with the plain text after the bound, nothing before it, and an
// escalate after twice the bound. A finished task in the input changes nothing.
func TestEvaluate_RowF_OpenTasks_Unchanged(t *testing.T) {
	start := time.Date(2026, 11, 12, 14, 0, 0, 0, time.UTC)
	bound := 10 * time.Minute
	base := func(now time.Time, nudges int) Input {
		return Input{
			Now:              now,
			StallAfter:       bound,
			ManagerIdle:      true,
			OpenTasks:        2,
			ManagerNudges:    nudges,
			ManagerIdleSince: start,
			NewestFinished:   "T-5",
		}
	}

	if got := Evaluate(base(start.Add(bound-time.Second), 0)); len(got) != 0 {
		t.Fatalf("before the bound: %+v, want none", got)
	}

	got := Evaluate(base(start.Add(bound), 0))
	if len(got) != 1 || got[0].Kind != "nudge" || got[0].Text != "what next?" || got[0].FinishedID != "" {
		t.Fatalf("at the bound: %+v, want one plain nudge", got)
	}

	if got := Evaluate(base(start.Add(2*bound-time.Second), 1)); len(got) != 0 {
		t.Fatalf("after one nudge, before twice the bound: %+v, want none", got)
	}

	got = Evaluate(base(start.Add(2*bound), 1))
	if len(got) != 1 || got[0].Kind != "escalate" || got[0].Reason != "manager idle with open tasks after a nudge" {
		t.Fatalf("at twice the bound: %+v, want one escalate", got)
	}
}

// TestFinishedNudgeStoppedText: a stop is named as a stop with its reason; an
// empty reason drops the colon.
func TestFinishedNudgeStoppedText(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	in := finishedFixture(now)
	in.NewestStatus, in.NewestReason = "stopped", "blocking after the hand writer"
	want := "what next? (T-5 stopped: blocking after the hand writer; no ticket is open; close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	if got := Evaluate(in); len(got) != 1 || got[0].Text != want || got[0].FinishedID != "T-5" {
		t.Fatalf("with a reason: %+v, want text %q", got, want)
	}
	in.NewestReason = ""
	want = "what next? (T-5 stopped; no ticket is open; close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	if got := Evaluate(in); len(got) != 1 || got[0].Text != want {
		t.Fatalf("empty reason: %+v, want text %q", got, want)
	}
}

// TestFinishedNudgeDoneTextUnchanged: a done or closed task keeps today's text.
func TestFinishedNudgeDoneTextUnchanged(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	want := "what next? (T-5 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	for _, status := range []string{"done", "closed", ""} {
		in := finishedFixture(now)
		in.NewestStatus = status
		if got := Evaluate(in); len(got) != 1 || got[0].Text != want {
			t.Fatalf("status %q: %+v, want text %q", status, got, want)
		}
	}
}

// TestFinishedTextNamesOtherStopped: a finished task's nudge names every other
// task still stopped and says no ticket is running (T-339 behind T-340).
func TestFinishedTextNamesOtherStopped(t *testing.T) {
	now := time.Date(2026, 11, 15, 23, 24, 22, 0, time.UTC)
	in := finishedFixture(now)
	in.NewestFinished = "T-340"
	in.Stopped = []StoppedTask{{ID: "T-339", Reason: "quota block"}}
	want := "what next? (T-340 finished; no ticket is running; still stopped: T-339 (quota block); if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
	got := Evaluate(in)
	if len(got) != 1 || got[0].Text != want {
		t.Fatalf("got %+v, want text %q", got, want)
	}
	if text := got[0].Text; strings.Contains(text, "no ticket is open") {
		t.Errorf("text = %q, must not say no ticket is open", text)
	}
}

// TestFinishedTextStoppedSkipsItself: the stopped task the nudge is about is
// not repeated in the still-stopped list.
func TestFinishedTextStoppedSkipsItself(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	in := finishedFixture(now)
	in.NewestStatus, in.NewestReason = "stopped", "stalled twice"
	in.Stopped = []StoppedTask{{ID: "T-5", Reason: "stalled twice"}, {ID: "T-3"}}
	got := Evaluate(in)
	if len(got) != 1 {
		t.Fatalf("got %+v, want one nudge", got)
	}
	const marker = "still stopped: "
	i := strings.Index(got[0].Text, marker)
	if i < 0 {
		t.Fatalf("text = %q, want %q", got[0].Text, marker)
	}
	if tail := got[0].Text[i+len(marker):]; !strings.HasPrefix(tail, "T-3;") {
		t.Errorf("still-stopped list = %q, want only T-3", tail)
	}
}

// TestFinishedTextNamesReady: the row (f) text names the tasks that wait ready
// to apply, and never says no ticket is open while one does.
func TestFinishedTextNamesReady(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		mutate func(in *Input)
		want   string
	}{
		{
			name:   "a ready task",
			mutate: func(in *Input) { in.Ready = []string{"T-7"} },
			want:   "what next? (T-5 finished; no ticket is running; ready to apply on a clean main checkout: T-7; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)",
		},
		{
			name: "a ready task and a stopped one",
			mutate: func(in *Input) {
				in.Ready = []string{"T-7"}
				in.Stopped = []StoppedTask{{ID: "T-4", Reason: "quota"}}
			},
			want: "what next? (T-5 finished; no ticket is running; ready to apply on a clean main checkout: T-7; still stopped: T-4 (quota); if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)",
		},
		{
			name: "a stopped newest task, other open tickets and a ready task",
			mutate: func(in *Input) {
				in.NewestStatus, in.NewestReason = "stopped", "x"
				in.OpenTasks = 2
				in.Ready = []string{"T-7"}
			},
			want: "what next? (T-5 stopped: x; 2 other ticket(s) open; ready to apply on a clean main checkout: T-7; close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)",
		},
		{
			name:   "no ready task keeps today's text",
			mutate: func(in *Input) {},
			want:   "what next? (T-5 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := finishedFixture(now)
			tt.mutate(&in)
			got := finishedText(in)
			if got != tt.want {
				t.Fatalf("finishedText = %q, want %q", got, tt.want)
			}
			if len(in.Ready) > 0 && strings.Contains(got, "no ticket is open") {
				t.Errorf("text = %q, must not say no ticket is open with a ready task", got)
			}
		})
	}
}
