package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// applySHA is a fork sha of the shape a run writes.
func applySHA(fill string) string { return strings.Repeat(fill, 40) }

// applyGit is the fake git of an apply-mode test: the main checkout and the
// worktree answer separately, the main checkout's dirt can change between calls,
// and Head answers the base and the task branch differently.
type applyGit struct {
	*fakeGit
	repo, wt         string
	baseSHA, headSHA string
	// mainDirty answers the main checkout's dirty paths on its n-th call
	// (1-based); nil means the checkout is clean. mainCalls counts the answers.
	mainDirty func(n int) []string
	mainCalls int
	// committed are the paths of the task's committed diff, wtDirty the paths
	// of its uncommitted work.
	committed, wtDirty []string
}

func (g *applyGit) Head(_, branch string) (string, error) {
	if branch == "main" {
		return g.baseSHA, nil
	}
	return g.headSHA, nil
}

func (g *applyGit) DirtyPaths(dir string) ([]string, error) {
	switch dir {
	case g.repo:
		g.mainCalls++
		if g.mainDirty == nil {
			return nil, nil
		}
		return g.mainDirty(g.mainCalls), nil
	case g.wt:
		return g.wtDirty, nil
	}
	return nil, nil
}

func (g *applyGit) ChangedFiles(dir, _ string) ([]string, error) {
	if dir == g.wt {
		return g.committed, nil
	}
	return nil, nil
}

// applyReq is the request of an apply-mode run test.
func applyReq() Request {
	return Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"}
}

// applyEnv is the setup of an apply-mode run: a main checkout that starts dirty
// with start paths and a fake git that answers for it and for the worktree.
func applyEnv(t *testing.T, start ...string) (env, *applyGit) {
	t.Helper()
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	g := &applyGit{
		fakeGit:   e.git,
		repo:      e.repo,
		wt:        filepath.Join(e.project.WorktreesDir, "T-1"),
		baseSHA:   applySHA("b"),
		headSHA:   applySHA("a"),
		mainDirty: dirtySeq(start),
	}
	e.deps.Git = g
	e.herdr.onRun = e.workerReports("did the thing")
	return e, g
}

// The file keeps the fork sha and the start paths exactly, a path with a space,
// a non-ASCII byte or a newline included.
func TestApplyStartRoundTrip(t *testing.T) {
	dir := t.TempDir()
	fork := applySHA("a")
	paths := []string{"plain.txt", "with space.txt", "catatan-ünïcode.txt", "line\nbreak.txt"}
	if err := writeApplyStart(dir, "T-1", fork, paths); err != nil {
		t.Fatalf("writeApplyStart: %v", err)
	}
	got, err := readApplyStart(dir, "T-1")
	if err != nil {
		t.Fatalf("readApplyStart: %v", err)
	}
	if got.fork != fork {
		t.Fatalf("fork = %q, want %q", got.fork, fork)
	}
	if strings.Join(got.paths, "|") != strings.Join(paths, "|") {
		t.Fatalf("paths = %q, want %q", got.paths, paths)
	}
}

// A start set of no paths is valid: an apply-mode run may start on a clean
// checkout.
func TestApplyStartWithoutPaths(t *testing.T) {
	dir := t.TempDir()
	if err := writeApplyStart(dir, "T-1", applySHA("a"), nil); err != nil {
		t.Fatalf("writeApplyStart: %v", err)
	}
	got, err := readApplyStart(dir, "T-1")
	if err != nil {
		t.Fatalf("readApplyStart: %v", err)
	}
	if len(got.paths) != 0 || got.fork != applySHA("a") {
		t.Fatalf("start = %+v, want the fork and no paths", got)
	}
}

// A sha256 repository writes a 64 character fork.
func TestApplyStartAcceptsASHA256Fork(t *testing.T) {
	dir := t.TempDir()
	fork := strings.Repeat("ab", 32)
	if err := writeApplyStart(dir, "T-1", fork, []string{"a.txt"}); err != nil {
		t.Fatalf("writeApplyStart: %v", err)
	}
	got, err := readApplyStart(dir, "T-1")
	if err != nil || got.fork != fork {
		t.Fatalf("readApplyStart = %+v, %v; want fork %q", got, err, fork)
	}
}

