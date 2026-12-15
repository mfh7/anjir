package reap

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

func pidsOf(ps []proc.Proc) []int {
	var out []int
	for _, p := range ps {
		out = append(out, p.PID)
	}
	return out
}

// mark is the scratch folder the Plan tests name.
const mark = "/scratch/anjir2-k/T-2"

// TestPlanPicksTreeAndOrphans: a root and its whole tree are picked, and so
// is every orphan (ppid 1) that names a mark, with its whole tree; a process
// that names the mark but whose parent is not init is not, nor is an unknown
// root.
func TestPlanPicksTreeAndOrphans(t *testing.T) {
	all := []proc.Proc{
		{PID: 10, PPID: 1, Command: "herdr server"},
		{PID: 20, PPID: 10, Command: "zsh"},           // the pane root
		{PID: 21, PPID: 20, Command: "claude"},        // tree
		{PID: 23, PPID: 21, Command: "sh -c " + mark}, // tree, ppid not 1
		{PID: 30, PPID: 1, Command: "bash " + mark + "/lane.sh"},
		{PID: 31, PPID: 30, Command: "python3 helper.py"},        // the orphan's child
		{PID: 34, PPID: 5, Command: "bash " + mark + "/lane.sh"}, // not an orphan
		{PID: 35, PPID: 1, Command: "vim /wt/t-2/main.go"},
		{PID: 36, PPID: 1, Command: "sleep 60"},
	}
	got := pidsOf(Plan(all, []int{20, 99}, []string{mark, "/wt/t-2/"}, 0))
	if want := []int{20, 21, 23, 30, 31, 35}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Plan = %v, want %v", got, want)
	}
}

// TestPlanRefusesBadMarks: a mark matches only as a whole path: at the start
// of the command line or after a space, =, ', " or :, and followed by "/", a
// space or the end; an empty mark, "/" and a relative mark match nothing.
func TestPlanRefusesBadMarks(t *testing.T) {
	all := []proc.Proc{
		{PID: 30, PPID: 1, Command: "bash " + mark + "/lane.sh"},
		{PID: 31, PPID: 1, Command: "sleep 9 " + mark},
		{PID: 32, PPID: 1, Command: "cat " + mark + " x"},
		{PID: 33, PPID: 1, Command: mark + "/run.sh"},
		{PID: 34, PPID: 1, Command: "tool --dir=" + mark},
		{PID: 35, PPID: 1, Command: "env PATH=/bin:" + mark + "/bin x"},
		{PID: 40, PPID: 1, Command: "bash " + mark + "2/lane.sh"}, // T-22
		{PID: 41, PPID: 1, Command: "cat " + mark + ".log"},
		{PID: 42, PPID: 1, Command: "cat /x" + mark + "/a"}, // inside another path
		{PID: 43, PPID: 1, Command: "ls / rel x"},
	}
	if got := pidsOf(Plan(all, nil, []string{mark}, 0)); !reflect.DeepEqual(got, []int{30, 31, 32, 33, 34, 35}) {
		t.Errorf("Plan(%q) = %v, want [30 31 32 33 34 35]", mark, got)
	}
	for _, bad := range []string{"", "/", "//", "rel", "x", " "} {
		if got := Plan(all, nil, []string{bad}, 0); len(got) != 0 {
			t.Errorf("Plan with mark %q = %v, want nothing", bad, pidsOf(got))
		}
	}
}

// TestPlanSkipsSelfAndInit: Plan never returns pid 1 or lower, its own pid
// or an ancestor of it, and never expands root 0, root 1, self or an ancestor
// of self: their trees hold unrelated processes.
func TestPlanSkipsSelfAndInit(t *testing.T) {
	all := []proc.Proc{
		{PID: 1, PPID: 0, Command: "launchd " + mark},
		{PID: 5, PPID: 1, Command: "unrelated daemon"},
		{PID: 20, PPID: 1, Command: "zsh " + mark},         // self's grandparent, an orphan naming the mark
		{PID: 21, PPID: 20, Command: "claude"},             // self's parent
		{PID: 22, PPID: 21, Command: "anjir2 run " + mark}, // self
		{PID: 23, PPID: 22, Command: "sh -c test"},         // self's child
		{PID: 24, PPID: 20, Command: "sleep 60"},           // self's uncle
	}
	for _, roots := range [][]int{{0}, {1}, {20}, {21}, {22}} {
		if got := pidsOf(Plan(all, roots, nil, 22)); len(got) != 0 {
			t.Errorf("Plan(roots %v) = %v, want nothing", roots, got)
		}
	}
	if got := pidsOf(Plan(all, []int{23}, []string{mark}, 22)); !reflect.DeepEqual(got, []int{23}) {
		t.Errorf("Plan(root 23, the mark) = %v, want [23]", got)
	}
	// A cycle in self's parent links ends the ancestor walk.
	loop := []proc.Proc{{PID: 50, PPID: 51, Command: "a"}, {PID: 51, PPID: 50, Command: "b"}, {PID: 52, PPID: 1, Command: "c " + mark}}
	if got := pidsOf(Plan(loop, []int{50}, []string{mark}, 50)); !reflect.DeepEqual(got, []int{52}) {
		t.Errorf("Plan over a parent cycle = %v, want [52]", got)
	}
}

