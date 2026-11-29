package flow

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// briefOnlyReq is briefReq with BriefOnly set.
func briefOnlyReq() Request {
	r := briefReq()
	r.BriefOnly = true
	return r
}

// TestBriefOnlyEndsAfterBriefRound: a brief-only run starts no writer. A round
// that does not block closes the task with BriefOnlyClose, removes its worktree
// and scratch folder; a failed removal keeps it closed and names the tree; a
// blocking round stops it as any brief block does, so a later run can answer
// it with --brief-fixed.
func TestBriefOnlyEndsAfterBriefRound(t *testing.T) {
	t.Run("ok closes", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "closed")
		if e.herdr.panes != 1 || e.herdr.runs != 1 {
			t.Fatalf("panes = %d, launches = %d; want only the brief reviewer", e.herdr.panes, e.herdr.runs)
		}
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: OK" {
			t.Fatalf("verdict events = %q, want one brief: OK", got)
		}
		if got := eventLines(t, e.led, id, "close"); len(got) != 1 || got[0] != BriefOnlyClose {
			t.Fatalf("close events = %q, want %q", got, BriefOnlyClose)
		}
		if len(e.git.removed) != 1 {
			t.Fatalf("removed worktrees = %v, want the task's one", e.git.removed)
		}
		if _, err := os.Stat(wantScratchDir(e, id)); !os.IsNotExist(err) {
			t.Fatalf("scratch folder still exists (stat: %v)", err)
		}
		if len(e.git.landed) != 0 {
			t.Fatalf("landed = %v, want nothing", e.git.landed)
		}
	})
	t.Run("blocking stops", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)

		id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
		if err == nil {
			t.Fatal("Run: want an error for a blocking brief")
		}
		wantStatus(t, e.led, id, "stopped")
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: blocking: parse drops the last byte" {
			t.Fatalf("verdict events = %q, want the blocking brief", got)
		}
		if e.herdr.runs != 1 {
			t.Fatalf("launches = %d, want only the brief reviewer", e.herdr.runs)
		}

		// The real launch answers the brief-only task's gaps and skips the round.
		e.herdr.panes, e.herdr.runs = 0, 0
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
		r := briefReq()
		r.BriefFixed = id
		next, err := Run(context.Background(), e.deps, e.repo, e.project, r)
		if err != nil {
			t.Fatalf("real Run: %v", err)
		}
		wantStatus(t, e.led, next, "done")
		if e.herdr.runs != 1 {
			t.Fatalf("launches = %d, want only the writer", e.herdr.runs)
		}
	})
	t.Run("skipped closes", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		r := briefOnlyReq()
		r.BriefReviewer = Lane{}

		id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		wantStatus(t, e.led, id, "closed")
		if got := eventLines(t, e.led, id, "verdict"); len(got) != 1 || got[0] != "brief: skipped, no reviewer on another model" {
			t.Fatalf("verdict events = %q, want the skipped brief", got)
		}
		if e.herdr.panes != 0 {
			t.Fatalf("panes = %d, want none", e.herdr.panes)
		}
	})
	t.Run("worktree removal fails", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
		e.git.removeWorktreeErr = errors.New("busy")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, briefOnlyReq())
		if err == nil {
			t.Fatal("Run: want the removal error")
		}
		wantStatus(t, e.led, id, "closed")
		if got := eventLines(t, e.led, id, "close"); len(got) != 1 || got[0] != BriefOnlyClose {
			t.Fatalf("close events = %q, want %q", got, BriefOnlyClose)
		}
		if got := eventLines(t, e.led, id, "cause"); len(got) != 0 {
			t.Fatalf("cause events = %q, want none (finalize not run)", got)
		}
		warn := eventLines(t, e.led, id, "watchdog")
		if len(warn) != 1 || !strings.Contains(warn[0], "not removed after the brief-only close: busy") {
			t.Fatalf("watchdog events = %q, want the leftover worktree named", warn)
		}
	})
}

// TestContinueBriefOnlyNeverWrites: a brief-only task stopped from outside
// after its brief round continues to the close, never to a writer: the stored
// BriefOnly holds on the continue path too.
func TestContinueBriefOnlyNeverWrites(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id, _ := seedStopped(t, e, briefOnlyReq())
	addDoneBriefRun(t, e, id)
	if err := e.led.AddEvent(id, "verdict", "brief: OK"); err != nil {
		t.Fatal(err)
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "closed")
	if e.herdr.runs != 0 {
		t.Fatalf("launches = %d, want none", e.herdr.runs)
	}
}