// The reader fails closed: a file it cannot read, or one that is not what the
// writer writes, stops the task instead of leaving it with a start set that
// misses a path.
func TestReadApplyStartFailsClosed(t *testing.T) {
	fork := applySHA("a")
	for _, c := range []struct {
		name    string
		content string
		reason  string
	}{
		{"empty file", "", "it is empty"},
		{"no fork line", fork, "it has no fork line"},
		{"empty fork", "\na.txt\x00", "its fork sha is not 40 or 64 lowercase hex characters"},
		{"short fork", "abc\na.txt\x00", "its fork sha is not 40 or 64 lowercase hex characters"},
		{"uppercase fork", strings.Repeat("A", 40) + "\n", "its fork sha is not 40 or 64 lowercase hex characters"},
		{"fork is not hex", strings.Repeat("g", 40) + "\n", "its fork sha is not 40 or 64 lowercase hex characters"},
		{"empty path field", fork + "\na.txt\x00\x00b.txt\x00", "a path field is empty"},
		{"last path unterminated", fork + "\na.txt", "its last path is not terminated"},
		{"over the cap", fork + "\n" + strings.Repeat("a", applyStartMaxBytes), "it is larger than 4 MiB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			path := applyStartPath(dir, "T-1")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(c.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := readApplyStart(dir, "T-1")
			if err == nil {
				t.Fatalf("readApplyStart accepted %q", c.name)
			}
			want := fmt.Sprintf("apply-start %s is malformed: %s", path, c.reason)
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("err = %q, want it to contain %q", err, want)
			}
		})
	}
}

// A start file that is not there stops the task and names the file.
func TestReadApplyStartNamesAMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := applyStartPath(dir, "T-9")
	_, err := readApplyStart(dir, "T-9")
	if err == nil {
		t.Fatal("readApplyStart of a missing file succeeded")
	}
	for _, want := range []string{path, "cannot be read"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
}

// A main checkout with more dirty paths than the cap keeps stops the run at its
// start, with the line the brief fixes.
func TestWriteApplyStartRefusesAStartSetOverTheCap(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("a", applyStartMaxBytes+1)
	err := writeApplyStart(dir, "T-1", applySHA("a"), []string{big})
	want := fmt.Sprintf("main checkout has more dirty paths than apply mode keeps (over %d MiB); clean or ignore some", applyStartMaxBytes>>20)
	if err == nil || err.Error() != want {
		t.Fatalf("writeApplyStart err = %v, want %q", err, want)
	}
}

// applyHit is the guard's rule: only a path that was clean at start and belongs
// to this task's own change stops it. Nothing in that set is a clean answer,
// except a task with no change of its own and a path the main checkout gained:
// that is a writer working in the wrong checkout.
func TestApplyHitNamesOnlyStolenPaths(t *testing.T) {
	for _, c := range []struct {
		name                          string
		start, main, committed, dirty []string
		want                          []string
	}{
		{"a start-dirty path stays dirty", []string{"keep.txt"}, []string{"keep.txt"}, nil, nil, nil},
		{"a new path the task does not touch", nil, []string{"other.txt"}, []string{"mine.txt"}, nil, nil},
		{"a new path in the committed diff", nil, []string{"stolen.txt"}, []string{"stolen.txt"}, nil, []string{"stolen.txt"}},
		{"a new path only in the worktree", nil, []string{"stolen.txt"}, nil, []string{"stolen.txt"}, []string{"stolen.txt"}},
		{"no own change and a new path", nil, []string{"stray.txt"}, nil, nil, []string{"stray.txt"}},
		{"no own change and only start paths", []string{"keep.txt"}, []string{"keep.txt"}, nil, nil, nil},
		{"a start-dirty path the task also changed", []string{"mine.txt"}, []string{"mine.txt"}, []string{"mine.txt"}, nil, nil},
		{"several stolen paths come sorted", nil, []string{"b.txt", "a.txt"}, []string{"b.txt"}, []string{"a.txt"}, []string{"a.txt", "b.txt"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := &applyGit{fakeGit: &fakeGit{}, repo: "repo", wt: "wt", mainDirty: dirtySeq(c.main), committed: c.committed, wtDirty: c.dirty}
			got, err := (Deps{Git: g}).applyHit("repo", "wt", applyStart{fork: applySHA("a"), paths: c.start})
			if err != nil {
				t.Fatalf("applyHit: %v", err)
			}
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("applyHit = %q, want %q", got, c.want)
			}
		})
	}
}

