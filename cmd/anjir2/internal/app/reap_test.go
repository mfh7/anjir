package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// recordReaper is a reaper and a herdr runner: it records the panes closed,
// each plan (pane, marks, and "+" when the first mark's folder still existed)
// and each stop with the panes closed by then and the pids stopped; a pane's
// plan is its own pid from pids (default 42), and the plan of pane-4 also
// fails. The close of failClose fails, so the pane and its tree must not be
// signalled. Left sets looking; the next Plan records "look" and returns no
// targets (or lookErr) without asking planHook.
type recordReaper struct {
	closed, calls []string
	failClose     string
	pids          map[string]int
	stops         [][]int
	planHook      func(pane string, marks []string) ([]proc.Proc, error)
	looking       bool
	lookErr       error
	left          []proc.Proc
}

func (r *recordReaper) Run(_ context.Context, args ...string) (string, error) {
	if len(args) >= 3 && args[0] == "pane" && args[1] == "close" {
		if args[2] == r.failClose {
			return "", errors.New("herdr down")
		}
		r.closed = append(r.closed, args[2])
		return "", nil
	}
	return "", fmt.Errorf("no %v", args)
}

func (r *recordReaper) plan(pane string) int {
	if pid, ok := r.pids[pane]; ok {
		return pid
	}
	return 42
}

func (r *recordReaper) Plan(_ context.Context, pane string, marks []string) ([]proc.Proc, error) {
	if r.looking {
		r.looking = false
		r.calls = append(r.calls, "look")
		return nil, r.lookErr
	}
	line := "plan " + pane + "|" + strings.Join(marks, ",")
	if len(marks) > 0 {
		if _, err := os.Stat(marks[0]); err == nil {
			line += "+"
		}
	}
	r.calls = append(r.calls, line+strings.Join(r.closed, ","))
	if r.planHook != nil {
		return r.planHook(pane, marks)
	}
	if pane == "pane-4" {
		return []proc.Proc{{PID: r.plan(pane)}}, errors.New("pane pane-4: herdr down")
	}
	return []proc.Proc{{PID: r.plan(pane)}}, nil
}

func (r *recordReaper) Stop(_ context.Context, targets []proc.Proc) (reap.Report, error) {
	var pids []int
	for _, p := range targets {
		pids = append(pids, p.PID)
	}
	r.stops = append(r.stops, pids)
	r.calls = append(r.calls, "stop "+strings.Join(r.closed, ","))
	return reap.Report{Stopped: pids}, nil
}

func (r *recordReaper) Left(context.Context, []proc.Proc) ([]proc.Proc, error) {
	r.looking = true
	return r.left, nil
}

// marksOf is the reaper's mark list for task id as one string; it fails when a
// mark resolved out of its root, which the tests' paths never do.
func marksOf(t *testing.T, repo, id, worktree string) string {
	t.Helper()
	marks, warn := flow.ReapMarks(repo, id, worktree)
	if warn != nil {
		t.Fatalf("ReapMarks(%q) = %v", worktree, warn)
	}
	return strings.Join(marks, ",")
}

