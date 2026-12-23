package flow

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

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
