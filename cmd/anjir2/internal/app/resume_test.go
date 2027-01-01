package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// deadClientPID is a pid no process can own: it is above every platform's
// maximum pid, so the resume's client liveness check reads it as dead without
// starting a process.
const deadClientPID = 1 << 30

// resumeHerdr is the fake herdr a resume test needs: the writer's pane answers
// `pane get` as alive with its agent when alive is set, and every call is
// logged so a test can prove a resume launched nothing.
type resumeHerdr struct {
	*fakeHerdr
	alive   bool
	calls   []string
	prompts []string
}

func (r *resumeHerdr) Run(ctx context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, strings.Join(args, " "))
	if len(args) >= 2 && args[0] == "pane" && args[1] == "get" {
		if !r.alive {
			return "", errors.New("herdr: pane_not_found")
		}
		return `{"result":{"pane":{"pane_id":"pane-1","cwd":` + testenv.Quote(r.fakeHerdr.repo) + `,"agent_status":"idle","agent":"pi"}}}`, nil
	}
	if len(args) >= 4 && args[0] == "agent" && args[1] == "prompt" {
		r.prompts = append(r.prompts, args[3])
	}
	return r.fakeHerdr.Run(ctx, args...)
}

// launched returns the calls that would start work: a pane split, a tab, or a
// command run in a pane.
func (r *resumeHerdr) launched() []string {
	var out []string
	for _, c := range r.calls {
		for _, prefix := range []string{"pane split", "pane run", "tab create"} {
			if strings.HasPrefix(c, prefix) {
				out = append(out, c)
			}
		}
	}
	return out
}

// resumeSetup leaves task T-1 in the state a dead client leaves it in: the
// status working, the request and the worktree stored, a dead client pid, one
// running writer run on pane-1, and a commit in the worktree that a resume
// lands. It returns the repository, the task id, the worktree, the fake herdr
// and the App wired to it.
func resumeSetup(t *testing.T) (repo, id, worktree string, fake *resumeHerdr, a *app.App) {
	t.Helper()
	return resumeSetupTier(t, flow.TierOneShot)
}

// resumeSetupTier is resumeSetup for a task of the given tier, stored on the
// task row and in the request.
func resumeSetupTier(t *testing.T, tier string) (repo, id, worktree string, fake *resumeHerdr, a *app.App) {
	t.Helper()
	isolateSessions(t)
	repo = initRepo(t)
	worktrees := filepath.Join(t.TempDir(), "wt")
	writeProject(t, repo, "true", worktrees)
	bootstrap := app.New(app.Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")

	fake = &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a = app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr})

	worktree = filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-resume-me", worktree, "main")
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "marker.txt")
	git(t, worktree, "commit", "-m", "worker: marker")

	l := openLedger(t, repo)
	id, err := l.NewTask("Resume me", tier, "t/1-resume-me")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(flow.Request{Title: "Resume me", Prompt: "add marker", Harness: "pi", Model: "test/model", Tier: tier})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	if err := l.SetClientPID(id, deadClientPID); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if _, err := l.StartRun(id, "code-writer", "pi", "test/model", "pane-1", ""); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return repo, id, worktree, fake, a
}

// reportAfterDispatch files the worker's report once the resume has
// reattached to the writer, so the report cannot answer anything before the
// resume waits for it. The returned channel is closed when the report is
// written, the deadline passes, or the test ends; the caller waits on it after
// Resume returns.
func reportAfterDispatch(t *testing.T, l *ledger.Ledger, repo, id, text string) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	stop := make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		<-done
	})
	go func() {
		defer close(done)
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-stop:
				return
			default:
			}
			events, err := l.Events(id)
			if err == nil {
				for _, e := range events {
					if e.Kind == "dispatch" && strings.Contains(e.Line, "resume: reattached") {
						if err := report.Write(filepath.Join(repo, ".anjir2", "inbox"), id, "", text); err != nil {
							t.Errorf("write report: %v", err)
						}
						return
					}
				}
			}
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
		select {
		case <-stop:
			return
		default:
		}
		t.Errorf("the resume never reattached to the writer")
	}()
	return done
}

// TestReportAfterDispatchEndsWithItsTest: a subtest that starts the report
// helper on a task that is never reattached passes at once, and its cleanup
// closes the returned channel well before the 20-second limit.
func TestReportAfterDispatchEndsWithItsTest(t *testing.T) {
	repo, id, _, _, _ := resumeSetup(t)
	l := openLedger(t, repo)
	var reported <-chan struct{}
	start := time.Now()
	if !t.Run("helper", func(t *testing.T) {
		reported = reportAfterDispatch(t, l, repo, id, "did the thing")
	}) {
		t.Fatal("the subtest failed")
	}
	if elapsed := time.Since(start); elapsed >= 20*time.Second {
		t.Errorf("the subtest took %v, want well under 20s", elapsed)
	}
	select {
	case <-reported:
	default:
		t.Error("the report channel is still open after its test ended")
	}
}

