package flow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

// resumeDir is the worktree of the task a resume test picks up: the path the
// ledger stored when Run started it.
func resumeDir(e env) string {
	return filepath.Join(e.project.WorktreesDir, "T-1")
}

// deadClient makes every client pid read as dead, so a resume may take over.
func deadClient(e *env) {
	e.deps.ClientAlive = func(int) bool { return false }
}

// liveClient makes the recorded client pid read as alive, which refuses.
func liveClient(e *env) {
	e.deps.ClientAlive = func(int) bool { return true }
}

// seedResume leaves a task in the state a dead client leaves it in: the
// writer's pane still holds its agent, its run is still running, its report is
// not filed, the request and the worktree are stored, and the status is the
// given one.
func seedResume(t *testing.T, e env, status string) string {
	t.Helper()
	return seedResumePID(t, e, status, true)
}

// seedResumePID is seedResume with or without the recorded client pid, so a
// test can build the state of a task that never recorded one.
func seedResumePID(t *testing.T, e env, status string, withPID bool) string {
	t.Helper()
	return seedResumePane(t, e, status, "pane-1", withPID)
}

// seedResumePane is seedResumePID with the writer's pane named by the test, so
// a refusal reason can be longer than the ledger keeps.
func seedResumePane(t *testing.T, e env, status, pane string, withPID bool) string {
	t.Helper()
	id, err := e.led.NewTask("Resume me", TierOneShot, "t/1-resume-me")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, resumeRequest()), resumeDir(e)); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if err := os.MkdirAll(resumeDir(e), 0o755); err != nil {
		t.Fatalf("create the worktree the dead client left: %v", err)
	}
	if withPID {
		if err := e.led.SetClientPID(id, 100); err != nil {
			t.Fatalf("SetClientPID: %v", err)
		}
	}
	if _, err := e.led.StartRun(id, seatWriter, "fake", "model-a", pane, "Sule"); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.SetStatus(id, status); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// reportLater files a worker report once the resume has reattached to the
// writer, so the report cannot answer anything before the wait begins. The
// returned channel is closed when the report is written or the deadline is
// reached; the caller waits on it after Resume returns.
func reportLater(t *testing.T, e env, id, text string) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			for _, line := range eventLines(t, e.led, id, "dispatch") {
				if strings.Contains(line, "resume: reattached") {
					if err := report.Write(e.reportDir, id, "", text); err != nil {
						t.Errorf("write report: %v", err)
					}
					return
				}
			}
			time.Sleep(time.Millisecond)
		}
		t.Errorf("the resume never reattached to the writer")
	}()
	return done
}

// mustJSON encodes a request for the ledger.
func mustJSON(t *testing.T, r Request) string {
	t.Helper()
	encoded, err := encodeRequest(r)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	return encoded
}