// fakeOps is a process table that Signal and Sleep change, on a clock that
// Sleep and each list advance: a pid in quit leaves on Term, every pid leaves
// on Kill, and side runs after each signal that was sent.
type fakeOps struct {
	table     map[int]string
	quit      map[int]bool
	sent      []string
	sleeps    []time.Duration
	clock     time.Time
	listCost  time.Duration
	listErr   error
	lists     int
	listErrAt int // the 1-based list that fails with listErr; 0 is never
	sigErr    map[int]error
	reuse     map[int]string // after the first sleep, pid gets this command
	slpErr    error
	side      func(*fakeOps, int, Sig)
}

func (f *fakeOps) ops() Ops {
	return Ops{
		List: func(context.Context) ([]proc.Proc, error) {
			f.clock = f.clock.Add(f.listCost)
			f.lists++
			if f.listErr != nil && (f.listErrAt == 0 || f.listErrAt == f.lists) {
				return nil, f.listErr
			}
			var out []proc.Proc
			for pid, cmd := range f.table {
				out = append(out, proc.Proc{PID: pid, PPID: 1, Command: cmd})
			}
			return out, nil
		},
		Signal: func(pid int, s Sig) error {
			if err := f.sigErr[pid]; err != nil {
				return err
			}
			f.sent = append(f.sent, map[Sig]string{Term: "term", Kill: "kill"}[s]+" "+f.table[pid])
			if s == Kill || f.quit[pid] {
				delete(f.table, pid)
			}
			if f.side != nil {
				f.side(f, pid, s)
			}
			return nil
		},
		Sleep: func(_ context.Context, d time.Duration) error {
			f.sleeps = append(f.sleeps, d)
			f.clock = f.clock.Add(d)
			if f.slpErr != nil {
				return f.slpErr
			}
			for pid, cmd := range f.reuse {
				f.table[pid] = cmd
			}
			return nil
		},
		Now:   func() time.Time { return f.clock },
		Grace: 250 * time.Millisecond, Poll: 100 * time.Millisecond,
	}
}

