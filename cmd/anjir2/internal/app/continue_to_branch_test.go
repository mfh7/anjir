package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// heldReadySetup leaves task T-1 ready from a run --hold in a real worktree
// with two own commits on its kept branch.
func heldReadySetup(t *testing.T) (repo, id, worktree, branch, tip string, l *ledger.Ledger) {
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

	branch = "t/1-held-task"
	worktree = filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", branch, worktree, "main")
	for _, n := range []string{"one", "two"} {
		path := filepath.Join(worktree, "change-"+n+".txt")
		if err := os.WriteFile(path, []byte(n+" work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		git(t, worktree, "add", ".")
		git(t, worktree, "commit", "-m", "worker: "+n)
	}
	tip = git(t, worktree, "rev-parse", "HEAD")

	l = openLedger(t, repo)
	id, err := l.NewTask("Held task", "one-shot", branch)
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(flow.Request{Title: "Held task", Prompt: "two commits", Harness: "pi", Model: "test/model", Hold: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	checkpoint := fmt.Sprintf(`{"stage":"tested","sha":%q,"harness":"pi","model":"test/model","fix_used":false}`, tip)
	if err := l.AddEvent(id, "checkpoint", checkpoint); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}
	if err := l.AddEvent(id, "merge", "ready: held "+tip+", continue lands it as a squash commit"); err != nil {
		t.Fatalf("AddEvent merge: %v", err)
	}
	if err := l.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return repo, id, worktree, branch, tip, l
}

// TestContinueToBranchLandsOwnCommits: continue --to-branch on a held ready
// task records the task's own commits onto the new branch, keeps main where it
// is, and ends the task done with its worktree gone. A plain continue of the
// same shape would squash onto the base; this one never touches it.
func TestContinueToBranchLandsOwnCommits(t *testing.T) {
	repo, id, worktree, _, tip, l := heldReadySetup(t)
	mainBefore := git(t, repo, "rev-parse", "main")

	var out bytes.Buffer
	a := app.New(app.Opts{Herdr: &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: false}, HerdrBin: noRealHerdr, ToBranch: "feature/carried"})
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v\n%s", err, out.String())
	}
	if want := "continue T-1: landed held task to branch feature/carried"; !strings.Contains(out.String(), want) {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
	if got := git(t, repo, "rev-parse", "feature/carried"); got != tip {
		t.Fatalf("branch tip = %s, want the verified %s", got, tip)
	}
	logs := git(t, repo, "log", "--format=%s", "main..feature/carried")
	if want := "worker: two\nworker: one"; logs != want {
		t.Fatalf("branch commits = %q, want the task's own commits %q", logs, want)
	}
	if got := git(t, repo, "rev-parse", "main"); got != mainBefore {
		t.Fatalf("main moved to %s, want it untouched at %s", got, mainBefore)
	}
	task, err := l.Task(id)
	if err != nil || task.Status != "done" {
		t.Fatalf("task = %+v, %v, want done", task, err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("worktree %s still exists, want removed: %v", worktree, err)
	}
	if _, err := l.Task(id); err != nil {
		t.Fatal(err)
	}
	if cmdExists(t, repo, "show-ref", "--verify", "--quiet", "refs/heads/t/1-held-task") {
		t.Fatal("task branch still exists, want it deleted")
	}
	if !cmdExists(t, repo, "show-ref", "--verify", "--quiet", "refs/heads/feature/carried") {
		t.Fatal("feature branch gone, want it kept")
	}
	for _, ev := range mustEventLines(t, l, id, "merge") {
		if strings.HasPrefix(ev, "landed ") {
			want := fmt.Sprintf("landed t/1-held-task onto branch feature/carried as %s; verified %s", tip, tip)
			if ev != want {
				t.Fatalf("landed line = %q, want %q", ev, want)
			}
		}
	}
}

// TestContinueToBranchPlainStillSquashes: without the flag the held task keeps
// landing as a squash commit on the base, as before.
func TestContinueToBranchPlainStillSquashes(t *testing.T) {
	repo, id, _, _, _, _ := heldReadySetup(t)
	var out bytes.Buffer
	a := app.New(app.Opts{Herdr: &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: false}, HerdrBin: noRealHerdr})
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v\n%s", err, out.String())
	}
	if want := "continue T-1: landed held task onto main"; !strings.Contains(out.String(), want) {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
	if got := git(t, repo, "log", "-1", "--format=%s", "main"); got != "Held task (T-1)" {
		t.Fatalf("main head = %q, want the squash commit", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2")); err != nil {
		t.Fatal(err)
	}
}

// cmdExists reports whether the git command exits zero.
func cmdExists(t *testing.T, dir string, args ...string) bool {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd.Run() == nil
}

func mustEventLines(t *testing.T, l *ledger.Ledger, id, kind string) []string {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var out []string
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e.Line)
		}
	}
	return out
}