// runningWriterRun returns the single running run of a task.
func runningWriterRun(t *testing.T, l *ledger.Ledger, id string) ledger.Run {
	t.Helper()
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	var found []ledger.Run
	for _, r := range runs {
		if r.Status == "running" {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("running runs = %d, want 1: %+v", len(found), runs)
	}
	return found[0]
}

// TestResumeWriterLandsAdoptingTheRun: a task whose client died while the
// writer's pane lived is picked up, waits for the report the writer files, and
// lands. Nothing is launched: no pane, no command, no worktree. Exactly one
// writer run exists and it is the adopted one, same id, still running until
// its report is consumed; one report event is recorded.
func TestResumeWriterLandsAdoptingTheRun(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	id := seedResume(t, e, "working")
	before := runningWriterRun(t, e.led, id)

	e.deps.PID = func() int { return 777 }
	// The writer was launched by the dead client; it files its report after the
	// resume has reattached and is waiting for it.
	e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
		if dir != resumeDir(e) {
			t.Errorf("tests ran in %q, want the stored worktree %q", dir, resumeDir(e))
		}
		return "", nil
	}
	reported := reportLater(t, e, id, "did the thing")

	got, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
	<-reported
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if got != id {
		t.Fatalf("Resume id = %q, want %q", got, id)
	}

	if e.herdr.panes != 0 || e.herdr.runs != 0 {
		t.Fatalf("panes %d, runs %d; a resume must launch nothing", e.herdr.panes, e.herdr.runs)
	}
	if len(e.git.worktrees) != 0 {
		t.Fatalf("worktrees = %v, want none added", e.git.worktrees)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want the one adopted run", len(runs))
	}
	run := runs[0]
	if run.ID != before.ID || run.Harness != before.Harness || run.Model != before.Model || run.StartedAt != before.StartedAt {
		t.Fatalf("run not adopted: %+v, want id %d harness %q model %q started %q", run, before.ID, before.Harness, before.Model, before.StartedAt)
	}
	if run.Actor.String != before.Actor.String {
		t.Fatalf("run actor = %q, want %q", run.Actor.String, before.Actor.String)
	}
	if run.Status != "done" {
		t.Fatalf("run status = %q, want done once its report was consumed", run.Status)
	}
	wantStatus(t, e.led, id, "done")
	if n := len(eventLines(t, e.led, id, "report")); n != 1 {
		t.Fatalf("report events = %d, want 1", n)
	}
	wantEvents(t, e.led, id, "dispatch", "report", "test", "merge")
	dispatches := eventLines(t, e.led, id, "dispatch")
	if !strings.Contains(dispatches[0], "resume: reattached to the writer on pane pane-1") {
		t.Fatalf("dispatch = %v, want the reattach line", dispatches)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != resumeDir(e) {
		t.Fatalf("removed = %v, want the stored worktree", e.git.removed)
	}
}

// TestResumeReplacesTheClientPID: the pid of the resuming client replaces the
// dead one, so the next resume can tell the two apart.
func TestResumeReplacesTheClientPID(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	id := seedResume(t, e, "working")
	e.deps.PID = func() int { return 4242 }
	reported := reportLater(t, e, id, "did the thing")

	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	pid, ok, err := e.led.ClientPID(id)
	if err != nil || !ok || pid != 4242 {
		t.Fatalf("ClientPID = %d, %v, %v; want 4242", pid, ok, err)
	}
}

// TestResumeReviewedGoesThroughReviewAndLand: a reviewed-tier task resumed in
// the writer stage then runs the review, the verdict and the land, as Run does.
func TestResumeReviewedGoesThroughReviewAndLand(t *testing.T) {
	e := resumeEnv(t)
	withOther(&e)
	deadClient(&e)
	id, err := e.led.NewTask("Resume me", TierReviewed, "t/1-resume-me")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	req := reviewedReq()
	if err := os.MkdirAll(resumeDir(e), 0o755); err != nil {
		t.Fatalf("create the worktree the dead client left: %v", err)
	}
	if err := e.led.SetTaskRequest(id, mustJSON(t, req), resumeDir(e)); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if err := e.led.SetClientPID(id, 100); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if _, err := e.led.StartRun(id, seatWriter, req.Harness, req.Model, "pane-1", ""); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	// The reviewer is launched by the resume and answers with a verdict.
	e.herdr.onRun = func(_ string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			_ = report.Write(e.reportDir, id, "reviewer", okVerdict)
			return
		}
		t.Errorf("a resume must not launch the writer: %v", argv)
	}
	reported := reportLater(t, e, id, "did the thing")

	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	wantStatus(t, e.led, id, "done")
	wantEvents(t, e.led, id, "dispatch", "report", "test", "dispatch", "verdict", "merge")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want the adopted writer run and the reviewer run", len(runs))
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// refusalCase is one state a resume must refuse, and how a test builds it.
type refusalCase struct {
	name string
	// build leaves the ledger, the fakes and the deps in the refused state and
	// returns the task id to resume (empty means an id that does not exist).
	build func(t *testing.T, e *env) string
	// want is a substring of the reason.
	want string
}

// TestResumeRefuses is one row per refused state: each returns the refusal
// error, writes exactly one escalate event, changes no status, and launches
// nothing: no pane, no command, no worktree.
func TestResumeRefuses(t *testing.T) {
	cases := []refusalCase{
		{
			name:  "live client",
			build: func(t *testing.T, e *env) string { liveClient(e); return seedResume(t, *e, "working") },
			want:  "client still running (pid 100)",
		},
		{
			name: "unknown pid",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				return seedResumePID(t, *e, "working", false)
			},
			want: "client pid unknown",
		},
		{
			name: "reviewer stage",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				id := seedResume(t, *e, "review")
				if _, err := e.led.StartRun(id, seatReviewer, "other", "rev", "pane-2", ""); err != nil {
					t.Fatalf("StartRun: %v", err)
				}
				// Only the reviewer's run is still running; the writer's is done.
				runs, _ := e.led.Runs(id)
				if err := e.led.EndRun(runs[0].ID, "done", ""); err != nil {
					t.Fatalf("EndRun: %v", err)
				}
				return id
			},
			want: "reviewer",
		},
		{
			name: "pane gone",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				e.herdr.paneGone = true
				return seedResume(t, *e, "working")
			},
			want: "no longer exists",
		},
		{
			name: "report already filed",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				id := seedResume(t, *e, "working")
				_ = report.Write(e.reportDir, id, "", "already reported")
				return id
			},
			want: "report already filed",
		},
		{
			name: "two running runs",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				id := seedResume(t, *e, "working")
				if _, err := e.led.StartRun(id, seatReviewer, "other", "rev", "pane-2", ""); err != nil {
					t.Fatalf("StartRun: %v", err)
				}
				return id
			},
			want: "running runs",
		},
		{
			name:  "status done",
			build: func(t *testing.T, e *env) string { deadClient(e); return seedResume(t, *e, "done") },
			want:  "is not working or review",
		},
		{
			name:  "status stopped",
			build: func(t *testing.T, e *env) string { deadClient(e); return seedResume(t, *e, "stopped") },
			want:  "is not working or review",
		},
		{
			name:  "status closed",
			build: func(t *testing.T, e *env) string { deadClient(e); return seedResume(t, *e, "closed") },
			want:  "is not working or review",
		},
		{
			name:  "unknown task id",
			build: func(t *testing.T, e *env) string { deadClient(e); return "T-404" },
			want:  "cannot be read",
		},
		{
			name: "task without a stored request",
			build: func(t *testing.T, e *env) string {
				deadClient(e)
				id, err := e.led.NewTask("bare", TierOneShot, "t/1-bare")
				if err != nil {
					t.Fatalf("NewTask: %v", err)
				}
				if err := e.led.SetStatus(id, "working"); err != nil {
					t.Fatalf("SetStatus: %v", err)
				}
				return id
			},
			want: "no stored request",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := resumeEnv(t)
			id := c.build(t, &e)
			var statusBefore string
			if task, err := e.led.Task(id); err == nil {
				statusBefore = task.Status
			}
			_, worktreeBefore := os.Stat(resumeDir(e))

			got, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
			if err == nil {
				t.Fatalf("Resume = %q, nil; want a refusal", got)
			}
			if !strings.HasPrefix(err.Error(), resumeRefused) {
				t.Fatalf("error = %q, want the %q prefix", err, resumeRefused)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %q, want it to name %q", err, c.want)
			}

			escalates := eventLines(t, e.led, id, "escalate")
			if len(escalates) != 1 {
				t.Fatalf("escalate events = %v, want exactly one", escalates)
			}
			if !strings.HasPrefix(escalates[0], resumeRefused) {
				t.Fatalf("escalate line = %q, want the refusal prefix", escalates[0])
			}
			if id != "T-404" {
				wantStatus(t, e.led, id, statusBefore)
			}
			if e.herdr.panes != 0 || e.herdr.runs != 0 || len(e.herdr.prompts) != 0 || len(e.herdr.closed) != 0 {
				t.Fatalf("a refusal touched the panes: %+v", e.herdr)
			}
			if len(e.git.worktrees) != 0 || len(e.git.removed) != 0 || e.git.commits != 0 || len(e.git.landed) != 0 {
				t.Fatalf("a refusal touched the worktree: %+v", e.git)
			}
			if _, err := os.Stat(resumeDir(e)); worktreeBefore == nil && err != nil {
				t.Fatalf("a refusal removed the worktree: %v", err)
			}
		})
	}
}