// TestCloseAndCleanReap: a close reaps the orphans of the task's scratch
// folder and worktree before the folder goes, looks again and records the
// result; a clean does the same for a done task whose folder is left, planning
// once for the tasks and looking after each stop, and plans the tree of each
// pane it closes (the kept panes of a stopped task) before the close and
// signals them after; each reap prints one line on stderr, and so does a failed
// plan.
func TestCloseAndCleanReap(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		for _, status := range []string{"stopped", "done", "stopped"} {
			id := stoppedTask(t, l, status)
			if err := l.SetStatus(id, status); err != nil {
				t.Fatal(err)
			}
			if _, err := scratch.Create(repo, id); err != nil {
				t.Fatal(err)
			}
		}
		if err := l.SetTaskRequest("T-1", "{}", "/wt/t-1"); err != nil {
			t.Fatal(err)
		}
		for _, pane := range []string{"pane-3", "pane-4"} {
			if _, err := l.StartRun("T-3", "worker", "pi", "", pane, ""); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := &recordReaper{}
	var stderr bytes.Buffer
	a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
	if err := a.CloseWithCause(repo, "T-1", "writer", "broke it"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Clean(context.Background(), repo, ""); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"plan |" + marksOf(t, repo, "T-1", "/wt/t-1") + "+", "stop ", "look",
		// Clean's one plan for both finished tasks; T-1's folder is gone, so no "+".
		"plan |" + marksOf(t, repo, "T-1", "/wt/t-1") + "," + marksOf(t, repo, "T-2", ""),
		// T-1 is closed and its folder is gone; clean still reaps its marks.
		"plan |" + marksOf(t, repo, "T-1", "/wt/t-1"), "stop ", "look",
		"plan |" + marksOf(t, repo, "T-2", "") + "+", "stop ", "look",
		"plan pane-3|", "plan pane-4|", "stop pane-3,pane-4", "stop pane-3,pane-4", "look", "look",
	}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("reaper calls = %q, want %q", r.calls, want)
	}
	lines := []string{
		"anjir2: T-1: reap: stopped 1 process (pids 42); checked, no process of this task is left",
		"anjir2: T-1: reap: stopped 1 process (pids 42); checked, no process of this task is left",
		"anjir2: T-2: reap: stopped 1 process (pids 42); checked, no process of this task is left",
		"anjir2: T-3: reap: pane pane-4: herdr down",
		"anjir2: T-3: reap: stopped 1 process (pids 42); checked, no process of this task is left",
		"anjir2: T-3: reap: stopped 1 process (pids 42); not checked: reap: pane pane-4: herdr down",
	}
	if got := strings.Split(strings.TrimSpace(stderr.String()), "\n"); !reflect.DeepEqual(got, lines) {
		t.Errorf("stderr = %q, want %q", got, lines)
	}
}

// TestReaperNeedsTheRealHerdr: Opts.Reap wins; with a fake herdr runner and
// no Opts.Reap nothing is reaped, so a test never signals a process; the real
// reaper skips this process and its ancestors and reads the pane's shell only
// through a pane client, which the flow's reaper gets.
func TestReaperNeedsTheRealHerdr(t *testing.T) {
	r := &recordReaper{}
	if got := New(Opts{Reap: r, Herdr: failRunner{t}}).reaper(nil); got != r {
		t.Errorf("reaper with Opts.Reap = %v, want it", got)
	}
	if got := New(Opts{Herdr: failRunner{t}}).reaper(nil); got != nil {
		t.Errorf("reaper with a fake herdr = %v, want nil", got)
	}
	rp, ok := New(Opts{}).reaper(nil).(*reap.Reaper)
	if !ok || rp.Self != os.Getpid() || rp.PanePID != nil {
		t.Fatalf("real reaper without a pane client = %+v, want Self %d and no PanePID", rp, os.Getpid())
	}
	repo := t.TempDir()
	d, err := New(Opts{}).flowDeps(mustLedger(t, repo), repo, config.Project{}, &herdr.Owned{})
	if rp, _ = d.Reap.(*reap.Reaper); err != nil || rp == nil || rp.PanePID == nil {
		t.Errorf("flow's reaper with a pane client = %+v, %v; want a PanePID", rp, err)
	}
}

// TestCleanFailedCloseSignalsNothing: clean plans the tree of every pane it
// closes, but a pane whose close failed keeps its tree: nothing is signalled
// for it and no reap line is printed; its orphans fall to the marks pass of a
// later close or clean.
func TestCleanFailedCloseSignalsNothing(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
		if _, err := l.StartRun("T-1", "worker", "pi", "", "pane-9", ""); err != nil {
			t.Fatal(err)
		}
	})
	r := &recordReaper{failClose: "pane-9"}
	var stderr bytes.Buffer
	a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
	if _, err := a.Clean(context.Background(), repo, ""); err == nil {
		t.Fatal("Clean: the failed close must be in the returned error")
	}
	if want := []string{"plan pane-9|"}; !reflect.DeepEqual(r.calls, want) {
		t.Errorf("reaper calls = %q, want %q and no stop", r.calls, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty: a failed close signals nothing", stderr.String())
	}
}

