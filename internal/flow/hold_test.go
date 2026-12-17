package flow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

func heldReadyLine(sha string) string {
	return "ready: held " + sha + ", continue lands it as a squash commit"
}
func checkHeldReady(t *testing.T, e env, id string, closed int) {
	t.Helper()
	wantStatus(t, e.led, id, "ready")
	if len(e.git.landed) != 0 || len(e.git.landAdds) != 0 || len(e.git.removed) != 0 || len(e.git.landRemoved) != 0 {
		t.Fatalf("landed %v adds %v removed %v landRemoved %v, want none", e.git.landed, e.git.landAdds, e.git.removed, e.git.landRemoved)
	}
	lines := mergeLines(t, e, id)
	if len(lines) != 1 || lines[0] != heldReadyLine("sha-1") || len(e.herdr.closed) != closed {
		t.Fatalf("merge events = %q, closed panes = %v; want one held line and %d closed", lines, e.herdr.closed, closed)
	}
}
func runHoldSquash(t *testing.T, keepPanes bool) (env, string) {
	t.Helper()
	e := newEnv(t)
	e.deps.KeepPanes = keepPanes
	e.herdr.onRun = e.workerReports("did the thing")
	req := applyReq()
	req.Hold = true
	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return e, id
}
func crashedHeld(t *testing.T, mode string) (env, string, string) {
	t.Helper()
	e := newEnv(t)
	e.project.Land.Mode = mode
	deadClient(&e)
	e.herdr.paneGone = true
	e.deps.Herdr = noCloseHerdr{fakeHerdr: e.herdr, t: t}
	req := applyReq()
	req.Hold = true
	id, dir := seedStopped(t, e, req)
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	seedCrashedReadyEvent(t, e, id, heldReadyLine("sha-1"))
	return e, id, dir
}

// TestHoldRunGoesReadyWithoutLanding: a held squash task ends ready and keeps its work.
func TestHoldRunGoesReadyWithoutLanding(t *testing.T) {
	e, id := runHoldSquash(t, false)
	checkHeldReady(t, e, id, 1)
	for _, path := range []string{filepath.Join(e.project.WorktreesDir, id), scratch.Dir(e.repo, id)} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s gone, want kept: %v", path, err)
		}
	}
	if task, err := e.led.Task(id); err != nil || task.Branch == "" {
		t.Fatalf("task = %+v, %v; want a branch kept", task, err)
	}
	encoded, _, ok, err := e.led.TaskRequest(id)
	var stored Request
	if err == nil && ok {
		err = json.Unmarshal([]byte(encoded), &stored)
	}
	if err != nil || !ok || !stored.Hold {
		t.Fatalf("stored request = %+v, err %v, ok %v; want Hold true", stored, err, ok)
	}
	t.Run("keep panes", func(t *testing.T) {
		e, id := runHoldSquash(t, true)
		checkHeldReady(t, e, id, 0)
	})
}

// TestHoldReviewedRunGoesReady: a held reviewed task whose verification passed ends ready with no landing.
func TestHoldReviewedRunGoesReady(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	req := reviewedReq()
	req.Hold = true
	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	checkHeldReady(t, e, id, 2)
}

// TestHoldContinueInterimRefusal: a held ready continue is refused before applyReady, writing nothing.
func TestHoldContinueInterimRefusal(t *testing.T) {
	e, id := runHoldSquash(t, false)
	want := continueRefused + "task " + id + " is held; landing a held task comes with the next anjir2 (H2); close it or wait"
	before := eventRecords(t, e, id)
	refuse := func(t *testing.T, dryRun bool) {
		t.Helper()
		if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, dryRun); err == nil || err.Error() != want {
			t.Fatalf("Continue(dry=%v) = %v, want %q", dryRun, err, want)
		}
		if got := eventRecords(t, e, id); strings.Join(got, "\n") != strings.Join(before, "\n") {
			t.Fatalf("events changed: %q -> %q", before, got)
		}
		checkHeldReady(t, e, id, 1)
	}
	refuse(t, true)
	refuse(t, false)
	t.Run("apply mode", func(t *testing.T) {
		e.project.Land.Mode = config.LandApply
		refuse(t, false)
	})
}

// TestHoldInApplyRefusalText: the one literal pin of the apply-mode refusal.
func TestHoldInApplyRefusalText(t *testing.T) {
	want := "run: --hold works only in squash mode: in apply mode every task already ends ready and continue applies it uncommitted, not as a commit"
	if HoldInApplyRefusal != want {
		t.Fatalf("HoldInApplyRefusal = %q, want %q", HoldInApplyRefusal, want)
	}
}
func wantRunRefused(t *testing.T, mode, mergeSHA, want string) {
	t.Helper()
	e := newEnv(t)
	e.project.Land.Mode = mode
	req := applyReq()
	req.Hold = true
	req.MergeSHA = mergeSHA
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err == nil || err.Error() != want {
		t.Fatalf("Run error = %v, want %q", err, want)
	}
	if tasks, err := e.led.Tasks(); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %v, %v; want none", tasks, err)
	}
}

// TestHoldRunRefusedInApplyMode: the direct flow path refuses a held request in apply mode.
func TestHoldRunRefusedInApplyMode(t *testing.T) {
	wantRunRefused(t, config.LandApply, "", HoldInApplyRefusal)
}

// TestHoldMergeRefusedFlow: a valid direct held merge request is refused and creates no task.
func TestHoldMergeRefusedFlow(t *testing.T) {
	wantRunRefused(t, "", strings.Repeat("a", 40), "flow: --hold and --merge do not go together")
}

// TestHoldCrashBetweenEventAndStatusGoesReady: a held crash after its event goes ready without a second close.
func TestHoldCrashBetweenEventAndStatusGoesReady(t *testing.T) {
	e, id, dir := crashedHeld(t, "")
	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	checkHeldReady(t, e, id, 0)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("worktree gone, want kept: %v", err)
	}
}

// TestHoldCrashSwitchedToApplyStops: the same crash after a switch to apply mode stops the task.
func TestHoldCrashSwitchedToApplyStops(t *testing.T) {
	e, id, _ := crashedHeld(t, config.LandApply)
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	want := "held task " + id + " cannot end in apply mode: set mode = \"squash\" again or close it"
	if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "apply-start") {
		t.Fatalf("Continue = %v, want %q and no apply-start", err, want)
	}
	if task, err := e.led.Task(id); err != nil || task.Status != "stopped" || len(e.git.landed) != 0 {
		t.Fatalf("task = %+v, %v, landed %v; want stopped and no landing", task, err, e.git.landed)
	}
	causes, escalates := eventLines(t, e.led, id, "cause"), eventLines(t, e.led, id, "escalate")
	if len(causes) == 0 || causes[len(causes)-1] != causeOutside || len(escalates) == 0 || !strings.Contains(escalates[len(escalates)-1], want) {
		t.Fatalf("cause %q, escalate %q; want outside and %q", causes, escalates, want)
	}
}

// TestHeldReadyStageUsesSquashGuard: readyStage with held true takes the squash guard and clears landApply.
func TestHeldReadyStageUsesSquashGuard(t *testing.T) {
	e := newEnv(t)
	e.deps.landApply = true
	req := applyReq()
	req.Hold = true
	id, dir := seedStopped(t, e, req)
	ts := &taskState{id: id, repo: e.repo, base: "main", branch: "b", dir: dir, req: req, p: e.project}
	if err := ts.readyStage(context.Background(), e.deps, true); err != nil {
		t.Fatalf("readyStage: %v", err)
	}
	checkHeldReady(t, e, id, 0)
}
