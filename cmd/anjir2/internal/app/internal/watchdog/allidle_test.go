package watchdog

import (
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestEvaluateAllIdleRow: the row nudges only with a due period, no open task
// and an idle manager; it never escalates, and it settles the newest finished
// task so the old row does not follow it.
func TestEvaluateAllIdleRow(t *testing.T) {
	testenv.Home(t, t.TempDir())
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

// TestAllIdleNamesReady: the all-idle nudge names the tasks that wait ready to
// apply and says no ticket is running instead of no ticket is open.
func TestAllIdleNamesReady(t *testing.T) {
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	in := Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start, Ready: []string{"T-7", "T-9"}}
	want := "nobody is working and no ticket is running; ready to apply on a clean main checkout: T-7, T-9; " + idleNudgeTail

	got := Evaluate(in)
	if len(got) != 1 || got[0].Text != want || got[0].Reason != "everything is idle with no open task" {
		t.Fatalf("ready only: %+v, want one nudge with text %q", got, want)
	}
	if strings.Contains(got[0].Text, "no ticket is open") {
		t.Errorf("text = %q, must not say no ticket is open", got[0].Text)
	}

	in.Stopped = []StoppedTask{{ID: "T-4", Reason: "quota"}}
	want += "; still stopped: T-4 (quota)"
	got = Evaluate(in)
	if len(got) != 1 || got[0].Text != want {
		t.Fatalf("ready and stopped: %+v, want one nudge with text %q", got, want)
	}
	if strings.Contains(got[0].Text, "no ticket is open") {
		t.Errorf("text = %q, must not say no ticket is open", got[0].Text)
	}
}

// TestAllIdleNamesHeldTasks: tasks held waiting for continue are named in the
// all-idle nudge and the row (f) state beside the apply sentence, and texts
// with no held task stay byte-identical.
func TestAllIdleNamesHeldTasks(t *testing.T) {
	start := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	in := Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start, Held: []string{"T-2", "T-3"}}
	wantHeld := "nobody is working and no ticket is running; held, waiting for continue: T-2, T-3; " + idleNudgeTail
	got := Evaluate(in)
	if len(got) != 1 || got[0].Text != wantHeld || got[0].Reason != "everything is idle with no open task" {
		t.Fatalf("held only: %+v, want one nudge with text %q", got, wantHeld)
	}
	if strings.Contains(got[0].Text, "ready to apply") {
		t.Errorf("held only text = %q, must not say ready to apply", got[0].Text)
	}

	in.Ready = []string{"T-7"}
	wantBoth := "nobody is working and no ticket is running; ready to apply on a clean main checkout: T-7; held, waiting for continue: T-2, T-3; " + idleNudgeTail
	if got := Evaluate(in); len(got) != 1 || got[0].Text != wantBoth {
		t.Fatalf("ready and held: %+v, want one nudge with text %q", got, wantBoth)
	}

	withoutHeld := in
	withoutHeld.Held = nil
	wantReady := "nobody is working and no ticket is running; ready to apply on a clean main checkout: T-7; " + idleNudgeTail
	if got := Evaluate(withoutHeld); len(got) != 1 || got[0].Text != wantReady {
		t.Fatalf("ready without held: %+v, want text %q", got, wantReady)
	}
	if got := Evaluate(Input{Now: start.Add(time.Minute), ManagerIdle: true, IdlePeriod: start}); len(got) != 1 || got[0].Text != IdleNudgeText {
		t.Fatalf("no ready or held task: %+v, want the unchanged constant", got)
	}

	if gotF, want := finishedState(Input{Held: []string{"T-2", "T-3"}}, nil), "no ticket is running; held, waiting for continue: T-2, T-3; "; gotF != want {
		t.Errorf("finishedState held only = %q, want %q", gotF, want)
	}
	if gotF, want := finishedState(Input{OpenTasks: 1, Ready: []string{"T-7"}, Held: []string{"T-2", "T-3"}}, nil), "1 other ticket(s) open; ready to apply on a clean main checkout: T-7; held, waiting for continue: T-2, T-3; "; gotF != want {
		t.Errorf("finishedState open, ready and held = %q, want %q", gotF, want)
	}
	if gotF := finishedState(Input{Ready: []string{"T-7"}}, nil); gotF != "no ticket is running; ready to apply on a clean main checkout: T-7; " {
		t.Errorf("finishedState without held = %q, want the unchanged apply sentence", gotF)
	}
}

