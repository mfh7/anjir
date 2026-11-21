package app

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/handseat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// boundsRepo is archRepo with extra project keys appended and committed.
func boundsRepo(t *testing.T, extra string) string {
	t.Helper()
	repo := archRepo(t)
	if extra == "" {
		return repo
	}
	path := filepath.Join(repo, ".anjir2", "project.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, []byte(extra)...), 0o644); err != nil {
		t.Fatal(err)
	}
	archGit(t, repo, "add", "-A")
	archGit(t, repo, "commit", "-m", "extra project keys")
	return repo
}

// boundsRun runs one task through App.Run with the given project keys and
// herdr runner, and returns the repository and the run's stderr.
func boundsRun(t *testing.T, o Opts, extra string, runner herdr.Runner, f *archHerdr, work func(repo, id string)) (string, *bytes.Buffer) {
	t.Helper()
	repo := boundsRepo(t, extra)
	f.repo = repo
	var stderr bytes.Buffer
	o.Herdr = runner
	o.HerdrBin = "/nonexistent/anjir2-tests-must-not-run-herdr"
	o.Stderr = &stderr
	o.NoBoard = true
	o.NoWatchdog = true
	a := New(o)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatal(err)
	}
	if err := a.Set(repo, architectPaneKey, "arch:pane"); err != nil {
		t.Fatal(err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("architect.summary.after", "0"); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	f.onRun = archWorker(t, a, repo, work)
	if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return repo, &stderr
}

// ctxCheckRunner fails a herdr call whose context is already done, so a
// timeout that collapsed to zero is visible as a failed send.
type ctxCheckRunner struct {
	*archHerdr
	sawDone atomic.Bool
}

func (r *ctxCheckRunner) Run(ctx context.Context, args ...string) (string, error) {
	if ctx.Err() != nil {
		r.sawDone.Store(true)
		return "", ctx.Err()
	}
	return r.archHerdr.Run(ctx, args...)
}

// ctxNotifier records whether the context it was given was already done.
type ctxNotifier struct {
	sawDone bool
}

func (n *ctxNotifier) Notify(ctx context.Context, pane, text string) error {
	if ctx.Err() != nil {
		n.sawDone = true
		return ctx.Err()
	}
	return nil
}

// insertRunningHandRun adds a second running hand run directly: StartHandRun
// refuses a second running run, and the newest-run cases need two.
func insertRunningHandRun(t *testing.T, repo, task, role string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO runs (task, role, harness, model, pane, status, started_at, origin) VALUES (?, ?, 'pi', 'm1', 'pane-second', 'running', ?, 'hand')`,
		task, role, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
}

// TestWriterSeatOfFallbacks: an empty, undecodable or seatless stored request
// gives the fallback; a request naming a seat gives that seat.
func TestWriterSeatOfFallbacks(t *testing.T) {
	cases := []struct {
		name     string
		encoded  string
		fallback string
		want     string
	}{
		{"empty request", "", "code-writer", "code-writer"},
		{"undecodable request", "{not json", "code-writer", "code-writer"},
		{"empty seat", `{"Seat":""}`, "code-writer", "code-writer"},
		{"named seat", `{"Seat":"doc-writer"}`, "code-writer", "doc-writer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := writerSeatOf(c.encoded, c.fallback); got != c.want {
				t.Fatalf("writerSeatOf(%q, %q) = %q, want %q", c.encoded, c.fallback, got, c.want)
			}
		})
	}
}

// TestRemoveReviewTreeSilentOnSuccess: a review tree that is removed cleanly
// writes no warning to stderr.
func TestRemoveReviewTreeSilentOnSuccess(t *testing.T) {
	repo := archRepo(t)
	l := mustLedger(t, repo)
	id, err := l.NewTask("a task", "one-shot", "b")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(t.TempDir(), "review-"+id)
	if err := gitx.AddLandWorktree(repo, worktree, handseat.ReviewBranch(id), "HEAD"); err != nil {
		t.Fatalf("AddLandWorktree: %v", err)
	}
	if err := l.SetTaskRequest(id, "{}", worktree); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "dispatch", handseat.ReviewTreeEventPrefix+worktree); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	New(Opts{Stderr: &stderr}).removeReviewTree(l, repo, id, 0)
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("the review worktree still exists: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want nothing on a clean removal", stderr.String())
	}
}

// TestCloseHandRunsDoneWithoutHandRuns: a done task with no hand run returns
// false and prints nothing; with one hand run it returns true and says so.
func TestCloseHandRunsDoneWithoutHandRuns(t *testing.T) {
	t.Run("no hand run", func(t *testing.T) {
		repo := archRepo(t)
		l := mustLedger(t, repo)
		id, err := l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		task, err := l.Task(id)
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		done, err := New(Opts{Stderr: &stderr}).closeHandRuns(l, repo, task)
		if err != nil {
			t.Fatalf("closeHandRuns: %v", err)
		}
		if done {
			t.Fatal("closeHandRuns = true, want false with no hand run")
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want nothing", stderr.String())
		}
	})

	t.Run("one hand run", func(t *testing.T) {
		repo := archRepo(t)
		l := mustLedger(t, repo)
		id, err := l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		if _, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		task, err := l.Task(id)
		if err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		done, err := New(Opts{Stderr: &stderr}).closeHandRuns(l, repo, task)
		if err != nil {
			t.Fatalf("closeHandRuns: %v", err)
		}
		if !done {
			t.Fatal("closeHandRuns = false, want true with a hand run")
		}
		if want := id + " is done and stays done; ended 1 hand run(s)\n"; !strings.Contains(stderr.String(), want) {
			t.Fatalf("stderr = %q, want %q", stderr.String(), want)
		}
	})
}

// TestEndReportedHandRunEndsTheNewestMatchingRun: the loop walks from the
// newest running run to the older matching one, and the writer case removes
// the review tree after the run ends.
func TestEndReportedHandRunEndsTheNewestMatchingRun(t *testing.T) {
	t.Run("writer with a newer reviewer run", func(t *testing.T) {
		repo := archRepo(t)
		l := mustLedger(t, repo)
		id, err := l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		older, err := l.StartHandRun(id, "code-writer", "pi", "m1", "", "")
		if err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		insertRunningHandRun(t, repo, id, "code-reviewer")
		if err := New(Opts{Stderr: &bytes.Buffer{}}).endReportedHandRun(l, repo, id, "", ""); err != nil {
			t.Fatalf("endReportedHandRun: %v", err)
		}
		runs, err := l.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) != 2 || runs[0].ID != older || runs[0].Status != "done" || runs[1].Status != "running" {
			t.Fatalf("runs = %+v, want the older writer run done and the newer reviewer run running", runs)
		}
	})

	t.Run("reviewer with a newer writer run", func(t *testing.T) {
		repo := archRepo(t)
		l := mustLedger(t, repo)
		id, err := l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		older, err := l.StartHandRun(id, "code-reviewer", "pi", "m1", "", "")
		if err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		insertRunningHandRun(t, repo, id, "code-writer")
		if err := New(Opts{Stderr: &bytes.Buffer{}}).endReportedHandRun(l, repo, id, "reviewer", ""); err != nil {
			t.Fatalf("endReportedHandRun: %v", err)
		}
		runs, err := l.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) != 2 || runs[0].ID != older || runs[0].Status != "done" || runs[1].Status != "running" {
			t.Fatalf("runs = %+v, want the older reviewer run done and the newer writer run running", runs)
		}
	})

	t.Run("writer removes the review tree", func(t *testing.T) {
		repo := archRepo(t)
		l := mustLedger(t, repo)
		id, err := l.NewTask("a task", "one-shot", "b")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		worktree := filepath.Join(t.TempDir(), "review-"+id)
		if err := gitx.AddLandWorktree(repo, worktree, handseat.ReviewBranch(id), "HEAD"); err != nil {
			t.Fatalf("AddLandWorktree: %v", err)
		}
		if err := l.SetTaskRequest(id, "{}", worktree); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(id, "dispatch", handseat.ReviewTreeEventPrefix+worktree); err != nil {
			t.Fatal(err)
		}
		if _, err := l.StartHandRun(id, "code-writer", "pi", "m1", "", ""); err != nil {
			t.Fatalf("StartHandRun: %v", err)
		}
		if err := New(Opts{Stderr: &bytes.Buffer{}}).endReportedHandRun(l, repo, id, "", ""); err != nil {
			t.Fatalf("endReportedHandRun: %v", err)
		}
		if _, err := os.Stat(worktree); !os.IsNotExist(err) {
			t.Fatalf("the review worktree still exists after the writer run ended: %v", err)
		}
	})
}

// TestRunKeepPanesLine: keep_panes prints the kept-panes line only when the
// run made a task.
func TestRunKeepPanesLine(t *testing.T) {
	t.Run("with a task", func(t *testing.T) {
		f := &archHerdr{}
		_, stderr := boundsRun(t, Opts{}, "\nkeep_panes = true\n", f, f, nil)
		if !strings.Contains(stderr.String(), "panes of T-1 kept open") {
			t.Fatalf("stderr = %q, want the kept-panes line", stderr.String())
		}
	})

	t.Run("without a task", func(t *testing.T) {
		repo := boundsRepo(t, "\nkeep_panes = true\n")
		if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		f := &archHerdr{repo: repo}
		var stderr bytes.Buffer
		a := New(Opts{Herdr: f, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: &stderr, NoBoard: true, NoWatchdog: true})
		if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Dirty", Prompt: "work"}); err == nil {
			t.Fatal("Run accepted a dirty repository")
		}
		if strings.Contains(stderr.String(), "panes of") {
			t.Fatalf("stderr = %q, want no kept-panes line without a task id", stderr.String())
		}
	})
}

// TestRunFlushAndNotifyGetLiveContext: the final flush and ArchitectNotify
// both get a context that is not done, so a timeout that collapsed to zero
// fails the send.
func TestRunFlushAndNotifyGetLiveContext(t *testing.T) {
	t.Run("final flush", func(t *testing.T) {
		old := architectFeedInterval
		architectFeedInterval = time.Hour
		defer func() { architectFeedInterval = old }()

		f := &archHerdr{}
		r := &ctxCheckRunner{archHerdr: f}
		_, stderr := boundsRun(t, Opts{}, "", r, f, nil)
		if r.sawDone.Load() {
			t.Fatal("the final flush saw a done context")
		}
		if strings.Contains(stderr.String(), "architect feed") {
			t.Fatalf("stderr = %q, want no feed error", stderr.String())
		}
	})

	t.Run("architect notify", func(t *testing.T) {
		n := &ctxNotifier{}
		saved := decisionNotifier
		decisionNotifier = func(*App, string, deliver.Settings) architect.Notifier { return n }
		defer func() { decisionNotifier = saved }()

		repo := t.TempDir()
		l := mustLedger(t, repo)
		if err := l.SetSetting(architectPaneKey, "arch-pane"); err != nil {
			t.Fatal(err)
		}
		d, err := New(Opts{}).flowDeps(l, repo, config.Project{}, nil)
		if err != nil {
			t.Fatalf("flowDeps: %v", err)
		}
		if err := d.ArchitectNotify(context.Background(), "line"); err != nil {
			t.Fatalf("ArchitectNotify: %v", err)
		}
		if n.sawDone {
			t.Fatal("ArchitectNotify saw a done context")
		}
	})
}

// TestFlowDepsStall: the stall bound is stall_after_minutes in minutes, and a
// positive Opts.StallAfter overrides it.
func TestFlowDepsStall(t *testing.T) {
	repo := t.TempDir()
	l := mustLedger(t, repo)
	d, err := New(Opts{}).flowDeps(l, repo, config.Project{StallAfterMinutes: 25}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.StallAfter != 25*time.Minute {
		t.Fatalf("StallAfter = %s, want 25m", d.StallAfter)
	}
	d, err = New(Opts{StallAfter: 7 * time.Minute}).flowDeps(l, repo, config.Project{StallAfterMinutes: 25}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.StallAfter != 7*time.Minute {
		t.Fatalf("StallAfter = %s, want the 7m override", d.StallAfter)
	}
}

// TestRunArchitectFeedOffWithoutPane: with no HERDR_PANE_ID the feed returns
// at once and sends nothing.
func TestRunArchitectFeedOffWithoutPane(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	l := mustLedger(t, t.TempDir())
	a := New(Opts{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.runArchitectFeed(ctx, &ctxNotifier{}, l, &architectFeedLog{w: &bytes.Buffer{}})
	}()
	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		cancel()
		t.Fatal("runArchitectFeed did not return at once without a pane")
	}
}

// TestResolveRequestReviewerAltsError: an error from the reviewer
// alternatives comes back from the request resolution.
func TestResolveRequestReviewerAltsError(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Actors = []config.Actor{{Name: "NoWs", Model: "am"}}
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Actor: "NoWs"}}
	e.req.Tier = flow.TierReviewed
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev"}
	_, err := e.resolve(t)
	if err == nil || !strings.Contains(err.Error(), "no workstations") {
		t.Fatalf("resolveRequest error = %v, want the reviewer alternatives' no-workstations error", err)
	}
}

// TestWriterClaudeHomeOtherSeat: the writer seat reads the writer key; another
// seat's own claude-home wins over the writer's.
func TestWriterClaudeHomeOtherSeat(t *testing.T) {
	e := newSpecResolveEnv(t)
	p := config.Project{}
	if err := e.l.SetSetting(lanekeys.WriterClaudeHomeKey(p), "/writer"); err != nil {
		t.Fatal(err)
	}
	if err := e.l.SetSetting("seat.doc-writer.claude-home", "/doc"); err != nil {
		t.Fatal(err)
	}
	got, err := writerClaudeHome(e.l, p, "code-writer")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/writer" {
		t.Fatalf("writer home = %q, want /writer", got)
	}
	got, err = writerClaudeHome(e.l, p, "doc-writer")
	if err != nil {
		t.Fatal(err)
	}
	if got != "/doc" {
		t.Fatalf("doc-writer home = %q, want its own /doc", got)
	}
}

// TestFillLaneEffortOrder: a set effort is kept; an empty one takes the picked
// lane's effort, then the actor's, then the seat lane's.
func TestFillLaneEffortOrder(t *testing.T) {
	cases := []struct {
		name        string
		lane        flow.Lane
		actorEffort string
		seatEffort  string
		want        string
	}{
		{"flag effort kept", flow.Lane{Harness: "pi", Model: "m1", Effort: "flag"}, "actor", "seat", "flag"},
		{"actor effort", flow.Lane{Harness: "pi", Model: "m1"}, "actor", "seat", "actor"},
		{"seat effort", flow.Lane{Harness: "pi", Model: "m1"}, "", "seat", "seat"},
		{"picked lane effort", flow.Lane{Model: "m1"}, "actor", "seat", "actor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newSpecResolveEnv(t)
			e.p.Actors = []config.Actor{{Name: "A", Model: "am", Effort: c.actorEffort, Workstations: []string{"pi"}}}
			e.p.Seats = map[string]config.SeatOverride{"code-writer": {Actor: "A", Effort: c.seatEffort}}
			got, _, err := e.a.fillLaneWithActor(context.Background(), e.l, e.p, c.lane, "code-writer", "", nil, nil)
			if err != nil {
				t.Fatalf("fillLaneWithActor: %v", err)
			}
			if got.Effort != c.want {
				t.Fatalf("effort = %q, want %q", got.Effort, c.want)
			}
		})
	}
}
