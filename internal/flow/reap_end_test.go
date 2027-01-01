package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// TestLookAgainLine: each result of LookAgain is one part after the did part,
// with and without did; line breaks inside a part become "; ", a reused pid is
// not doubled, a command is cut to 80 runes, a prior LeftAlone does not fail
// the check and a warning joined with it does.
func TestLookAgainLine(t *testing.T) {
	la := &reap.LeftAlone{Procs: []proc.Proc{{PID: 78, Command: "node helper.js", Cwd: "/wt/t-1"}}}
	did := errors.New("reap: stopped 2 processes (pids 7 8)")
	rows := []struct {
		name    string
		prior   error
		left    []proc.Proc
		leftErr error
		second  []proc.Proc
		planErr error
		want    string
	}{
		{name: "checked", want: "checked, no process of this task is left"},
		{name: "not checked from Left", leftErr: errors.New("list processes: ps broke"), want: "not checked: list processes: ps broke"},
		{name: "not checked from the second Plan", planErr: errors.New("lsof broke"), want: "not checked: lsof broke"},
		{name: "not checked from a prior warning joined with a LeftAlone", prior: errors.Join(errors.New("reap: mark /x resolves to /y, another folder: dropped"), la), want: "not checked: reap: mark /x resolves to /y, another folder: dropped"},
		{name: "a first plan that returned only a LeftAlone", prior: la, want: "checked, no process of this task is left"},
		{name: "the second Plan left alone", planErr: la, want: `pid 78 left alone: "node helper.js" in /wt/t-1 names no mark in its tree`},
		{name: "still running from Left", left: []proc.Proc{{PID: 7, Command: "sh"}}, want: "still running after the stop: 7 sh"},
		{name: "still running union without a double pid", left: []proc.Proc{{PID: 8, Command: "node"}, {PID: 7, Command: "sh"}}, second: []proc.Proc{{PID: 7, Command: "sh"}, {PID: 9, Command: "sleep"}}, want: "still running after the stop: 7 sh, 8 node, 9 sleep"},
		{name: "a command over 80 runes", left: []proc.Proc{{PID: 7, Command: strings.Repeat("é", 100)}}, want: "still running after the stop: 7 " + strings.Repeat("é", 80)},
	}
	for _, tc := range rows {
		for _, withDid := range []bool{false, true} {
			name, gotDid, want := tc.name, error(nil), "reap: "+tc.want
			if withDid {
				name, gotDid, want = tc.name+" with did", did, "reap: stopped 2 processes (pids 7 8); "+tc.want
			}
			t.Run(name, func(t *testing.T) {
				rp := &fakeReaper{h: &fakeHerdr{}, targets: tc.second, planErr: tc.planErr, left: tc.left, leftErr: tc.leftErr}
				if got := LookAgain(context.Background(), rp, nil, nil, tc.prior, gotDid); got != want {
					t.Errorf("LookAgain = %q, want %q", got, want)
				}
			})
		}
	}
	t.Run("did of two lines", func(t *testing.T) {
		d := errors.Join(errors.New("reap: stopped 1 process (pids 7)"), errors.New("reap: signal 9: operation not permitted"))
		rp := &fakeReaper{h: &fakeHerdr{}}
		want := "reap: stopped 1 process (pids 7); signal 9: operation not permitted; checked, no process of this task is left"
		if got := LookAgain(context.Background(), rp, nil, nil, nil, d); got != want {
			t.Errorf("LookAgain = %q, want %q", got, want)
		}
	})
}

// TestNoReaperNoEvent: a stopped end with no reaper writes no reap event, so
// the line never claims a check that did not run.
func TestNoReaperNoEvent(t *testing.T) {
	e, id, runs := finalizeFixture(t)
	if err := e.deps.finalize(context.Background(), e.repo, id, runs, "", "pane-1", "boom", "stopped", errors.New("cause")); err == nil {
		t.Fatal("finalize returned nil")
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Errorf("watchdog events = %q, want none without a reaper", got)
	}
	wantStatus(t, e.led, id, "stopped")
}