// TestStopTermsWaitsAndKills: a target that leaves on Term is stopped, one
// that stays gets Kill at the grace deadline, a pid reused before the Term or
// during the wait is never signalled again, slow lists do not stretch the
// deadline, a failed signal is in the error, a failed sleep kills nothing, and
// a failed list signals nothing.
func TestStopTermsWaitsAndKills(t *testing.T) {
	targets := []proc.Proc{{PID: 7, Command: "lane.sh"}, {PID: 8, Command: "stubborn"}, {PID: 9, Command: "old"}, {PID: 11, Command: "moved"}}
	f := &fakeOps{
		table: map[int]string{7: "lane.sh", 8: "stubborn", 9: "new", 11: "moved"},
		quit:  map[int]bool{7: true},
		reuse: map[int]string{11: "reused"}, // 11 leaves after its Term and its pid is reused
	}
	r, err := Stop(context.Background(), targets, f.ops())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if want := []string{"term lane.sh", "term stubborn", "term moved", "kill stubborn"}; !reflect.DeepEqual(f.sent, want) {
		t.Errorf("signals = %q, want %q", f.sent, want)
	}
	ms := time.Millisecond
	if want := []time.Duration{100 * ms, 100 * ms, 50 * ms}; !reflect.DeepEqual(f.sleeps, want) {
		t.Errorf("sleeps = %v, want %v (250 ms grace, 100 ms poll, the last one cut)", f.sleeps, want)
	}
	if want := "reap: stopped 3 processes (pids 7 8 11) (killed: pids 8)"; r.Line() != want {
		t.Errorf("Line = %q, want %q", r.Line(), want)
	}

	// Each list costs 125 ms: the check before the Term ends at 125 ms, so the
	// deadline is 375 ms; two sleeps, the second cut to the 25 ms left, then
	// the poll list that ends at 500 ms and the check before the Kill that ends
	// at 625 ms.
	f = &fakeOps{table: map[int]string{8: "stubborn"}, listCost: 125 * ms}
	if _, err := Stop(context.Background(), []proc.Proc{{PID: 8, Command: "stubborn"}}, f.ops()); err != nil {
		t.Fatal(err)
	}
	if want := []time.Duration{100 * ms, 25 * ms}; !reflect.DeepEqual(f.sleeps, want) || f.clock.Sub(time.Time{}) != 625*ms || !reflect.DeepEqual(f.sent, []string{"term stubborn", "kill stubborn"}) {
		t.Errorf("slow lists: sleeps %v, Kill at %v, sent %q; want %v and Kill at 625 ms", f.sleeps, f.clock.Sub(time.Time{}), f.sent, want)
	}

	f = &fakeOps{table: map[int]string{7: "a", 8: "b"}, quit: map[int]bool{8: true}, sigErr: map[int]error{7: syscall.EPERM}}
	r, err = Stop(context.Background(), []proc.Proc{{PID: 7, Command: "a"}, {PID: 8, Command: "b"}}, f.ops())
	if err == nil || !strings.Contains(err.Error(), "signal 7: operation not permitted") || r.Line() != "reap: stopped 1 process (pids 8)" {
		t.Errorf("Stop with EPERM = %q, %v; want only pid 8 and the signal failure", r.Line(), err)
	}

	f = &fakeOps{table: map[int]string{7: "a"}, slpErr: context.DeadlineExceeded}
	_, err = Stop(context.Background(), []proc.Proc{{PID: 7, Command: "a"}}, f.ops())
	if !errors.Is(err, context.DeadlineExceeded) || !reflect.DeepEqual(f.sent, []string{"term a"}) {
		t.Errorf("Stop with a failed sleep = %v, sent %q; want the error and no kill", err, f.sent)
	}

	f = &fakeOps{table: map[int]string{7: "a"}, listErr: errors.New("ps broke")}
	r, err = Stop(context.Background(), []proc.Proc{{PID: 7, Command: "a"}}, f.ops())
	if err == nil || !strings.Contains(err.Error(), "ps broke") || len(f.sent) != 0 || r.Line() != "" {
		t.Errorf("Stop with a failed list = %v, %q, sent %q; want the error and no signal", err, r.Line(), f.sent)
	}
}

// TestStopRechecksEachSignal: a target checked next to an earlier one in the
// same batch is not signalled when that earlier signal ends its pid and a new
// process takes it, at Term and at Kill.
func TestStopRechecksEachSignal(t *testing.T) {
	targets := []proc.Proc{{PID: 7, Command: "leader"}, {PID: 8, Command: "helper"}}
	// Term: the signal for 7 ends 8, and 8's pid is taken again.
	f := &fakeOps{
		table: map[int]string{7: "leader", 8: "helper"},
		quit:  map[int]bool{7: true},
		side:  func(f *fakeOps, _ int, _ Sig) { f.table[8] = "reused" },
	}
	r, err := Stop(context.Background(), targets, f.ops())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if want := []string{"term leader"}; !reflect.DeepEqual(f.sent, want) {
		t.Errorf("signals = %q, want %q (pid 8 must not be signalled)", f.sent, want)
	}
	if want := "reap: stopped 1 process (pids 7)"; r.Line() != want {
		t.Errorf("Line = %q, want %q", r.Line(), want)
	}

	// Kill: both survive the grace time, the Kill for 7 ends 8, and 8's pid is
	// taken again before its own Kill.
	f = &fakeOps{
		table: map[int]string{7: "leader", 8: "helper"},
		side: func(f *fakeOps, _ int, s Sig) {
			if s == Kill {
				f.table[8] = "reused"
			}
		},
	}
	r, err = Stop(context.Background(), targets, f.ops())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if want := []string{"term leader", "term helper", "kill leader"}; !reflect.DeepEqual(f.sent, want) {
		t.Errorf("signals = %q, want %q (pid 8 must not be killed)", f.sent, want)
	}
	if want := "reap: stopped 2 processes (pids 7 8) (killed: pids 7)"; r.Line() != want {
		t.Errorf("Line = %q, want %q", r.Line(), want)
	}

	// A list that fails after the first Term returns at once: the rest of the
	// batch is not signalled and nothing is killed.
	f = &fakeOps{
		table:     map[int]string{7: "a", 8: "b"},
		listErr:   errors.New("ps broke"),
		listErrAt: 2,
	}
	r, err = Stop(context.Background(), []proc.Proc{{PID: 7, Command: "a"}, {PID: 8, Command: "b"}}, f.ops())
	if err == nil || !strings.Contains(err.Error(), "ps broke") {
		t.Fatalf("Stop with a failed second list = %v, want the list error", err)
	}
	if want := []string{"term a"}; !reflect.DeepEqual(f.sent, want) {
		t.Errorf("signals = %q, want %q (no signal after the failed list)", f.sent, want)
	}
	if want := "reap: stopped 1 process (pids 7)"; r.Line() != want {
		t.Errorf("Line = %q, want %q", r.Line(), want)
	}
}

