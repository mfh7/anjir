package reap

import (
	"context"
	"errors"
	"fmt"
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
var mark = absPath("/scratch/anjir2-k/T-2")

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
		{PID: 35, PPID: 1, Command: "vim " + absPath("/wt/t-2") + "/main.go"},
		{PID: 36, PPID: 1, Command: "sleep 60"},
	}
	got := pidsOf(Plan(all, []int{20, 99}, []string{mark, absPath("/wt/t-2") + "/"}, 0))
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
	sleepSide func(*fakeOps)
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
			if f.sleepSide != nil {
				f.sleepSide(f)
			}
			return nil
		},
		Now:   func() time.Time { return f.clock },
		Grace: 250 * time.Millisecond, Poll: 100 * time.Millisecond,
	}
}

// TestReaperLeft: Left returns the targets still found, polls every Poll for at
// most 1 second, stops at once when none is left, ignores a reused pid, and
// returns a failed list or sleep; no targets lists nothing.
func TestReaperLeft(t *testing.T) {
	base := []proc.Proc{{PID: 7, Command: "lane.sh"}}
	ten := make([]time.Duration, 10)
	for i := range ten {
		ten[i] = 100 * time.Millisecond
	}
	rows := []struct {
		name       string
		targets    []proc.Proc
		table      map[int]string
		sleepSide  func(*fakeOps)
		listErr    error
		slpErr     error
		zeroPoll   bool
		want       []int
		wantErr    string
		wantLists  int
		wantSleeps []time.Duration
	}{
		{name: "none left at the first list", targets: base, table: map[int]string{8: "other"}, wantLists: 1},
		{name: "one leaves after the first sleep", targets: base, table: map[int]string{7: "lane.sh"}, zeroPoll: true, sleepSide: func(f *fakeOps) { delete(f.table, 7) }, wantLists: 2, wantSleeps: []time.Duration{100 * time.Millisecond}},
		{name: "one stays for the whole second", targets: base, table: map[int]string{7: "lane.sh"}, want: []int{7}, wantLists: 11, wantSleeps: ten},
		{name: "a reused pid does not count", targets: base, table: map[int]string{7: "another"}, wantLists: 1},
		{name: "a failed list", targets: base, table: map[int]string{7: "lane.sh"}, listErr: errors.New("ps broke"), wantErr: "ps broke", wantLists: 1},
		{name: "a failed sleep", targets: base, table: map[int]string{7: "lane.sh"}, slpErr: context.DeadlineExceeded, wantErr: context.DeadlineExceeded.Error(), wantLists: 1, wantSleeps: []time.Duration{100 * time.Millisecond}},
		{name: "no targets", table: map[int]string{7: "lane.sh"}},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeOps{table: tc.table, listErr: tc.listErr, slpErr: tc.slpErr, sleepSide: tc.sleepSide}
			o := f.ops()
			if tc.zeroPoll {
				o.Poll = 0
			}
			got, err := (&Reaper{Ops: o}).Left(context.Background(), tc.targets)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("Left: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("Left error = %v, want %q", err, tc.wantErr)
			}
			if pids := pidsOf(got); !reflect.DeepEqual(pids, tc.want) {
				t.Errorf("Left targets = %v, want %v", pids, tc.want)
			}
			if f.lists != tc.wantLists {
				t.Errorf("lists = %d, want %d", f.lists, tc.wantLists)
			}
			if !reflect.DeepEqual(f.sleeps, tc.wantSleeps) {
				t.Errorf("sleeps = %v, want %v", f.sleeps, tc.wantSleeps)
			}
			if got := f.clock.Sub(time.Time{}); got > time.Second {
				t.Errorf("fake clock = %v, want at most 1 s", got)
			}
		})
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