// TestReapEndStopsARealOrphan: a real /bin/sh starts a script file of the
// task's scratch folder in the background and exits; the real reaper plans the
// orphan by its mark, stops it, looks again and records the checked line.
func TestReapEndStopsARealOrphan(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh; see TestStopOrphanOnWindows")
	}
	e, id, _ := finalizeFixture(t)
	dir, err := scratch.Create(e.repo, id)
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "orphan.sh")
	body := "#!/bin/sh\ntrap 'exit 0' TERM\nwhile true; do sleep 0.2; done\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("/bin/sh", "-c", "/bin/sh "+shellQuote(script)+" >/dev/null 2>&1 & echo $!").Output()
	if err != nil {
		t.Fatalf("start orphan: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("orphan pid %q: %v", out, err)
	}
	t.Cleanup(func() {
		all, err := proc.List(context.Background(), proc.ExecRunner)
		if err != nil {
			return
		}
		for _, q := range all {
			if q.PID == pid && strings.Contains(q.Command, script) {
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
				return
			}
		}
	})
	var ppid int
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		all, err := proc.List(context.Background(), proc.ExecRunner)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range all {
			if p.PID == pid {
				ppid = p.PPID
			}
		}
		if ppid != 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("orphan pid %d never showed in ps", pid)
		}
	}
	if ppid != 1 {
		t.Skipf("orphan's parent is pid %d, not pid 1 (a subreaper), so the mark cannot plan it", ppid)
	}
	e.deps.Reap = &reap.Reaper{Ops: reap.Real(), Self: os.Getpid()}
	p := e.deps.planEnd(context.Background(), e.repo, id, "", "")
	found := false
	for _, q := range p.targets {
		if q.PID == pid {
			found = true
		}
	}
	if !found {
		t.Fatalf("planEnd targets = %v, want orphan pid %d", p.targets, pid)
	}
	_ = e.deps.reapEnd(context.Background(), id, p)
	all, err := proc.List(context.Background(), proc.ExecRunner)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range all {
		if q.PID == pid {
			t.Errorf("orphan pid %d is still listed: %q", pid, q.Command)
		}
	}
	got := eventLines(t, e.led, id, "watchdog")
	if len(got) != 1 || !strings.HasSuffix(got[0], "checked, no process of this task is left") {
		t.Errorf("watchdog events = %q, want one line ending %q", got, "checked, no process of this task is left")
	}
}

// planRecord is one Plan call a markReaper saw: the pane and the marks.
type planRecord struct {
	pane  string
	marks []string
}

// markReaper wraps a fakeReaper and keeps the pane and marks of every Plan
// call, since the fake keeps only the last plan's marks.
type markReaper struct {
	*fakeReaper
	plans []planRecord
}

func (m *markReaper) Plan(ctx context.Context, pane string, marks []string) ([]proc.Proc, error) {
	m.plans = append(m.plans, planRecord{pane: pane, marks: append([]string(nil), marks...)})
	return m.fakeReaper.Plan(ctx, pane, marks)
}

// reapWatchdog returns the task's watchdog events that start with "reap: ".
func reapWatchdog(t *testing.T, e env, id string) []string {
	t.Helper()
	var out []string
	for _, line := range eventLines(t, e.led, id, "watchdog") {
		if strings.HasPrefix(line, "reap: ") {
			out = append(out, line)
		}
	}
	return out
}

// hasMark reports whether marks holds want.
func hasMark(marks []string, want string) bool {
	for _, m := range marks {
		if m == want {
			return true
		}
	}
	return false
}

