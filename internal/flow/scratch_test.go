package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// tmpdirOf returns the TMPDIR a launch was started with: the launch is the
// shell command "env TMPDIR=<dir> <agent> ...", so argv[1] carries it.
func tmpdirOf(t *testing.T, argv []string) string {
	t.Helper()
	if len(argv) < 2 || argv[0] != "env" || !strings.HasPrefix(argv[1], "TMPDIR=") {
		t.Fatalf("launch does not set TMPDIR: %v", argv)
	}
	return strings.TrimPrefix(argv[1], "TMPDIR=")
}

// recordingScratch wraps a ScratchStore and records, for each removal, whether
// the task already had an escalate row at that moment.
type recordingScratch struct {
	inner     ScratchStore
	led       *ledger.Ledger
	calls     []string
	removeErr error
}

func (r *recordingScratch) Create(repo, id string) (string, error) {
	return r.inner.Create(repo, id)
}

func (r *recordingScratch) Remove(repo, id string) error {
	escalated := false
	if evs, err := r.led.Events(id); err == nil {
		for _, ev := range evs {
			if ev.Kind == "escalate" {
				escalated = true
			}
		}
	}
	r.calls = append(r.calls, fmt.Sprintf("remove %s escalated=%v", id, escalated))
	if r.removeErr != nil {
		return r.removeErr
	}
	return r.inner.Remove(repo, id)
}

// failingScratch fails Create.
type failingScratch struct{}

func (failingScratch) Create(string, string) (string, error) { return "", errors.New("disk full") }
func (failingScratch) Remove(string, string) error           { return nil }

// wantScratchDir is the scratch folder the flow must use for task id of e.
func wantScratchDir(e env, id string) string {
	return scratch.Dir(e.repo, id)
}

// wantRoundDir is the TMPDIR of a review round of task id of e.
func wantRoundDir(e env, id string) string {
	return wantScratchDir(e, id) + ".review"
}

// TestWriterGetsItsScratchFolderAsTMPDIR: the folder exists before the writer
// starts, and the writer's command sets TMPDIR to it.
func TestWriterGetsItsScratchFolderAsTMPDIR(t *testing.T) {
	e := newEnv(t)
	var existedAtLaunch bool
	e.herdr.onRun = func(dir string, argv []string) {
		if _, err := os.Stat(tmpdirOf(t, argv)); err == nil {
			existedAtLaunch = true
		}
		e.workerReports("did it")(dir, argv)
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.argvs) != 1 {
		t.Fatalf("launches = %d, want 1", len(e.herdr.argvs))
	}
	if got, want := tmpdirOf(t, e.herdr.argvs[0]), wantScratchDir(e, id); got != want {
		t.Fatalf("writer TMPDIR = %q, want %q", got, want)
	}
	if !existedAtLaunch {
		t.Fatal("the scratch folder did not exist when the writer started")
	}
	if !strings.Contains(strings.Join(e.herdr.argvs[0], " "), "fake-agent") {
		t.Fatalf("the agent is not started after the env prefix: %v", e.herdr.argvs[0])
	}
}

// TestReviewerGetsItsRoundFolderAsTMPDIR: the reviewer of a reviewed task sets
// TMPDIR to the round's folder beside the task's folder.
func TestReviewerGetsItsRoundFolderAsTMPDIR(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var reviewer []string
	for _, argv := range e.herdr.argvs {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewer = argv
		}
	}
	if reviewer == nil {
		t.Fatal("no reviewer launch was recorded")
	}
	if got, want := tmpdirOf(t, reviewer), wantRoundDir(e, id); got != want {
		t.Fatalf("reviewer TMPDIR = %q, want %q", got, want)
	}
}