// TestResumeSecondRefusalWritesOneRow: the same refusal of the same episode
// writes no second escalate row; a different reason does.
func TestResumeSecondRefusalWritesOneRow(t *testing.T) {
	e := resumeEnv(t)
	liveClient(&e)
	id := seedResume(t, e, "working")

	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
		t.Fatal("first Resume: want a refusal")
	}
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
		t.Fatal("second Resume: want a refusal")
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 {
		t.Fatalf("escalate events = %v, want one for the episode", got)
	}

	// A different reason is a different episode and is recorded.
	liveClient(&e)
	e.deps.ClientAlive = func(int) bool { return false }
	e.herdr.paneGone = true
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
		t.Fatal("third Resume: want a refusal")
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 2 {
		t.Fatalf("escalate events = %v, want two episodes", got)
	}
}

// TestResumeRefusesEmptyID: an empty id never reaches the ledger.
func TestResumeRefusesEmptyID(t *testing.T) {
	e := resumeEnv(t)
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, ""); err == nil {
		t.Fatal("Resume: want a refusal")
	}
	if e.herdr.panes != 0 || len(e.git.worktrees) != 0 {
		t.Fatal("an empty id must touch nothing")
	}
}

// TestProcessAlive: a pid this process knows is alive, a pid that no process
// has is not, and a pid that is not positive is not alive. The default source
// is only ever asked about pids, never about a process it starts.
func TestProcessAlive(t *testing.T) {
	alive := Deps{}.clientAlive()
	if !alive(os.Getpid()) {
		t.Fatal("clientAlive()(own pid) = false")
	}
	if alive(0) || alive(-1) {
		t.Fatal("clientAlive() of a non-positive pid = true")
	}
	if alive(1 << 30) {
		t.Fatal("clientAlive()(1<<30) = true; want no such process")
	}
}