// countEvents returns how many events of kind the task has.
func countEvents(t *testing.T, l *ledger.Ledger, id, kind string) int {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	n := 0
	for _, e := range events {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

// TestResumeLandsAWorkingTaskWithADeadClient: a task left working by a client
// that died, with a live writer pane that then reports, is picked up, lands and
// returns its id. The resume launches nothing: the runner's call log has no
// pane split, tab or run command.
func TestResumeLandsAWorkingTaskWithADeadClient(t *testing.T) {
	repo, id, worktree, fake, a := resumeSetup(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	l := openLedger(t, repo)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")

	got, err := a.Resume(context.Background(), repo, id)
	<-reported
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	if got != id {
		t.Fatalf("Resume id = %q, want %q", got, id)
	}
	if calls := fake.launched(); len(calls) != 0 {
		t.Fatalf("resume launched work: %v", calls)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "done" {
		t.Fatalf("status = %q, want done", task.Status)
	}
	if n := countEvents(t, l, id, "dispatch"); n != 1 {
		t.Errorf("dispatch events = %d, want the one reattach", n)
	}
	if !gitFails(t, repo, "rev-parse", "--verify", "--quiet", "refs/heads/t/1-resume-me") {
		t.Error("task branch still exists after landing")
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Errorf("worktree still present after landing: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "marker.txt")); err != nil || string(data) != "worker work\n" {
		t.Errorf("marker.txt on main: %q, %v", data, err)
	}
	// The landing of this invocation is reported to the manager, as a run's is.
	if len(fake.prompts) != 1 || !strings.HasPrefix(fake.prompts[0], "anjir2: "+id+" done ") {
		t.Errorf("manager prompts = %q, want one done line for %s", fake.prompts, id)
	}
}

// TestResumeRefusesSpecTierTaskWhenKeyOff: a stored spec-tier task is refused
// while spec_tier is off with the same refusal as a continue, and nothing is
// launched or changed.
func TestResumeRefusesSpecTierTaskWhenKeyOff(t *testing.T) {
	repo, id, _, fake, a := resumeSetupTier(t, flow.TierSpec)
	want := "resume refused: task T-1 is on the spec tier, which is off; set spec_tier = true in .anjir2/project.toml to use the spec tier"
	_, err := a.Resume(context.Background(), repo, id)
	if err == nil || err.Error() != want {
		t.Fatalf("Resume error = %v, want %q", err, want)
	}
	if calls := fake.launched(); len(calls) != 0 {
		t.Fatalf("refusal launched work: %v", calls)
	}
	task, err := openLedger(t, repo).Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "working" {
		t.Errorf("status = %q, want working unchanged", task.Status)
	}
}

// TestResumeRefusesALiveClient: a task whose recorded client pid is alive is
// refused, the refusal text starts with "resume refused:", exactly one escalate
// event is recorded, the status is unchanged, and nothing is launched.
func TestResumeRefusesALiveClient(t *testing.T) {
	repo, id, _, fake, a := resumeSetup(t)
	l := openLedger(t, repo)
	if err := l.SetClientPID(id, os.Getpid()); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}

	_, err := a.Resume(context.Background(), repo, id)
	if err == nil || !strings.HasPrefix(err.Error(), "resume refused:") {
		t.Fatalf("Resume error = %v, want a resume refusal", err)
	}
	if calls := fake.launched(); len(calls) != 0 {
		t.Fatalf("refusal launched work: %v", calls)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "working" {
		t.Errorf("status = %q, want working unchanged", task.Status)
	}
	if n := countEvents(t, l, id, "escalate"); n != 1 {
		t.Errorf("escalate events = %d, want exactly one", n)
	}
	if n := countEvents(t, l, id, "dispatch"); n != 0 {
		t.Errorf("dispatch events = %d, want none", n)
	}
}

// TestResumeRefusalDoesNotNotify: a refusal changes no status, so even a task
// that was already done or stopped must not prompt the manager with the result
// of its earlier run (for a stopped task, with this refusal's escalate line).
func TestResumeRefusalDoesNotNotify(t *testing.T) {
	repo, id, _, fake, a := resumeSetup(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	l := openLedger(t, repo)
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := l.SetClientPID(id, os.Getpid()); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}

	if _, err := a.Resume(context.Background(), repo, id); err == nil || !strings.HasPrefix(err.Error(), "resume refused:") {
		t.Fatalf("Resume error = %v, want a resume refusal", err)
	}
	if len(fake.prompts) != 0 {
		t.Errorf("manager prompts = %q, want none for a refusal", fake.prompts)
	}
	if n := countEvents(t, l, id, "escalate"); n != 1 {
		t.Errorf("escalate events = %d, want exactly one", n)
	}
}

// TestResumeReportsAStoppedResume: a resume this invocation took over and then
// stopped (here by the checkout guard, which needs no fix round) reports the
// stop to the manager, as a run's stop is reported.
func TestResumeReportsAStoppedResume(t *testing.T) {
	repo, id, _, fake, a := resumeSetup(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	// A dirty main checkout stops the task after the report, before the gate.
	if err := os.WriteFile(filepath.Join(repo, "dirty.txt"), []byte("user work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := openLedger(t, repo)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")

	if _, err := a.Resume(context.Background(), repo, id); err == nil {
		t.Fatal("Resume succeeded, want the task stopped by the checkout guard")
	}
	<-reported
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "stopped" {
		t.Fatalf("status = %q, want stopped", task.Status)
	}
	if len(fake.prompts) != 1 || !strings.HasPrefix(fake.prompts[0], "anjir2: "+id+" stopped: ") {
		t.Errorf("manager prompts = %q, want one stopped line for %s", fake.prompts, id)
	}
}

// lowDisk reports 2 GiB free on every path but TMPDIR, which has plenty: a
// worktrees dir below any floor of these tests.
func lowDisk(path string) (uint64, error) {
	if path == os.TempDir() {
		return 50 << 30, nil
	}
	return 2 << 30, nil
}

// setFloor writes min_free_disk_gb into the project of repo and commits it, so
// the resume reads the floor like a user's project does.
func setFloor(t *testing.T, repo string, floor int, worktrees string) {
	t.Helper()
	content := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nmin_free_disk_gb = %d\n", worktrees, floor)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "floor")
}

// TestResumeBelowTheFloorIsRefusedAsRunRefuses: with the worktrees dir below the
// floor a resume returns the same error text as a run, and changes nothing: the
// status, the events and the panes stay as they were.
func TestResumeBelowTheFloorIsRefusedAsRunRefuses(t *testing.T) {
	repo, id, worktree, fake, a := resumeSetup(t)
	setFloor(t, repo, 5, filepath.Dir(worktree))
	restore := app.SetFreeBytes(lowDisk)
	t.Cleanup(restore)
	t.Setenv("HERDR_PANE_ID", "")

	_, runErr := a.Run(context.Background(), repo, flow.Request{Title: "Other", Prompt: "other", Harness: "pi"})
	if runErr == nil || !strings.Contains(runErr.Error(), "not enough free disk") {
		t.Fatalf("Run error = %v, want the disk refusal", runErr)
	}
	l := openLedger(t, repo)
	before, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	events := len(mustEvents(t, l, id))

	_, err = a.Resume(context.Background(), repo, id)
	if err == nil || err.Error() != runErr.Error() {
		t.Fatalf("Resume error = %v, want the run's error %v", err, runErr)
	}
	if calls := fake.launched(); len(calls) != 0 {
		t.Fatalf("refused resume launched work: %v", calls)
	}
	after, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if after.Status != before.Status || after.Status != "working" {
		t.Errorf("status = %q, want %q unchanged", after.Status, before.Status)
	}
	if n := len(mustEvents(t, l, id)); n != events {
		t.Errorf("events = %d, want %d unchanged", n, events)
	}
}

// TestResumeWithEnoughSpaceLandsAsBefore: above the floor the resume goes on and
// lands the task, as it does with the guard off.
func TestResumeWithEnoughSpaceLandsAsBefore(t *testing.T) {
	repo, id, worktree, fake, a := resumeSetup(t)
	setFloor(t, repo, 5, filepath.Dir(worktree))
	restore := app.SetFreeBytes(func(string) (uint64, error) { return 50 << 30, nil })
	t.Cleanup(restore)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	l := openLedger(t, repo)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")

	if _, err := a.Resume(context.Background(), repo, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	<-reported
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "done" {
		t.Fatalf("status = %q, want done", task.Status)
	}
	if calls := fake.launched(); len(calls) != 0 {
		t.Fatalf("resume launched work: %v", calls)
	}
}

// TestResumeWithFloorZeroIgnoresLowSpace: with the guard off (floor 0) a resume
// on a full disk goes on as before.
func TestResumeWithFloorZeroIgnoresLowSpace(t *testing.T) {
	repo, id, worktree, _, a := resumeSetup(t)
	// An absent key means the default 5 GiB floor; an explicit 0 turns it off.
	setFloor(t, repo, 0, filepath.Dir(worktree))
	restore := app.SetFreeBytes(lowDisk)
	t.Cleanup(restore)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	l := openLedger(t, repo)
	reported := reportAfterDispatch(t, l, repo, id, "did the thing")

	if _, err := a.Resume(context.Background(), repo, id); err != nil {
		t.Fatalf("Resume with floor 0: %v", err)
	}
	<-reported
	task, err := l.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if task.Status != "done" {
		t.Fatalf("status = %q, want done", task.Status)
	}
}

// mustEvents returns the events of the task, failing the test on an error.
func mustEvents(t *testing.T, l *ledger.Ledger, id string) []ledger.Event {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return events
}