// TestStopForgetsRefusedSignalOfAnEndedProcess: a refused Term is polled with
// the others. Its error is dropped when the process is gone or its pid has
// another command at the last look, and a failed sleep or list reports the
// refused Term error still held.
func TestStopForgetsRefusedSignalOfAnEndedProcess(t *testing.T) {
	denied := errors.New("access is denied")
	one := []proc.Proc{{PID: 7, Command: "lane.sh"}}
	// (a) The process leaves during the first sleep: no error, no Line, one sleep.
	f := &fakeOps{
		table:     map[int]string{7: "lane.sh"},
		sigErr:    map[int]error{7: denied},
		sleepSide: func(f *fakeOps) { delete(f.table, 7) },
	}
	r, err := Stop(context.Background(), one, f.ops())
	if err != nil || r.Line() != "" || len(f.sleeps) != 1 || len(f.sent) != 0 {
		t.Errorf("(a) Stop = %q, %v; sleeps %v, sent %q; want no Line, nil error, one sleep, no signal", r.Line(), err, f.sleeps, f.sent)
	}

	// (b) The pid is reused: no error and no further signal.
	f = &fakeOps{
		table:  map[int]string{7: "lane.sh"},
		sigErr: map[int]error{7: denied},
		reuse:  map[int]string{7: "reused"},
	}
	r, err = Stop(context.Background(), one, f.ops())
	if err != nil || r.Line() != "" || len(f.sent) != 0 {
		t.Errorf("(b) Stop = %q, %v; sent %q; want no Line, nil error, no signal", r.Line(), err, f.sent)
	}

	// (c) One refused target leaves and one target stops: only the second is
	// in Line and the error is nil.
	f = &fakeOps{
		table:     map[int]string{7: "lane.sh", 8: "quick"},
		quit:      map[int]bool{8: true},
		sigErr:    map[int]error{7: denied},
		sleepSide: func(f *fakeOps) { delete(f.table, 7) },
	}
	r, err = Stop(context.Background(), []proc.Proc{{PID: 7, Command: "lane.sh"}, {PID: 8, Command: "quick"}}, f.ops())
	if want := "reap: stopped 1 process (pids 8)"; err != nil || r.Line() != want {
		t.Errorf("(c) Stop = %q, %v; want %q and nil", r.Line(), err, want)
	}

	// (d) A failed sleep holds both the refused Term error and the sleep error.
	f = &fakeOps{
		table:  map[int]string{7: "lane.sh"},
		sigErr: map[int]error{7: denied},
		slpErr: context.DeadlineExceeded,
	}
	_, err = Stop(context.Background(), one, f.ops())
	if !errors.Is(err, denied) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("(d) Stop error = %v; want both %v and %v", err, denied, context.DeadlineExceeded)
	}

	// (e) A failed list holds both the refused Term error and the list error.
	f = &fakeOps{
		table:     map[int]string{7: "lane.sh"},
		sigErr:    map[int]error{7: denied},
		listErr:   errors.New("ps broke"),
		listErrAt: 2,
	}
	_, err = Stop(context.Background(), one, f.ops())
	if !errors.Is(err, denied) || err == nil || !strings.Contains(err.Error(), "ps broke") {
		t.Errorf("(e) Stop error = %v; want both %v and the list error", err, denied)
	}
}

// TestReaperPlansPaneAndMarks: the reaper roots the plan at the pane's pid and
// skips itself, a failed pane read still plans the marks and reports the
// failure, and a failed list plans nothing.
func TestReaperPlansPaneAndMarks(t *testing.T) {
	s := absPath("/s/T-1")
	f := &fakeOps{table: map[int]string{2: "anjir2 " + s, 40: "zsh", 50: "bash " + s + "/x"}}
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
	got, err := rp.Plan(context.Background(), "w1:p1", []string{s})
	if err != nil || !reflect.DeepEqual(pidsOf(got), []int{40, 41, 50}) {
		t.Fatalf("Plan = %v, %v; want [40 41 50]", pidsOf(got), err)
	}
	got, err = rp.Plan(context.Background(), "gone", []string{s})
	if err == nil || !strings.Contains(err.Error(), "pane gone: herdr down") || !reflect.DeepEqual(pidsOf(got), []int{50}) {
		t.Fatalf("Plan of a gone pane = %v, %v; want [50] and the pane error", pidsOf(got), err)
	}
	f.listErr = errors.New("ps broke")
	got, err = rp.Plan(context.Background(), "w1:p1", []string{s})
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
	s := absPath("/s/T-1")
	f := &fakeOps{table: map[int]string{2: "anjir2", 50: "bash " + s + "/x"}}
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
	if _, err := rp.Plan(ctx, "w1:p1", []string{s}); err == nil {
		t.Fatal("Plan: want the pane timeout")
	}
	if bound > paneBound {
		t.Errorf("pane read bound = %v, want at most %v: the pane read must not take the caller's bound", bound, paneBound)
	}
	if f.lists != 1 {
		t.Fatalf("lists = %d, want 1: the pane read must not use up the caller's bound", f.lists)
	}
	got, err := rp.Plan(ctx, "w1:p1", []string{s})
	if err == nil || !strings.Contains(err.Error(), "pane w1:p1: context deadline exceeded") {
		t.Fatalf("Plan = %v, %v; want the pane timeout as a warning", pidsOf(got), err)
	}
	if !reflect.DeepEqual(pidsOf(got), []int{50}) {
		t.Errorf("Plan = %v, %v; want the orphan mark [50]", pidsOf(got), err)
	}
}