// A path the task changed in its worktree, or committed, and that is dirty in
// the main checkout without having been dirty at start, stops the run after the
// retries, named as it is on disk.
func TestApplyGuardStopsOnAStolenPath(t *testing.T) {
	for _, c := range []struct {
		name      string
		committed []string
		dirty     []string
		stolen    string
	}{
		{"committed diff", []string{"catatan-ünïcode.txt"}, nil, "catatan-ünïcode.txt"},
		{"worktree change", nil, []string{"stolen.txt"}, "stolen.txt"},
		{"no own change", nil, nil, "stray.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := writeApplyStart(dir, "T-1", applySHA("a"), []string{"keep.txt"}); err != nil {
				t.Fatal(err)
			}
			g := &applyGit{fakeGit: &fakeGit{}, repo: "repo", wt: "wt", mainDirty: dirtySeq([]string{"keep.txt", c.stolen}), committed: c.committed, wtDirty: c.dirty}
			err := (Deps{Git: g, ReportDir: dir, landApply: true}).guardCheckout(context.Background(), "T-1", "repo", "wt")
			var moved checkoutMoved
			if !errors.As(err, &moved) {
				t.Fatalf("guardApply = %v, want a checkoutMoved", err)
			}
			if strings.Join(moved.files, ",") != c.stolen || moved.dir != "wt" {
				t.Fatalf("moved = %+v, want the path and the worktree", moved)
			}
			// A dirty answer is asked about again before it counts.
			if g.mainCalls != checkoutRetries {
				t.Fatalf("main checkout answers = %d, want %d", g.mainCalls, checkoutRetries)
			}
		})
	}
}

// A guard that finds nothing of the task's own in the main checkout lets the run
// go on, and reads the start state once.
func TestApplyGuardPassesOnStartPathsAndForeignPaths(t *testing.T) {
	dir := t.TempDir()
	if err := writeApplyStart(dir, "T-1", applySHA("a"), []string{"keep.txt"}); err != nil {
		t.Fatal(err)
	}
	g := &applyGit{fakeGit: &fakeGit{}, repo: "repo", wt: "wt", mainDirty: dirtySeq([]string{"keep.txt", "other.txt"}), committed: []string{"mine.txt"}}
	if err := (Deps{Git: g, ReportDir: dir, landApply: true}).guardCheckout(context.Background(), "T-1", "repo", "wt"); err != nil {
		t.Fatalf("guardApply = %v, want nil", err)
	}
	if g.mainCalls != 1 {
		t.Fatalf("main checkout answers = %d, want 1", g.mainCalls)
	}
}

// An apply-mode run starts although the main checkout is dirty, and its start
// state holds the task branch's sha and the paths the checkout was dirty with.
// The run ends ready: the work waits for a clean checkout.
func TestApplyRunStartsOnADirtyCheckout(t *testing.T) {
	e, g := applyEnv(t, "keep.txt")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	start, rerr := readApplyStart(e.reportDir, id)
	if rerr != nil {
		t.Fatalf("readApplyStart: %v", rerr)
	}
	if start.fork != g.headSHA {
		t.Fatalf("fork = %q, want the task branch's sha %q", start.fork, g.headSHA)
	}
	if strings.Join(start.paths, ",") != "keep.txt" {
		t.Fatalf("start paths = %q, want [keep.txt]", start.paths)
	}
	wantStatus(t, e.led, id, "ready")
}