// TestGoodEndsReap: every good end of a task plans the processes it leaves,
// stops them, looks again and records one watchdog line, with the worktree
// path among the marks, and keeps its end status; a leftover after the stop or
// a failed second look still ends the same way.
func TestGoodEndsReap(t *testing.T) {
	const doneLine = "reap: stopped 1 process (pids 7); checked, no process of this task is left"

	landedCalls := []string{"plan pane-1, 0 closed", "stop, 1 closed", "left 1 targets", "plan , 1 closed"}
	paneNoneCalls := []string{"plan , 0 closed", "stop, 0 closed", "left 1 targets", "plan , 0 closed"}
	// The brief reviewer's pane closes when its round ends, so the brief-only
	// end plans with 1 closed already.
	briefCalls := []string{"plan , 1 closed", "stop, 1 closed", "left 1 targets", "plan , 1 closed"}

	type row struct {
		name string
		// run builds the fixture and runs the end; the last value is the
		// worktree path whose mark the plans must hold.
		run        func(t *testing.T) (env, string, error, string, *fakeReaper)
		wantCalls  []string
		wantLine   string
		wantWatch  []string
		wantStatus string
		wantErr    bool
		parentOnly bool
	}
	rows := []row{
		{
			name: "landed",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
				e.deps.Reap = f
				e.herdr.onRun = e.workerReports("did the thing")
				id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
				return e, id, err, filepath.Join(e.project.WorktreesDir, id), f
			},
			wantCalls:  landedCalls,
			wantLine:   doneLine,
			wantStatus: "done",
		},
		{
			name: "landed with a leftover after the stop",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}, left: []proc.Proc{{PID: 7, Command: "sh"}}}
				e.deps.Reap = f
				e.herdr.onRun = e.workerReports("did the thing")
				id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
				return e, id, err, filepath.Join(e.project.WorktreesDir, id), f
			},
			wantCalls:  landedCalls,
			wantLine:   "reap: stopped 1 process (pids 7); still running after the stop: 7 sh",
			wantStatus: "done",
		},
		{
			name: "landed with a failed second plan",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}, planErr2: errors.New("ps broke")}
				e.deps.Reap = f
				e.herdr.onRun = e.workerReports("did the thing")
				id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
				return e, id, err, filepath.Join(e.project.WorktreesDir, id), f
			},
			wantCalls:  landedCalls,
			wantLine:   "reap: stopped 1 process (pids 7); not checked: ps broke",
			wantStatus: "done",
		},
		{
			name: "applied",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				e.project.Land.Mode = config.LandApply
				id := seedReady(t, &e)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
				e.deps.Reap = f
				_, wt, _, err := e.led.TaskRequest(id)
				if err != nil {
					t.Fatal(err)
				}
				e.git.checkoutFn = func() (string, string, error) { return applySHA("a"), "main", nil }
				e.git.treeFn = func(rev string) (string, error) { return "tree-verified", nil }
				_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
				return e, id, err, wt, f
			},
			wantCalls:  paneNoneCalls,
			wantLine:   doneLine,
			wantStatus: "done",
		},
		{
			name: "brief only",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				withOther(&e)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
				e.deps.Reap = f
				e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
				id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
				return e, id, err, filepath.Join(e.project.WorktreesDir, id), f
			},
			wantCalls:  briefCalls,
			wantLine:   doneLine,
			wantStatus: "closed",
		},
		{
			name: "brief only with a failed removal",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				e := newEnv(t)
				withOther(&e)
				f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
				e.deps.Reap = f
				e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
				e.git.removeWorktreeErr = errors.New("busy")
				id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
				return e, id, err, filepath.Join(e.project.WorktreesDir, id), f
			},
			wantCalls:  briefCalls,
			wantLine:   doneLine,
			wantStatus: "closed",
			wantErr:    true,
		},
		{
			name: "spec parent",
			run: func(t *testing.T) (env, string, error, string, *fakeReaper) {
				s := newSpecRun(t, "# Spec\n\nbuild it\n", threeTickets)
				e := s.e
				f := &fakeReaper{h: e.herdr}
				e.deps.Reap = f
				id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
				return e, id, err, "", f
			},
			parentOnly: true,
			wantLine:   "reap: checked, no process of this task is left",
			wantStatus: "done",
		},
	}

	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			e, id, err, wt, f := tc.run(t)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Run error = %v, want an error: %v", err, tc.wantErr)
			}
			wantStatus(t, e.led, id, tc.wantStatus)
			watch := tc.wantWatch
			if watch == nil {
				watch = []string{tc.wantLine}
			}
			if got := reapWatchdog(t, e, id); !reflect.DeepEqual(got, watch) {
				t.Errorf("reap watchdog lines = %q, want %q", got, watch)
			}
			if tc.parentOnly {
				return
			}
			if !reflect.DeepEqual(f.calls, tc.wantCalls) {
				t.Errorf("reaper calls = %q, want %q", f.calls, tc.wantCalls)
			}
			if len(f.marks) == 0 || f.marks[0] != scratch.Dir(e.repo, id) || !hasMark(f.marks, wt) {
				t.Errorf("marks = %q, want the scratch folder first and the worktree %s", f.marks, wt)
			}
		})
	}

	t.Run("brief only failed removal line order", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
		e.deps.Reap = f
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
		e.git.removeWorktreeErr = errors.New("busy")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
		if err == nil || !strings.Contains(err.Error(), "not removed: busy") {
			t.Fatalf("Run error = %v, want the removal error", err)
		}
		wt := filepath.Join(e.project.WorktreesDir, id)
		want := []string{doneLine, fmt.Sprintf("warning: worktree %s not removed after the brief-only close: busy", wt)}
		if got := eventLines(t, e.led, id, "watchdog"); !reflect.DeepEqual(got, want) {
			t.Errorf("watchdog events = %q, want %q", got, want)
		}
	})
}