// TestReviewRoundFolderGoesWithTheRound: every review round starts in an empty
// folder, and its copy of the project is gone when the round ends, also when the
// task stops; the writer's files stay. The copy of a blocking round is gone
// before the fix starts. With KeepPanes the copy stays. A link at the round
// folder starts no reviewer.
func TestReviewRoundFolderGoesWithTheRound(t *testing.T) {
	const still = "x\nVERDICT: blocking: still wrong"
	for _, c := range []struct {
		name    string
		blocked map[string]bool
		silent  bool // the reviewer never reports
		keep    bool
		link    bool // the writer leaves a link at the round's folder
		rounds  int
		fixes   int
	}{
		{name: "verification blocks", rounds: 2, fixes: 1},
		{name: "blocked lane moves on", blocked: map[string]bool{"alpha": true}, rounds: 3, fixes: 1},
		{name: "reviewer times out", silent: true, rounds: 1},
		{name: "keep panes", keep: true, rounds: 2, fixes: 1},
		{name: "link at the round folder", link: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := blockEnv(t, &blockLanes{blocked: c.blocked, first: blockVerdict, second: still})
			e.deps.KeepPanes = c.keep
			if c.silent {
				e.deps.WorkerTimeout = 20 * time.Millisecond
			}
			again, fixes := e.workerReportsAgain("fixed it"), 0
			e.herdr.onPrompt = func(text string) {
				fixes++
				if _, err := os.Stat(wantRoundDir(e, "T-1")); os.IsNotExist(err) == c.keep {
					t.Errorf("round folder when the fix starts: stat %v, want kept %v", err, c.keep)
				}
				again(text)
			}
			route, rounds, target := e.herdr.onRun, 0, t.TempDir()
			e.herdr.onRun = func(dir string, argv []string) {
				tmp := tmpdirOf(t, argv)
				if !strings.Contains(argv[len(argv)-1], reviewerMarker) {
					if err := os.WriteFile(filepath.Join(tmp, "notes.txt"), []byte("work"), 0o644); err != nil {
						t.Fatal(err)
					}
					// What a killed round left behind, and the writer's own
					// entry of a similar name.
					for _, dir := range []string{filepath.Join(tmp+".review", "old"), filepath.Join(tmp, ".review")} {
						if err := os.MkdirAll(dir, 0o755); err != nil {
							t.Fatal(err)
						}
					}
					if c.link {
						// In place of the killed round's folder.
						if err := os.Rename(tmp+".review", tmp+".aside"); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(target, tmp+".review"); err != nil {
							t.Fatal(err)
						}
					}
					route(dir, argv)
					return
				}
				rounds++
				if left, err := os.ReadDir(tmp); err != nil || (len(left) != 0 && !c.keep) {
					t.Errorf("round %d starts with %v, %v; want an empty folder", rounds, left, err)
				}
				if err := os.MkdirAll(filepath.Join(tmp, "copy"), 0o755); err != nil {
					t.Fatal(err)
				}
				// The place the prompt names for a file worth keeping.
				if err := os.WriteFile(filepath.Join(tmp, "..", "T-1", "kept.log"), nil, 0o644); err != nil {
					t.Fatal(err)
				}
				if !c.silent {
					route(dir, argv)
				}
			}
			id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
			if err == nil {
				t.Fatal("Run: want a stop")
			}
			wantStatus(t, e.led, id, "stopped")
			if rounds != c.rounds || fixes != c.fixes {
				t.Fatalf("review rounds = %d, fixes = %d, want %d and %d (%v)", rounds, fixes, c.rounds, c.fixes, err)
			}
			if _, err := os.Stat(wantRoundDir(e, id)); !c.link && os.IsNotExist(err) == c.keep {
				t.Fatalf("round folder after the stop: stat %v, want kept %v", err, c.keep)
			}
			names := []string{"notes.txt", ".review"}
			if c.rounds > 0 {
				names = append(names, "kept.log")
			}
			for _, name := range names {
				if _, err := os.Stat(filepath.Join(wantScratchDir(e, id), name)); err != nil {
					t.Fatalf("a file of the task's folder is gone: %v", err)
				}
			}
		})
	}
}

// TestReviewedCheckpointNamesTheVerdict: a warning written between the verdict
// and the checkpoint does not take the verdict's place, so a continue can read it.
func TestReviewedCheckpointNamesTheVerdict(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	once := false
	e.deps.Herdr = &noteOnClose{fakeHerdr: e.herdr, once: &once, onClose: func() {
		if err := e.led.AddEvent("T-1", "watchdog", "warning: review scratch dir not removed: busy"); err != nil {
			t.Errorf("add the warning: %v", err)
		}
	}}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	events, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	cp, ok, _ := lastCheckpointOf(events)
	if !ok || cp.Stage != "reviewed" {
		t.Fatalf("last checkpoint = %+v, %v; want reviewed", cp, ok)
	}
	if v, ok := verdictOf(events, cp.ReportID); !ok || !v.ok {
		t.Fatalf("verdict of the checkpoint = %+v, %v; want the reviewer's OK", v, ok)
	}
}

// TestSpecSeatsGetTheParentScratchAsTMPDIR: the spec-writer and the plan-writer
// run under the spec task's folder; each child is a task of its own with its
// own folder.
func TestSpecSeatsGetTheParentScratchAsTMPDIR(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", threeTickets)
	e := s.e
	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.argvs) < 3 {
		t.Fatalf("launches = %d, want the two spec seats and the children", len(e.herdr.argvs))
	}
	for i, argv := range e.herdr.argvs[:2] {
		if got, want := tmpdirOf(t, argv), wantScratchDir(e, id); got != want {
			t.Fatalf("spec seat %d TMPDIR = %q, want the parent folder %q", i, got, want)
		}
	}
	for _, argv := range e.herdr.argvs[2:] {
		got := tmpdirOf(t, argv)
		if got == wantScratchDir(e, id) || filepath.Dir(got) != scratch.Root(e.repo) {
			t.Fatalf("child TMPDIR = %q, want its own folder under %q", got, scratch.Root(e.repo))
		}
	}
}