func procAt(pid, ppid int, cmd, cwd string) proc.Proc {
	return proc.Proc{PID: pid, PPID: ppid, Command: cmd, Cwd: cwd}
}

// TestPlanPicksTreeByWorkingFolder: a ppid-1 process at or below a mark is a
// root only when its tree names a mark, on a path boundary, with OrbStack,
// other ppids, self, ancestors and missing folders out.
func TestPlanPicksTreeByWorkingFolder(t *testing.T) {
	mark := absPath("/scratch/anjir2-k/T-10")
	wt := absPath("/wt/t-2")
	rows := []struct {
		name  string
		all   []proc.Proc
		roots []int
		marks []string
		self  int
		want  []int
	}{
		{name: "npm node tree", all: []proc.Proc{procAt(100, 1, "npm exec ui5 serve --config ui5-mock.yaml --port 43827", mark), procAt(101, 100, "node "+mark+"/node_modules/@ui5/cli/ui5.cjs serve", "")}, marks: []string{mark}, want: []int{100, 101}},
		{name: "qunit four levels", all: []proc.Proc{procAt(200, 1, "bash qunit-headless.sh", mark), procAt(201, 200, "node qunit-headless.js", ""), procAt(202, 201, "npm exec qunit", ""), procAt(203, 202, "node "+mark+"/node_modules/qunit/bin/qunit.js", "")}, marks: []string{mark}, want: []int{200, 201, 202, 203}},
		{name: "folder below the mark", all: []proc.Proc{procAt(250, 1, "npm exec ui5 serve", mark+"/app"), procAt(251, 250, "node "+mark+"/ui5.cjs", "")}, marks: []string{mark}, want: []int{250, 251}},
		{name: "orbstack", all: []proc.Proc{procAt(300, 1, "OrbStack Helper", wt), procAt(301, 300, "orbstack-helper --serve", "")}, marks: []string{mark, wt}},
		{name: "prefix folder", all: []proc.Proc{procAt(400, 1, "npm exec ui5 serve", mark+"1"), procAt(401, 400, "node "+mark+"/ui5.cjs", "")}, marks: []string{mark}},
		{name: "ppid not one", all: []proc.Proc{procAt(500, 5, "npm exec ui5 serve", mark), procAt(501, 500, "node "+mark+"/ui5.cjs", "")}, marks: []string{mark}},
		{name: "self and ancestor in tree", all: []proc.Proc{procAt(600, 1, "npm exec ui5 serve", mark), procAt(601, 600, "zsh", ""), procAt(602, 601, "anjir2 run", ""), procAt(603, 602, "sleep 60", ""), procAt(604, 600, "node "+mark+"/ui5.cjs", "")}, marks: []string{mark}, self: 602},
		{name: "no cwd entry", all: []proc.Proc{procAt(700, 1, "npm exec ui5 serve", ""), procAt(701, 700, "node "+mark+"/ui5.cjs", "")}, marks: []string{mark}},
		{name: "pane root in mark folder", all: []proc.Proc{procAt(800, 1, "zsh", mark), procAt(801, 800, "sleep 60", "")}, roots: []int{800}, marks: []string{mark}, want: []int{800, 801}},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			if got := pidsOf(Plan(tc.all, tc.roots, tc.marks, tc.self)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Plan = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestReaperReportsWhatItLeavesAlone: ppid-1 processes standing at or below a
// mark without a mark in their tree come back as one *LeftAlone naming each.
func TestReaperReportsWhatItLeavesAlone(t *testing.T) {
	command := "python3 " + strings.Repeat("é", 100)
	dir := mark + "/sub"
	rp := &Reaper{Ops: Ops{
		List: func(context.Context) ([]proc.Proc, error) {
			return []proc.Proc{procAt(70, 1, command, ""), procAt(71, 70, "helper", ""), procAt(72, 1, "node app.js", "")}, nil
		},
		Cwd: func(_ context.Context, pids []int) (map[int]string, error) {
			if !reflect.DeepEqual(pids, []int{70, 72}) {
				t.Errorf("Cwd pids = %v, want [70 72]", pids)
			}
			return map[int]string{70: dir, 72: dir}, nil
		},
	}, Self: 2}
	got, err := rp.Plan(context.Background(), "", []string{mark})
	if len(got) != 0 {
		t.Fatalf("Plan targets = %v, want none", pidsOf(got))
	}
	if _, ok := err.(*LeftAlone); !ok {
		t.Fatalf("Plan warning = %T (%v), want the *LeftAlone itself", err, err)
	}
	text := err.Error()
	for _, want := range []string{"70", string([]rune(command)[:80]), dir, "left alone", "pid 72 left alone"} {
		if !strings.Contains(text, want) {
			t.Errorf("warning %q does not name %q", text, want)
		}
	}
	if strings.Contains(text, strings.Repeat("é", 73)) || strings.Count(text, "left alone") != 2 {
		t.Errorf("warning %q did not cut the command to 80 runes and list both", text)
	}
	if !OnlyLeftAlone(err) || !OnlyLeftAlone(fmt.Errorf("wrapped: %w", err)) {
		t.Error("OnlyLeftAlone = false for the warning or its %w wrap, want true")
	}
	if OnlyLeftAlone(nil) || OnlyLeftAlone(errors.New("plain")) || OnlyLeftAlone(errors.Join(err, errors.New("next"))) {
		t.Error("OnlyLeftAlone = true for nil, a plain error or a join, want false")
	}
	rp.PanePID = func(context.Context, string) (int, error) { return 70, nil }
	got, err = rp.Plan(context.Background(), "w1:p1", []string{mark})
	if !reflect.DeepEqual(pidsOf(got), []int{70, 71}) || err == nil || strings.Contains(err.Error(), "pid 70") || !strings.Contains(err.Error(), "pid 72") {
		t.Errorf("Plan(pane) = %v, %v; want [70 71] and only pid 72 left alone", pidsOf(got), err)
	}
}

// TestReaperCwdFailureKeepsCommandPlan: a failed folder read keeps the plan
// and warning; Ops.Cwd nil plans as today; no marks skips the seam.
func TestReaperCwdFailureKeepsCommandPlan(t *testing.T) {
	all := []proc.Proc{procAt(50, 1, "bash "+mark+"/lane.sh", ""), procAt(51, 50, "python3 helper.py", ""), procAt(60, 1, "npm exec ui5 serve", ""), procAt(61, 60, "node "+mark+"/ui5.cjs", "")}
	var asked []int
	rp := &Reaper{
		Ops: Ops{
			List: func(context.Context) ([]proc.Proc, error) { return all, nil },
			Cwd: func(_ context.Context, pids []int) (map[int]string, error) {
				asked = pids
				return nil, errors.New("lsof broke")
			},
		},
		Self: 2,
	}
	got, err := rp.Plan(context.Background(), "", []string{mark})
	if !reflect.DeepEqual(pidsOf(got), []int{50, 51}) || err == nil || !strings.Contains(err.Error(), "lsof broke") || OnlyLeftAlone(err) {
		t.Errorf("Plan with failed seam = %v, %v; want the command-line targets and the failure", pidsOf(got), err)
	}
	if !reflect.DeepEqual(asked, []int{50, 60}) {
		t.Errorf("Cwd pids = %v, want only ppid-1 pids [50 60]", asked)
	}
	rp.Ops.Cwd = nil
	if got, err = rp.Plan(context.Background(), "", []string{mark}); err != nil || !reflect.DeepEqual(pidsOf(got), []int{50, 51}) {
		t.Errorf("Plan with Cwd nil = %v, %v; want [50 51] and nil", pidsOf(got), err)
	}
	calls := 0
	rp.Ops.Cwd = func(context.Context, []int) (map[int]string, error) { calls++; return nil, nil }
	rp.PanePID = func(context.Context, string) (int, error) { return 50, nil }
	if got, err = rp.Plan(context.Background(), "w1:p1", nil); err != nil || !reflect.DeepEqual(pidsOf(got), []int{50, 51}) || calls != 0 {
		t.Errorf("Plan with no marks = %v, %v, Cwd calls %d; want [50 51], nil, 0", pidsOf(got), err, calls)
	}
}