// TestIdleNudgeTextUnchanged pins the all-idle nudge byte for byte, with the
// line that sends new code work to a ticket: splitting the tail out of it must
// not move a single byte.
func TestIdleNudgeTextUnchanged(t *testing.T) {
	const want = "nobody is working and no ticket is open; new code work starts with anjir2 run; check whether an architect answer has not reached you (read the architect pane with herdr pane read, or ask with anjir2 say --to architect), then continue; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting"
	if IdleNudgeText != want {
		t.Fatalf("IdleNudgeText = %q, want %q", IdleNudgeText, want)
	}
}

// TestIdleNudgeBlockedGoal: the all-idle nudge and the row (f) texts after a
// finished or stopped task name a blocked goal, the clause comes after the
// stopped list and inside the closing bracket, an open task keeps no clause,
// and the action marks stay equal to the same case with no goal.
func TestIdleNudgeBlockedGoal(t *testing.T) {
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	const (
		goal   = "G-1: ship v2.1"
		clause = "; goal G-1: ship v2.1 is blocked: ask the user one question about it with anjir2 decision add --open"
	)
	allIdle := Input{Now: now.Add(time.Minute), ManagerIdle: true, IdlePeriod: now}
	twoStopped := allIdle
	twoStopped.Stopped = []StoppedTask{{ID: "T-9", Reason: "stalled twice"}, {ID: "T-7"}}
	finished := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		ManagerIdleSince: now.Add(-20 * time.Minute),
		NewestFinished:   "T-5",
		NewestStatus:     "done",
	}
	stopped := Input{
		Now:              now,
		StallAfter:       10 * time.Minute,
		ManagerIdle:      true,
		ManagerIdleSince: now.Add(-20 * time.Minute),
		NewestFinished:   "T-5",
		NewestStatus:     "stopped",
		NewestReason:     "stalled twice",
		Stopped:          []StoppedTask{{ID: "T-5", Reason: "stalled twice"}},
	}
	openTask := stopOpenFixture(time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC))

	cases := []struct {
		name string
		in   Input
		want string
	}{
		{
			name: "all idle, nothing stopped",
			in:   allIdle,
			want: IdleNudgeText + clause,
		},
		{
			name: "all idle, two stopped",
			in:   twoStopped,
			want: IdleNudgeText + "; still stopped: T-9 (stalled twice), T-7" + clause,
		},
		{
			name: "finished task",
			in:   finished,
			want: "what next? (T-5 finished; no ticket is open; " + waitForUser + clause + ")",
		},
		{
			name: "stopped task",
			in:   stopped,
			want: "what next? (T-5 stopped: stalled twice; no ticket is open; close, continue or relaunch it; " + waitForUser + clause + ")",
		},
		{
			name: "open task keeps no clause",
			in:   openTask,
			want: "what next? (T-5 stopped: quota; 2 other ticket(s) open; still stopped: T-4 (review); close, continue or relaunch it; " + waitForUser + ")",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			without := c.in
			without.BlockedGoal = ""
			plain := Evaluate(without)
			if len(plain) != 1 || plain[0].Kind != "nudge" {
				t.Fatalf("without goal: actions = %+v, want one nudge", plain)
			}
			if strings.Contains(plain[0].Text, "; goal ") {
				t.Errorf("without goal: text = %q, want no goal clause", plain[0].Text)
			}

			with := c.in
			with.BlockedGoal = goal
			got := Evaluate(with)
			if len(got) != 1 || got[0].Kind != "nudge" {
				t.Fatalf("with goal: actions = %+v, want one nudge", got)
			}
			if got[0].Text != c.want {
				t.Errorf("with goal: text = %q, want %q", got[0].Text, c.want)
			}
			if got[0].Kind != plain[0].Kind || got[0].FinishedID != plain[0].FinishedID || !got[0].IdlePeriod.Equal(plain[0].IdlePeriod) {
				t.Errorf("marks with goal = kind %q, finished %q, idle %v; want the same as without goal (kind %q, finished %q, idle %v)",
					got[0].Kind, got[0].FinishedID, got[0].IdlePeriod, plain[0].Kind, plain[0].FinishedID, plain[0].IdlePeriod)
			}
		})
	}
}