// TestLandedFailedCloseSparesThePane: when the pane close at a landed end
// fails, the live pane's tree is never signalled there; the plan is redone by
// the first plan's marks, the task stops by finalize as today and two reap
// lines are recorded.
func TestLandedFailedCloseSparesThePane(t *testing.T) {
	e := newEnv(t)
	f := &markReaper{fakeReaper: &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}}}
	e.deps.Reap = f
	e.herdr.closeErr = errors.New("pane is gone")
	e.herdr.onRun = e.workerReports("did the thing")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil || !strings.Contains(err.Error(), "cleanup after landing failed") {
		t.Fatalf("Run error = %v, want the cleanup failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	for _, call := range f.calls {
		if strings.HasPrefix(call, "stop") {
			t.Errorf("reaper calls = %q, want no stop of the pane's tree", f.calls)
		}
	}
	wt := filepath.Join(e.project.WorktreesDir, id)
	if len(f.plans) < 2 {
		t.Fatalf("plans = %d, want at least the first plan and the re-plan", len(f.plans))
	}
	if p := f.plans[1]; p.pane != "" || !hasMark(p.marks, wt) {
		t.Errorf("second plan = pane %q, marks %q; want pane \"\" and the worktree mark %s", p.pane, p.marks, wt)
	}
	lines := reapWatchdog(t, e, id)
	if len(lines) != 2 {
		t.Errorf("reap watchdog lines = %q, want two", lines)
	}
}

// TestKeepPanesReapsMarksOnly: a landed task under KeepPanes plans by its
// marks only, closes nothing, records one reap line and ends done.
func TestKeepPanesReapsMarksOnly(t *testing.T) {
	e := keepEnv(t)
	f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
	e.deps.Reap = f
	e.herdr.onRun = e.workerReports("did the thing")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantCalls := []string{"plan , 0 closed", "stop, 0 closed", "left 1 targets", "plan , 0 closed"}
	if !reflect.DeepEqual(f.calls, wantCalls) {
		t.Errorf("reaper calls = %q, want %q", f.calls, wantCalls)
	}
	for _, call := range f.calls {
		if strings.HasPrefix(call, "plan ") && !strings.HasPrefix(call, "plan , ") {
			t.Errorf("reaper calls = %q, want every plan with an empty pane", f.calls)
		}
	}
	if len(e.herdr.closed) != 0 {
		t.Errorf("closed panes = %v, want none with KeepPanes", e.herdr.closed)
	}
	if !hasMark(f.marks, filepath.Join(e.project.WorktreesDir, id)) {
		t.Errorf("marks = %q, want the worktree mark", f.marks)
	}
	want := []string{"reap: stopped 1 process (pids 7); checked, no process of this task is left"}
	if got := reapWatchdog(t, e, id); !reflect.DeepEqual(got, want) {
		t.Errorf("reap watchdog lines = %q, want %q", got, want)
	}
}