// TestDoneTaskRemovesItsScratchTree: a finished task leaves no scratch folder,
// even when the agent made read-only directories and files in it (Go module
// caches are read-only).
func TestDoneTaskRemovesItsScratchTree(t *testing.T) {
	e := newEnv(t)
	var scratchDir string
	e.herdr.onRun = func(dir string, argv []string) {
		scratchDir = tmpdirOf(t, argv)
		makeReadOnlyTree(t, scratchDir)
		e.workerReports("did the thing")(dir, argv)
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if _, err := os.Stat(scratchDir); !os.IsNotExist(err) {
		t.Fatalf("scratch folder %s still exists after the task is done (stat: %v)", scratchDir, err)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "merge")
}

// makeReadOnlyTree fills dir with a read-only subtree, as a Go module cache
// does, and restores the modes when the test ends so the temp dir can be
// cleaned up if the flow did not.
func makeReadOnlyTree(t *testing.T, dir string) {
	t.Helper()
	inner := filepath.Join(dir, "gomod", "pkg")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "mod.a"), []byte("x"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})
	if err := os.Chmod(inner, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "gomod"), 0o555); err != nil {
		t.Fatal(err)
	}
}

// TestStoppedTaskKeepsScratch: a stop keeps the scratch folder and the files
// in it, because a continue hands that same folder back to the agents; no
// removal is recorded.
func TestStoppedTaskKeepsScratch(t *testing.T) {
	e := newEnv(t)
	rec := &recordingScratch{inner: scratchFolders{}, led: e.led}
	e.deps.Scratch = rec
	e.deps.WorkerTimeout = 20 * time.Millisecond // the worker never reports
	var scratchDir string
	e.herdr.onRun = func(_ string, argv []string) {
		scratchDir = tmpdirOf(t, argv)
		if err := os.WriteFile(filepath.Join(scratchDir, "notes.txt"), []byte("work"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "stopped") {
		t.Fatalf("Run error = %v, want stopped", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(rec.calls) != 0 {
		t.Fatalf("removals = %v, want none after a stop", rec.calls)
	}
	if _, err := os.Stat(filepath.Join(scratchDir, "notes.txt")); err != nil {
		t.Fatalf("the scratch file is gone after the stop: %v", err)
	}
}

// TestScratchRemovalFailureIsOneWarning: a removal that fails records one
// warning on the task, and the task keeps its state: done stays done.
func TestScratchRemovalFailureIsOneWarning(t *testing.T) {
	e := newEnv(t)
	rec := &recordingScratch{inner: scratchFolders{}, led: e.led, removeErr: errors.New("permission denied")}
	e.deps.Scratch = rec
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v; a removal failure must not fail the task", err)
	}
	wantStatus(t, e.led, id, "done")
	warnings := 0
	for _, line := range eventLines(t, e.led, id, "watchdog") {
		if strings.Contains(line, "scratch dir not removed") {
			warnings++
		}
	}
	if warnings != 1 {
		t.Fatalf("scratch warnings = %d, want exactly one", warnings)
	}
	if len(rec.calls) != 1 {
		t.Fatalf("removals attempted = %d, want 1", len(rec.calls))
	}
}

// TestScratchCreateFailureStopsTheTask: a task that cannot create its scratch
// folder never starts an agent.
func TestScratchCreateFailureStopsTheTask(t *testing.T) {
	e := newEnv(t)
	e.deps.Scratch = failingScratch{}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "create scratch dir") {
		t.Fatalf("Run error = %v, want the scratch failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != 0 {
		t.Fatalf("agents started = %d, want none", e.herdr.runs)
	}
}

// TestStopKeepsScratchWhenTheEscalateCannotBeWritten: a stop whose escalate
// row cannot be written keeps the folder, as every stop does now.
func TestStopKeepsScratchWhenTheEscalateCannotBeWritten(t *testing.T) {
	e := newEnv(t)
	dir, err := scratch.Create(e.repo, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.Close(); err != nil {
		t.Fatal(err)
	}
	_ = e.deps.finalize(context.Background(), e.repo, "T-1", nil, "", "", "stop", "", errors.New("boom"))
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("scratch folder removed without a written escalate: %v", err)
	}
}