// TestCleanMixedCloseStopsEachPaneOwnTree: clean stops only the targets of
// panes whose close succeeded; the closed pane's stop names its own pid alone.
func TestCleanMixedCloseStopsEachPaneOwnTree(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
		for _, pane := range []string{"pane-9", "pane-10"} {
			if _, err := l.StartRun("T-1", "worker", "pi", "", pane, ""); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := &recordReaper{failClose: "pane-9", pids: map[string]int{"pane-9": 91, "pane-10": 100}}
	var stderr bytes.Buffer
	a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
	if _, err := a.Clean(context.Background(), repo, ""); err == nil {
		t.Fatal("Clean: the failed close must be in the returned error")
	}
	if want := []string{"plan pane-9|", "plan pane-10|", "stop pane-10", "look"}; !reflect.DeepEqual(r.calls, want) {
		t.Errorf("reaper calls = %q, want %q: only the closed pane is stopped", r.calls, want)
	}
	if want := [][]int{{100}}; !reflect.DeepEqual(r.stops, want) {
		t.Errorf("stops = %v, want %v: pane-10's own pid only, never pane-9's 91", r.stops, want)
	}
	lines := []string{"anjir2: T-1: reap: stopped 1 process (pids 100); checked, no process of this task is left"}
	if got := strings.Split(strings.TrimSpace(stderr.String()), "\n"); !reflect.DeepEqual(got, lines) {
		t.Errorf("stderr = %q, want %q", got, lines)
	}
}

// TestCloseReapMarkEscapeIsAWarning: a worktree link out of its own folder is
// dropped before the plan, so the unrelated folder it points at is never a
// mark; the close prints the drop inside its one reap line and still stops the
// orphans of the scratch folder.
func TestCloseReapMarkEscapeIsAWarning(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	wt, out := filepath.Join(dir, "worktrees", "T-1"), filepath.Join(dir, "unrelated")
	if err := errors.Join(os.MkdirAll(filepath.Dir(wt), 0o700), os.MkdirAll(out, 0o700), os.Symlink(out, wt)); err != nil {
		t.Fatal(err)
	}
	worktree := wt
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
		if err := l.SetTaskRequest("T-1", "{}", worktree); err != nil {
			t.Fatal(err)
		}
		if _, err := scratch.Create(repo, "T-1"); err != nil {
			t.Fatal(err)
		}
	})
	r := &recordReaper{}
	var stderr bytes.Buffer
	a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
	if err := a.CloseWithCause(repo, "T-1", "writer", "broke it"); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "anjir2: T-1: reap: stopped 1 process (pids 42); not checked: reap: mark ") || !strings.Contains(lines[0], out) {
		t.Errorf("stderr = %q, want one line with the stop then the dropped mark naming %s", stderr.String(), out)
	}
	for _, call := range r.calls {
		if strings.Contains(call, out) {
			t.Errorf("plan = %q, want no mark under %s", call, out)
		}
	}
}