// TestContinueOntoBranchSerial: two tickets share one branch: the second lands
// onto the existing feature/x as exactly one merge commit on top (its two
// parents are the branch tip and the task tip), the earlier commit keeps its
// sha, the held task's worktree and branch ref are cleaned up, and main stays
// untouched (GitHub #62).
func TestContinueOntoBranchSerial(t *testing.T) {
	repo, id, worktree, branch, tip, l := heldReadySetup(t)
	mainBefore := git(t, repo, "rev-parse", "main")
	wt := filepath.Join(t.TempDir(), "prior-x")
	git(t, repo, "worktree", "add", "-b", "feature/x", wt, "main")
	if err := os.WriteFile(filepath.Join(wt, "carried.txt"), []byte("carried work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "carried.txt")
	git(t, wt, "commit", "-m", "carried: one")
	carried := git(t, wt, "rev-parse", "HEAD")
	git(t, repo, "worktree", "remove", "--force", wt)
	var out bytes.Buffer
	a := app.New(app.Opts{Herdr: &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: false}, HerdrBin: noRealHerdr, OntoBranch: "feature/x"})
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v\n%s", err, out.String())
	}
	if want := "continue T-1: landed held task onto branch feature/x"; !strings.Contains(out.String(), want) {
		t.Fatalf("output = %q, want %q", out.String(), want)
	}
	merge := git(t, repo, "rev-parse", "feature/x")
	if merge == carried {
		t.Fatal("feature/x did not move, want the second ticket's commits joined to it")
	}
	if got := git(t, repo, "rev-list", "--parents", "-n", "1", "feature/x"); got != merge+" "+carried+" "+tip {
		t.Fatalf("feature/x tip = %q, want exactly one merge commit whose two parents are the carried %s and the task tip %s", got, carried, tip)
	}
	if got := git(t, repo, "rev-list", "--merges", carried+".."+merge); got != merge {
		t.Fatalf("merge commits carried..tip = %q, want exactly the one merge %s", got, merge)
	}
	if got := git(t, repo, "rev-parse", "main"); got != mainBefore {
		t.Fatalf("main moved to %s, want it untouched at %s", got, mainBefore)
	}
	if task, err := l.Task(id); err != nil || task.Status != "done" {
		t.Fatalf("task = %+v, %v, want done", task, err)
	}
	if _, err := os.Stat(worktree); !os.IsNotExist(err) {
		t.Fatalf("held worktree %s still exists, want removed: %v", worktree, err)
	}
	if cmdExists(t, repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch) {
		t.Fatal("held task branch ref still exists, want deleted")
	}
	want := fmt.Sprintf("landed %s onto branch feature/x as %s; verified %s", branch, merge, tip)
	if got := strings.Join(mustEventLines(t, l, id, "merge"), "\n"); !strings.Contains(got, want) || git(t, repo, "log", "-1", "--format=%s", "feature/x") != "Merge "+branch+" into feature/x" {
		t.Fatalf("events = %q, want %q and the merge subject", got, want)
	}
}
