package flow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/report"
)

// noBriefReq is a one-shot brief request that skips the brief round and has
// no brief lane at all.
func noBriefReq() Request {
	r := briefReq()
	r.NoBriefRound = true
	r.BriefReviewer = Lane{}
	return r
}

// noBriefStopReason is the exact stop reason of a --no-brief-round task over
// its limit.
func noBriefStopReason(total, files int, id string) string {
	return fmt.Sprintf("no brief round: %d changed lines in %d file(s), over the limit of --no-brief-round, 10 lines in one file; launch it again without the flag, with --supersedes %s", total, files, id)
}

// TestNoBriefRoundRenameToChildStops uses real git: moving the scoped file to
// a child path of itself names two changed paths, although git's numstat folds
// the rename into one record, so the one-file limit stops the task.
func TestNoBriefRoundRenameToChildStops(t *testing.T) {
	// Git folds the move into one record only with rename detection on.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "diff.renames")
	t.Setenv("GIT_CONFIG_VALUE_0", "true")

	e := newEnv(t)
	e.repo = initRepo(t)
	content := strings.Repeat("line\n", 6)
	if err := os.WriteFile(filepath.Join(e.repo, "slot"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, e.repo, "add", "slot")
	git(t, e.repo, "commit", "-m", "add slot")
	e.deps.Git = Gitx{}
	e.herdr.onRun = func(dir string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		if m == nil {
			return
		}
		if err := os.Rename(filepath.Join(dir, "slot"), filepath.Join(dir, "slot.tmp")); err != nil {
			t.Errorf("move slot aside: %v", err)
			return
		}
		if err := os.MkdirAll(filepath.Join(dir, "slot"), 0o755); err != nil {
			t.Errorf("mkdir slot: %v", err)
			return
		}
		if err := os.Rename(filepath.Join(dir, "slot.tmp"), filepath.Join(dir, "slot", "child")); err != nil {
			t.Errorf("move slot to slot/child: %v", err)
			return
		}
		git(t, dir, "add", "-A")
		git(t, dir, "commit", "-m", "worker: move slot to slot/child")
		_ = report.Write(e.reportDir, m[1], "", "moved it")
	}
	r := noBriefReq()
	r.Scope = []string{"slot"}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	want := noBriefStopReason(0, 2, id)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Run error = %v, want it to hold %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if esc := eventLines(t, e.led, id, "escalate"); len(esc) != 1 || !strings.HasPrefix(esc[0], want) {
		t.Fatalf("escalate = %q, want the prefix %q", esc, want)
	}
	if !gitFails(t, e.repo, "cat-file", "-e", "main:slot/child") {
		t.Fatal("slot/child landed on main")
	}
}

// TestNoBriefRoundStartsWriter: a --no-brief-round run launches no brief
// reviewer, records the one skip verdict, stores no brief pass and lands.
func TestNoBriefRoundStartsWriter(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.git.linesByFile = map[string]int{"a.go": 10}
	e.herdr.onRun = e.workerReports("did it")
	r := noBriefReq()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 1 || e.herdr.runs != 1 {
		t.Fatalf("panes = %d, runs = %d; want only the writer", e.herdr.panes, e.herdr.runs)
	}
	if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: skipped, --no-brief-round" {
		t.Fatalf("verdict events = %q, want one skip line", got)
	}
	if _, ok, err := e.led.Setting(BriefPassedKey(r.Prompt, r.Scope)); err != nil || ok {
		t.Fatalf("BriefPassedKey setting = %v, %v; want no pass stored", ok, err)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestNoBriefRoundLimit: a --no-brief-round task lands at 10 changed lines in
// one file and stops beyond that, whatever the project cap, [size] exclude or
// --size-ok says; two files stop too, and a continue counts again.
func TestNoBriefRoundLimit(t *testing.T) {
	t.Run("ten lines lands", func(t *testing.T) {
		e := newEnv(t)
		e.git.linesByFile = map[string]int{"a.go": 10}
		e.herdr.onRun = e.workerReports("did it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, noBriefReq())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "done")
		if len(e.git.landed) != 1 {
			t.Fatalf("landed = %v, want one landing", e.git.landed)
		}
	})

	var escalateLine string
	for _, tc := range []struct {
		name    string
		cap     int
		exclude []string
		sizeOK  string
		files   map[string]int
		total   int
		count   int
	}{
		{"eleven lines with the cap off", 0, nil, "", map[string]int{"a.go": 11}, 11, 1},
		{"eleven lines under the cap", 600, nil, "", map[string]int{"a.go": 11}, 11, 1},
		{"eleven lines under [size] exclude", 600, []string{"a.go"}, "", map[string]int{"a.go": 11}, 11, 1},
		{"eleven lines with --size-ok", 600, nil, "D-7", map[string]int{"a.go": 11}, 11, 1},
		{"two files over the path count", 0, nil, "", map[string]int{"a.go": 1, "b.go": 1}, 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.project.Size.MaxChangedLines = tc.cap
			e.project.Size.Exclude = tc.exclude
			e.git.linesByFile = tc.files
			e.herdr.onRun = e.workerReports("did it")
			r := noBriefReq()
			r.SizeOK = tc.sizeOK

			id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			want := noBriefStopReason(tc.total, tc.count, id)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("Run error = %v, want it to hold %q", err, want)
			}
			wantStatus(t, e.led, id, "stopped")
			esc := eventLines(t, e.led, id, "escalate")
			if len(esc) != 1 || !strings.HasPrefix(esc[0], want) {
				t.Fatalf("escalate = %q, want the prefix %q", esc, want)
			}
			if !strings.Contains(esc[0], "worktree kept at") {
				t.Fatalf("escalate does not keep the worktree: %q", esc[0])
			}
			wantCause(t, e.led, id, causeUnset)
			if len(e.git.landed) != 0 {
				t.Fatalf("landed = %v, want nothing landed", e.git.landed)
			}
			if escalateLine == "" {
				escalateLine = esc[0]
			}
		})
	}

	t.Run("PlanContinue refuses the stop", func(t *testing.T) {
		if escalateLine == "" {
			t.Fatal("no escalate line from the stop rows")
		}
		for _, sizeOK := range []bool{false, true} {
			in, log := planInputBase(t, TierOneShot)
			log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
			log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
			log.add("cause", causeUnset)
			log.add("escalate", escalateLine)
			in.Events = log.events
			in.SizeOK = sizeOK
			want := "the last stop was not an outside cause (cause: unset)"
			if sizeOK {
				want = sizeOKStopRefusal
			}
			if plan := PlanContinue(in); plan.Reason != want || plan.Next != "" {
				t.Fatalf("PlanContinue(sizeOK=%v) = %q, %q; want refusal %q", sizeOK, plan.Next, plan.Reason, want)
			}
		}
	})

	for _, tc := range []struct {
		name  string
		lines map[string]int
		stop  bool
	}{
		{"continue lands at ten lines", map[string]int{"a.go": 10}, false},
		{"continue stops at eleven lines", map[string]int{"a.go": 11}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.git.linesByFile = tc.lines
			id, _ := seedStopped(t, e, noBriefReq())
			addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
			addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})

			_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
			if !tc.stop {
				if err != nil {
					t.Fatalf("Continue: %v", err)
				}
				wantStatus(t, e.led, id, "done")
				if len(e.git.landed) != 1 {
					t.Fatalf("landed = %v, want one landing", e.git.landed)
				}
				return
			}
			want := noBriefStopReason(11, 1, id)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("Continue error = %v, want it to hold %q", err, want)
			}
			wantStatus(t, e.led, id, "stopped")
			if esc := eventLines(t, e.led, id, "escalate"); len(esc) != 1 || !strings.HasPrefix(esc[0], want) {
				t.Fatalf("escalate = %q, want the prefix %q", esc, want)
			}
			if len(e.git.landed) != 0 {
				t.Fatalf("landed = %v, want nothing landed", e.git.landed)
			}
		})
	}
}