// TestCleanPlansOnceWhenNothingIsLeft: clean plans once for three finished
// tasks and prints the joint warning once when nothing is left; a target or a
// failed joint plan goes on per task as today, with a look after each stop and
// T-2's dropped mark inside its own line.
func TestCleanPlansOnceWhenNothingIsLeft(t *testing.T) {
	testenv.TempDir(t)
	rows := []struct {
		name       string
		plan       func(call int, marks []string) ([]proc.Proc, error)
		wantPer    []string // calls after the joint plan: "plan T-1", "stop ", "look"
		wantStderr []string // stderr lines in order
	}{
		{name: "nothing left", plan: func(int, []string) ([]proc.Proc, error) { return nil, nil }, wantStderr: []string{"anjir2: T-2: reap: mark "}},
		{name: "left alone", plan: func(_ int, m []string) ([]proc.Proc, error) {
			return nil, &reap.LeftAlone{Procs: []proc.Proc{{PID: 77, Command: "python3 -m http.server", Cwd: m[0]}, {PID: 78, Command: "node helper.js", Cwd: m[0]}}}
		}, wantStderr: []string{"anjir2: T-2: reap: mark ", `anjir2: reap: pid 77 left alone: "python3 -m http.server" in `, `anjir2: pid 78 left alone: "node helper.js" in `}},
		{name: "with a target", plan: func(int, []string) ([]proc.Proc, error) { return []proc.Proc{{PID: 42}}, nil }, wantPer: []string{"plan T-1", "stop ", "look", "plan T-2", "stop ", "look", "plan T-3", "stop ", "look"}, wantStderr: []string{
			"anjir2: T-1: reap: stopped 1 process (pids 42); checked, no process of this task is left",
			"anjir2: T-2: reap: stopped 1 process (pids 42); not checked: reap: mark ",
			"anjir2: T-3: reap: stopped 1 process (pids 42); checked, no process of this task is left"}},
		{name: "failed joint plan", plan: func(call int, _ []string) ([]proc.Proc, error) {
			if call == 1 {
				return nil, errors.New("lsof broke")
			}
			if call == 3 {
				return []proc.Proc{{PID: 55}}, nil
			}
			return nil, nil
		}, wantPer: []string{"plan T-1", "plan T-2", "stop ", "look", "plan T-3"}, wantStderr: []string{"anjir2: T-2: reap: stopped 1 process (pids 55); not checked: reap: mark "}},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			repo := sessionLedger(t, nil)
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			wt, out := filepath.Join(dir, "worktrees", "T-2"), filepath.Join(dir, "unrelated")
			if err := errors.Join(os.MkdirAll(filepath.Dir(wt), 0o700), os.MkdirAll(out, 0o700), os.Symlink(out, wt)); err != nil {
				t.Fatal(err)
			}
			withLedger(t, repo, func(l *ledger.Ledger) {
				for range 3 {
					id := stoppedTask(t, l, "done")
					if err := l.SetStatus(id, "done"); err != nil {
						t.Fatal(err)
					}
					if _, err := scratch.Create(repo, id); err != nil {
						t.Fatal(err)
					}
				}
				if err := l.SetTaskRequest("T-2", "{}", wt); err != nil {
					t.Fatal(err)
				}
			})
			wts := map[string]string{"T-1": "", "T-2": wt, "T-3": ""}
			markOf := func(id string) string {
				marks, _ := flow.ReapMarks(repo, id, wts[id])
				return strings.Join(marks, ",")
			}
			want := []string{"plan |" + markOf("T-1") + "," + markOf("T-2") + "," + markOf("T-3") + "+"}
			for _, e := range tc.wantPer {
				if id, ok := strings.CutPrefix(e, "plan "); ok {
					want = append(want, "plan |"+markOf(id)+"+")
				} else {
					want = append(want, e)
				}
			}
			calls := 0
			r := &recordReaper{planHook: func(_ string, marks []string) ([]proc.Proc, error) {
				calls++
				return tc.plan(calls, marks)
			}}
			var stderr bytes.Buffer
			a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
			if _, err := a.Clean(context.Background(), repo, ""); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(r.calls, want) {
				t.Errorf("reaper calls = %q, want %q", r.calls, want)
			}
			var rest []string
			for _, ln := range strings.Split(strings.TrimSpace(stderr.String()), "\n") {
				if ln != "" {
					rest = append(rest, ln)
				}
			}
			if len(rest) != len(tc.wantStderr) {
				t.Fatalf("stderr lines = %q, want %q", rest, tc.wantStderr)
			}
			for i, prefix := range tc.wantStderr {
				if !strings.HasPrefix(rest[i], prefix) {
					t.Errorf("stderr line %d = %q, want it to start with %q", i+1, rest[i], prefix)
				}
				if strings.HasSuffix(prefix, "reap: mark ") && !strings.Contains(rest[i], out) {
					t.Errorf("stderr line %d = %q, want the dropped mark naming %s", i+1, rest[i], out)
				}
			}
			if strings.Contains(stderr.String(), "lsof broke") {
				t.Errorf("stderr = %q, must not print the failed joint plan", stderr.String())
			}
		})
	}
}