// TestResumeRaceClaimsOwnershipOnce is the ownership regression: two Resume
// calls plan from the same dead client pid (the barrier in ClientAlive holds
// both until each has decided), and only one may take the task. The loser is
// refused either as "another client took the task" (the lost claim, which
// writes no event) or as "report already filed" when the report arrives
// before it reads the reports (which records one refusal escalate event).
// Either way there is one reattach dispatch, one run and one land.
func TestResumeRaceClaimsOwnershipOnce(t *testing.T) {
	e := resumeEnv(t)
	id := seedResume(t, e, "working")

	var arrived sync.WaitGroup
	arrived.Add(2)
	alive := func(int) bool {
		arrived.Done()
		arrived.Wait() // both goroutines have passed the plan's client check
		return false
	}
	mkDeps := func(pid int) (Deps, *fakeHerdr, *fakeGit) {
		h := &fakeHerdr{}
		g := &fakeGit{clean: true, stat: fakeStat}
		d := e.deps
		d.Herdr, d.Git = h, g
		d.ClientAlive = alive
		d.PID = func() int { return pid }
		return d, h, g
	}
	first, firstHerdr, firstGit := mkDeps(1111)
	second, secondHerdr, secondGit := mkDeps(2222)

	reported := reportLater(t, e, id, "did the thing")

	type result struct {
		err error
	}
	results := make(chan result, 2)
	go func() {
		_, err := Resume(context.Background(), first, e.repo, e.project, id)
		results <- result{err: err}
	}()
	go func() {
		_, err := Resume(context.Background(), second, e.repo, e.project, id)
		results <- result{err: err}
	}()
	var errs []error
	for range 2 {
		select {
		case r := <-results:
			errs = append(errs, r.err)
		case <-time.After(10 * time.Second):
			t.Fatal("a Resume did not return")
		}
	}
	<-reported

	var winner, claimRefusals, reportRefusals int
	for _, err := range errs {
		switch {
		case err == nil:
			winner++
		case strings.Contains(err.Error(), "another client took the task"):
			claimRefusals++
		case strings.Contains(err.Error(), "report already filed"):
			reportRefusals++
		default:
			t.Fatalf("loser error = %v, want the claim refusal or the report refusal", err)
		}
	}
	if winner != 1 {
		t.Fatalf("successful resumes = %d, want exactly one (errors %v)", winner, errs)
	}
	if claimRefusals+reportRefusals != 1 {
		t.Fatalf("loser refusals = %d claim, %d report; want exactly one (errors %v)", claimRefusals, reportRefusals, errs)
	}

	dispatches := 0
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if strings.Contains(line, "resume: reattached") {
			dispatches++
		}
	}
	if dispatches != 1 {
		t.Fatalf("reattach dispatches = %d, want 1", dispatches)
	}
	escalates := eventLines(t, e.led, id, "escalate")
	if claimRefusals == 1 {
		if len(escalates) != 0 {
			t.Fatalf("escalate events = %v, want none: the loser writes nothing", escalates)
		}
	} else {
		if len(escalates) != 1 {
			t.Fatalf("escalate events = %v, want exactly one refusal row", escalates)
		}
		if !refusalDiagnostic(escalates[0]) {
			t.Fatalf("escalate line = %q, want a refusal diagnostic", escalates[0])
		}
		if !strings.HasPrefix(escalates[0], resumeRefused) || !strings.Contains(escalates[0], "report already filed") {
			t.Fatalf("escalate line = %q, want the report-first refusal", escalates[0])
		}
	}
	lands := len(firstGit.landed) + len(secondGit.landed)
	if lands != 1 {
		t.Fatalf("lands = %d, want 1", lands)
	}
	if gone := len(firstGit.removed) + len(secondGit.removed); gone != 1 {
		t.Fatalf("removed worktrees = %d, want 1", gone)
	}
	if n := firstHerdr.panes + secondHerdr.panes; n != 0 {
		t.Fatalf("panes opened = %d, want none", n)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) != 1 || runs[0].Status != "done" {
		t.Fatalf("runs = %+v, want the one adopted writer run, done", runs)
	}
	wantStatus(t, e.led, id, "done")
	pid, ok, err := e.led.ClientPID(id)
	if err != nil || !ok || (pid != 1111 && pid != 2222) {
		t.Fatalf("ClientPID = %d, %v, %v; want the winner's pid", pid, ok, err)
	}
}