// TestReadyReapsItsPane: a held task reaching readyStage plans its pane before
// the close, stops it after, and records the reap line before the ready merge
// event, which stays the newest event of the task. Under KeepPanes it plans
// nothing and writes no line; with a failed close the task stops as today and
// exactly one reap line comes, from finalize.
func TestReadyReapsItsPane(t *testing.T) {
	const doneLine = "reap: stopped 1 process (pids 7); checked, no process of this task is left"
	runHeld := func(t *testing.T, e *env, f *fakeReaper) (string, error) {
		t.Helper()
		e.herdr.onRun = e.workerReports("did the thing")
		e.deps.Reap = f
		req := applyReq()
		req.Hold = true
		return Run(context.Background(), e.deps, e.repo, e.project, req)
	}

	t.Run("closes the pane and reaps", func(t *testing.T) {
		e := newEnv(t)
		f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
		id, err := runHeld(t, &e, f)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "ready")
		wantCalls := []string{"plan pane-1, 0 closed", "stop, 1 closed", "left 1 targets", "plan , 1 closed"}
		if !reflect.DeepEqual(f.calls, wantCalls) {
			t.Errorf("reaper calls = %q, want %q", f.calls, wantCalls)
		}
		if len(f.marks) == 0 || f.marks[0] != scratch.Dir(e.repo, id) || !hasMark(f.marks, filepath.Join(e.project.WorktreesDir, id)) {
			t.Errorf("marks = %q, want the scratch folder and the worktree mark", f.marks)
		}
		events := mustEvents(t, e, id)
		reapAt, mergeAt := -1, -1
		for i, ev := range events {
			switch {
			case ev.Kind == "watchdog" && ev.Line == doneLine:
				reapAt = i
			case ev.Kind == "merge":
				mergeAt = i
			}
		}
		if reapAt < 0 || mergeAt < 0 || reapAt > mergeAt {
			t.Errorf("reap event at %d, merge event at %d; want the reap line before the ready merge event", reapAt, mergeAt)
		}
		if last := events[len(events)-1]; last.Kind != "merge" || last.Line != heldReadyLine("sha-1") {
			t.Errorf("newest event = %s %q, want the ready merge event", last.Kind, last.Line)
		}
	})

	t.Run("KeepPanes plans nothing", func(t *testing.T) {
		e := keepEnv(t)
		f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
		id, err := runHeld(t, &e, f)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "ready")
		if len(f.calls) != 0 {
			t.Errorf("reaper calls = %q, want none under KeepPanes", f.calls)
		}
		if got := reapWatchdog(t, e, id); len(got) != 0 {
			t.Errorf("reap watchdog lines = %q, want none under KeepPanes", got)
		}
	})

	t.Run("failed close reaps once, from finalize", func(t *testing.T) {
		e := newEnv(t)
		f := &fakeReaper{h: e.herdr, targets: []proc.Proc{{PID: 7}}, report: reap.Report{Stopped: []int{7}}}
		e.herdr.closeErr = errors.New("pane is gone")
		id, err := runHeld(t, &e, f)
		if err == nil || !strings.Contains(err.Error(), "cleanup after ready failed") {
			t.Fatalf("Run error = %v, want the ready cleanup failure", err)
		}
		wantStatus(t, e.led, id, "stopped")
		lines := reapWatchdog(t, e, id)
		if len(lines) != 1 {
			t.Errorf("reap watchdog lines = %q, want exactly one from finalize", lines)
		}
	})
}

// TestGoodEndNoReaperNoEvent: with d.Reap nil a landed end writes no reap
// watchdog event.
func TestGoodEndNoReaperNoEvent(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if got := reapWatchdog(t, e, id); len(got) != 0 {
		t.Errorf("reap watchdog lines = %q, want none without a reaper", got)
	}
}