// The apply-mode ready stage: a task that passed its last check ends ready
// with one merge event, the pane closed, and the worktree, the branch and the
// scratch folder kept. Nothing is merged, committed or removed.
func TestApplyTaskGoesReady(t *testing.T) {
	e, g := applyEnv(t, "keep.txt")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := "ready: verified " + g.headSHA + ", waits for a clean checkout"
	if lines := eventLines(t, e.led, id, "merge"); len(lines) != 1 || lines[0] != want {
		t.Fatalf("merge events = %q, want exactly %q", lines, want)
	}
	if len(e.git.landed) != 0 || len(e.git.landAdds) != 0 {
		t.Fatalf("landed %v, land worktrees %v; want nothing", e.git.landed, e.git.landAdds)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
	scratchDir := scratch.Dir(e.repo, id)
	if _, err := os.Stat(scratchDir); err != nil {
		t.Fatalf("scratch dir %s is gone, want it kept: %v", scratchDir, err)
	}
	if len(e.herdr.closed) == 0 {
		t.Fatalf("closed panes = %v, want the writer's pane closed", e.herdr.closed)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "ready" {
		t.Fatalf("status = %q, want ready", task.Status)
	}
	if task.FinishedAt.Valid {
		t.Error("finished_at set for a ready task; want it unset")
	}
}

// Without its start state the guard cannot tell the task's paths from the user's,
// so it stops the task and names the file.
func TestApplyGuardStopsWithoutAStartState(t *testing.T) {
	e, _ := applyEnv(t, "keep.txt")
	worker := e.workerReports("did the thing")
	e.herdr.onRun = func(dir string, argv []string) {
		m := reportID.FindStringSubmatch(argv[len(argv)-1])
		worker(dir, argv)
		if m != nil {
			if err := os.Remove(applyStartPath(e.reportDir, m[1])); err != nil {
				t.Errorf("remove the start state: %v", err)
			}
		}
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil {
		t.Fatal("Run succeeded, want the guard stop")
	}
	for _, want := range []string{"apply-start " + applyStartPath(e.reportDir, id), "cannot be read"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
}

// A squash-mode project keeps the refusal it had: an apply flag that is never
// set changes nothing.
func TestSquashModeStillRefusesADirtyRepo(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandSquash
	e.git.clean = false
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil || !strings.Contains(err.Error(), "is not clean; commit or stash before dispatching") {
		t.Fatalf("Run = %q, want the squash-mode refusal", err)
	}
	wantStatus(t, e.led, id, "stopped")
}

// seedTestedApplyTask leaves an apply-mode task stopped outside after its gate,
// so a continue goes straight to the land stage without passing the guard.
func seedTestedApplyTask(t *testing.T, e env) string {
	t.Helper()
	id, _ := seedStopped(t, e, applyReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	return id
}

// A continue that reaches the land stage still needs the start state: the guard
// is not the only reader that keeps apply mode honest, so a lost file stops the
// task and names it.
func TestApplyContinueNeedsTheStartState(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedTestedApplyTask(t, e)

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil {
		t.Fatal("Continue succeeded, want the missing start state stop")
	}
	for _, want := range []string{"apply-start " + applyStartPath(e.reportDir, id), "cannot be read"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "land mode apply") {
		t.Fatalf("err = %q, stops with the apply-stage line instead of naming the file", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing", e.git.landed)
	}
}

// With its start state in place the same continue goes ready, as a run does,
// and lands nothing.
func TestApplyContinueGoesReady(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedTestedApplyTask(t, e)
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), []string{"keep.txt"}); err != nil {
		t.Fatal(err)
	}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	if lines := eventLines(t, e.led, id, "merge"); len(lines) != 1 || !strings.HasPrefix(lines[0], "ready: verified ") {
		t.Fatalf("merge events = %q, want one ready line", lines)
	}
	if len(e.git.landed) != 0 || len(e.git.landAdds) != 0 {
		t.Fatalf("landed %v, land worktrees %v; want nothing", e.git.landed, e.git.landAdds)
	}
}