// TestResumeLongReasonDedupes is the storage-length regression: a refusal
// reason longer than the ledger keeps is cut exactly as the ledger cuts it, so
// a second identical attempt adds no row.
func TestResumeLongReasonDedupes(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	e.herdr.paneGone = true
	pane := strings.Repeat("p", 1200)
	id := seedResumePane(t, e, "working", pane, true)

	firstErr := error(nil)
	_, firstErr = Resume(context.Background(), e.deps, e.repo, e.project, id)
	if firstErr == nil {
		t.Fatal("first Resume: want a refusal")
	}
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
		t.Fatal("second Resume: want a refusal")
	}
	escalates := eventLines(t, e.led, id, "escalate")
	if len(escalates) != 1 {
		t.Fatalf("escalate events = %d, want one, whatever the reason's length", len(escalates))
	}
	if got := len([]rune(escalates[0])); got != maxEventRunes {
		t.Fatalf("stored escalate line has %d runes, want the ledger's %d", got, maxEventRunes)
	}
	if !strings.HasPrefix(escalates[0], resumeRefused) {
		t.Fatalf("escalate line = %q, want the refusal prefix", escalates[0])
	}
	// The returned error keeps the whole reason, not the stored cut.
	if !strings.Contains(firstErr.Error(), strings.Repeat("p", 1200)) {
		t.Fatalf("refusal error lost the reason: %q", firstErr)
	}
}