// TestCloseRecordsTheLook: a close ends one task, so it always prints one reap
// line and records the same line as the newest watchdog event of the task,
// whether there was nothing to stop, something stopped, a leftover or a failed
// look; the close still succeeds and the task stays closed.
func TestCloseRecordsTheLook(t *testing.T) {
	rows := []struct {
		name     string
		planHook func(string, []string) ([]proc.Proc, error)
		left     []proc.Proc
		lookErr  error
		want     string
	}{
		{name: "nothing to stop", planHook: func(string, []string) ([]proc.Proc, error) { return nil, nil },
			want: "reap: checked, no process of this task is left"},
		{name: "one stopped", want: "reap: stopped 1 process (pids 42); checked, no process of this task is left"},
		{name: "a leftover", left: []proc.Proc{{PID: 7, Command: "sh"}},
			want: "reap: stopped 1 process (pids 42); still running after the stop: 7 sh"},
		{name: "a failed look", lookErr: errors.New("ps broke"),
			want: "reap: stopped 1 process (pids 42); not checked: ps broke"},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			testenv.TempDir(t)
			repo := sessionLedger(t, nil)
			withLedger(t, repo, func(l *ledger.Ledger) {
				stoppedTask(t, l, "stopped")
			})
			r := &recordReaper{planHook: tc.planHook, left: tc.left, lookErr: tc.lookErr}
			var stderr bytes.Buffer
			a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
			if err := a.CloseWithCause(repo, "T-1", "writer", "broke it"); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(stderr.String()); got != "anjir2: T-1: "+tc.want {
				t.Errorf("stderr = %q, want %q", got, "anjir2: T-1: "+tc.want)
			}
			withLedger(t, repo, func(l *ledger.Ledger) {
				task, err := l.Task("T-1")
				if err != nil || task.Status != "closed" {
					t.Fatalf("task = %+v (%v), want closed", task, err)
				}
				events, err := l.Events("T-1")
				if err != nil {
					t.Fatal(err)
				}
				var reaps []string
				for _, e := range events {
					if e.Kind == "watchdog" && strings.HasPrefix(e.Line, "reap: ") {
						reaps = append(reaps, e.Line)
					}
				}
				if len(reaps) != 1 || reaps[0] != tc.want {
					t.Errorf("watchdog events = %q, want [%q]", reaps, tc.want)
				}
			})
		})
	}
}

// TestCloseNoReaperNoEvent: with a fake herdr and no Opts.Reap the close writes
// no reap line and no watchdog event that starts with "reap: ".
func TestCloseNoReaperNoEvent(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
	})
	var stderr bytes.Buffer
	a := New(Opts{Herdr: failRunner{t}, Stderr: &stderr})
	if err := a.CloseWithCause(repo, "T-1", "writer", "broke it"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stderr.String(), "reap: ") {
		t.Errorf("stderr = %q, want no reap line", stderr.String())
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		events, err := l.Events("T-1")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Kind == "watchdog" && strings.HasPrefix(e.Line, "reap: ") {
				t.Errorf("watchdog event = %q, want none", e.Line)
			}
		}
	})
}

// TestCleanLooksAfterEveryStop: with one stopped task that has two panes, clean
// stops both panes before it looks for either, so a look never names the other
// pane's tree as still running; with a leftover the line names it, Clean's
// count and error stay as today and clean writes no watchdog event.
func TestCleanLooksAfterEveryStop(t *testing.T) {
	testenv.TempDir(t)
	repo := sessionLedger(t, nil)
	withLedger(t, repo, func(l *ledger.Ledger) {
		stoppedTask(t, l, "stopped")
		for _, pane := range []string{"pane-1", "pane-2"} {
			if _, err := l.StartRun("T-1", "worker", "pi", "", pane, ""); err != nil {
				t.Fatal(err)
			}
		}
	})
	r := &recordReaper{left: []proc.Proc{{PID: 7, Command: "sh"}}}
	var stderr bytes.Buffer
	a := New(Opts{Reap: r, Herdr: r, Stderr: &stderr})
	n, err := a.Clean(context.Background(), repo, "")
	if err != nil || n != 2 {
		t.Fatalf("Clean = %d, %v; want 2, nil", n, err)
	}
	want := []string{"plan pane-1|", "plan pane-2|", "stop pane-1,pane-2", "stop pane-1,pane-2", "look", "look"}
	if !reflect.DeepEqual(r.calls, want) {
		t.Errorf("reaper calls = %q, want %q", r.calls, want)
	}
	lines := []string{
		"anjir2: T-1: reap: stopped 1 process (pids 42); still running after the stop: 7 sh",
		"anjir2: T-1: reap: stopped 1 process (pids 42); still running after the stop: 7 sh",
	}
	if got := strings.Split(strings.TrimSpace(stderr.String()), "\n"); !reflect.DeepEqual(got, lines) {
		t.Errorf("stderr = %q, want %q", got, lines)
	}
	withLedger(t, repo, func(l *ledger.Ledger) {
		events, err := l.Events("T-1")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Kind == "watchdog" && strings.HasPrefix(e.Line, "reap: ") {
				t.Errorf("watchdog event = %q, want none from clean", e.Line)
			}
		}
	})
}