// TestReaperPlansPaneAndMarks: the reaper roots the plan at the pane's pid and
// skips itself, a failed pane read still plans the marks and reports the
// failure, and a failed list plans nothing.
func TestReaperPlansPaneAndMarks(t *testing.T) {
	f := &fakeOps{table: map[int]string{2: "anjir2 /s/T-1", 40: "zsh", 50: "bash /s/T-1/x"}}
	o := f.ops()
	list := o.List
	o.List = func(ctx context.Context) ([]proc.Proc, error) {
		ps, err := list(ctx)
		return append(ps, proc.Proc{PID: 41, PPID: 40, Command: "claude"}), err
	}
	pane := func(_ context.Context, p string) (int, error) {
		if p == "gone" {
			return 0, errors.New("herdr down")
		}
		return 40, nil
	}
	rp := &Reaper{PanePID: pane, Ops: o, Self: 2}
	got, err := rp.Plan(context.Background(), "w1:p1", []string{"/s/T-1"})
	if err != nil || !reflect.DeepEqual(pidsOf(got), []int{40, 41, 50}) {
		t.Fatalf("Plan = %v, %v; want [40 41 50]", pidsOf(got), err)
	}
	got, err = rp.Plan(context.Background(), "gone", []string{"/s/T-1"})
	if err == nil || !strings.Contains(err.Error(), "pane gone: herdr down") || !reflect.DeepEqual(pidsOf(got), []int{50}) {
		t.Fatalf("Plan of a gone pane = %v, %v; want [50] and the pane error", pidsOf(got), err)
	}
	f.listErr = errors.New("ps broke")
	got, err = rp.Plan(context.Background(), "w1:p1", []string{"/s/T-1"})
	if err == nil || !strings.Contains(err.Error(), "list processes: ps broke") || len(got) != 0 {
		t.Errorf("Plan with a failed list = %v, %v; want nothing and the list error", pidsOf(got), err)
	}
}

// TestReaperPaneReadTimesOutButMarksReap: the pane read runs on its own short
// bound (PaneBound, not the caller's), and the bound is injectable for the
// test: a PanePID fake that measures the deadline it got proves the bound,
// and one that hangs past it proves the plan is only a warning, the orphan
// marks are still planned and the list keeps the caller's whole bound. The
// short bound keeps the wait a fraction of a second, not a real 5 s one.
func TestReaperPaneReadTimesOutButMarksReap(t *testing.T) {
	paneBound := 20 * time.Millisecond
	old := PaneBound
	PaneBound = paneBound
	t.Cleanup(func() { PaneBound = old })
	f := &fakeOps{table: map[int]string{2: "anjir2", 50: "bash /s/T-1/x"}}
	var bound time.Duration
	rp := &Reaper{
		PanePID: func(ctx context.Context, _ string) (int, error) {
			if d, ok := ctx.Deadline(); ok {
				bound = time.Until(d)
			}
			<-ctx.Done()
			return 0, ctx.Err()
		},
		Ops:  f.ops(),
		Self: 2,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*paneBound)
	defer cancel()
	if _, err := rp.Plan(ctx, "w1:p1", []string{"/s/T-1"}); err == nil {
		t.Fatal("Plan: want the pane timeout")
	}
	if bound > paneBound {
		t.Errorf("pane read bound = %v, want at most %v: the pane read must not take the caller's bound", bound, paneBound)
	}
	if f.lists != 1 {
		t.Fatalf("lists = %d, want 1: the pane read must not use up the caller's bound", f.lists)
	}
	got, err := rp.Plan(ctx, "w1:p1", []string{"/s/T-1"})
	if err == nil || !strings.Contains(err.Error(), "pane w1:p1: context deadline exceeded") {
		t.Fatalf("Plan = %v, %v; want the pane timeout as a warning", pidsOf(got), err)
	}
	if !reflect.DeepEqual(pidsOf(got), []int{50}) {
		t.Errorf("Plan = %v, %v; want the orphan mark [50]", pidsOf(got), err)
	}
}
