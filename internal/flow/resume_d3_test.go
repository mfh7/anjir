package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// D3: the herdr server stopped or crashed. Every pane process died and herdr
// restored the panes as EMPTY SHELLS with the same cwd and agent status
// `unknown` (the herdr durability measurement of 2026-11-09, D3). The recovery is
// manual (continue the agent in that pane, then `anjir2 resume T-n`); nothing
// is relaunched automatically. These tests prove the two refusal messages, the
// read error, one escalate row per episode, and that a restored pane whose
// agent is continued by hand then resumes and lands.

// seedResumeHarness is seedResume with the writer run's harness chosen by the
// test, so a refusal can be checked for the harness name it names.
func seedResumeHarness(t *testing.T, e env, harness string) string {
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
	if err := e.led.SetClientPID(id, 100); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if _, err := e.led.StartRun(id, seatWriter, harness, "model-a", "pane-1", "Sule"); err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id
}

// realWorktree backs a D3 case with a real git repository: the task's worktree
// is a real worktree of a real repo, so "git status" is a real invariant and
// not a fake counter. It runs before seedResume, which creates the task.
func realWorktree(t *testing.T, e env) {
	t.Helper()
	if err := os.MkdirAll(e.repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, e.repo, "init", "-b", "main")
	git(t, e.repo, "config", "user.name", "Test")
	git(t, e.repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(e.repo, "file.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, e.repo, "add", "file.txt")
	git(t, e.repo, "commit", "-m", "base")
	git(t, e.repo, "worktree", "add", "-b", "t/1-resume-me", resumeDir(e), "main")
}

// gitStatus is the porcelain status of the worktree: the invariant a refusal
// must not change.
func gitStatus(t *testing.T, dir string) string {
	t.Helper()
	return git(t, dir, "status", "--porcelain")
}

// marker writes the uncommitted work a restored pane must not lose and returns
// its path.
func marker(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "marker.txt")
	if err := os.WriteFile(path, []byte("work in progress\n"), 0o644); err != nil {
		t.Fatalf("write the marker file: %v", err)
	}
	return path
}

// wantWorktreeIntact fails if a refusal touched the worktree or the fake git,
// or lost the marker file: no AddWorktree, no CommitAll, no Land, no
// RemoveWorktree, the marker still holds what it held, and the real git status
// of the worktree is exactly what it was.
func wantWorktreeIntact(t *testing.T, e env, markerPath, status string) {
	t.Helper()
	if len(e.git.worktrees) != 0 || len(e.git.removed) != 0 || e.git.commits != 0 || len(e.git.landed) != 0 {
		t.Fatalf("a refusal touched the worktree: %+v", e.git)
	}
	data, err := os.ReadFile(markerPath)
	if err != nil {
		t.Fatalf("a refusal removed the marker file: %v", err)
	}
	if string(data) != "work in progress\n" {
		t.Fatalf("marker file = %q, want it unchanged", data)
	}
	if got := gitStatus(t, resumeDir(e)); got != status {
		t.Fatalf("git status = %q, want it unchanged at %q", got, status)
	}
}

// wantNothingLaunched fails if a refusal opened a pane, ran a command,
// prompted or interrupted an agent, or closed a pane.
func wantNothingLaunched(t *testing.T, e env) {
	t.Helper()
	if e.herdr.panes != 0 || e.herdr.runs != 0 || len(e.herdr.prompts) != 0 ||
		len(e.herdr.interrupts) != 0 || len(e.herdr.closed) != 0 || len(e.herdr.waits) != 0 {
		t.Fatalf("a refusal touched the panes: %+v", e.herdr)
	}
}

// TestResumeRefusesRestoredEmptyPaneThenResumes is the D3 case: the pane exists
// and holds no agent. The resume is refused with the exact two-step recovery
// message (pane, worktree, harness and task are the real values), records
// exactly ONE escalate row (a repeated attempt adds none), leaves the status
// and the worktree untouched, and launches nothing. Once the agent is back in
// that pane (HasAgent true), the SAME task resumes, adopts the writer run and
// lands.
func TestResumeRefusesRestoredEmptyPaneThenResumes(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	realWorktree(t, e)
	id := seedResume(t, e, "working")
	before := runningWriterRun(t, e.led, id)
	markerPath := marker(t, resumeDir(e))
	status := gitStatus(t, resumeDir(e))
	e.herdr.noAgent = true

	want := resumeRefused + "pane pane-1 exists but holds no agent (herdr may restore panes as empty shells after a restart or crash). " +
		"Recover by hand in two steps: 1) in pane pane-1, in the worktree " + resumeDir(e) +
		", make sure the agent is present (already relaunched by the herdr integration, or start it with fake --continue), " +
		"then send the prompt \"continue\" to the agent; 2) then run: anjir2 resume " + id

	for attempt := 1; attempt <= 2; attempt++ {
		_, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
		if err == nil {
			t.Fatalf("attempt %d: Resume accepted a pane with no agent", attempt)
		}
		if err.Error() != want {
			t.Fatalf("attempt %d: error =\n%q\nwant\n%q", attempt, err, want)
		}
		escalates := eventLines(t, e.led, id, "escalate")
		if len(escalates) != 1 {
			t.Fatalf("attempt %d: escalate events = %q, want exactly one for the episode", attempt, escalates)
		}
		if escalates[0] != want {
			t.Fatalf("attempt %d: escalate line =\n%q\nwant the whole refusal\n%q", attempt, escalates[0], want)
		}
		wantStatus(t, e.led, id, "working")
		wantWorktreeIntact(t, e, markerPath, status)
		wantNothingLaunched(t, e)
	}

	// The manual step: the agent is continued in the restored pane.
	e.herdr.noAgent = false
	reported := reportLater(t, e, id, "did the thing")

	got, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
	<-reported
	if err != nil {
		t.Fatalf("Resume after the agent came back: %v", err)
	}
	if got != id {
		t.Fatalf("Resume id = %q, want %q", got, id)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want the one adopted writer run", len(runs))
	}
	if runs[0].ID != before.ID || runs[0].StartedAt != before.StartedAt {
		t.Fatalf("run not adopted: %+v, want id %d started %q", runs[0], before.ID, before.StartedAt)
	}
	if runs[0].Status != "done" {
		t.Fatalf("run status = %q, want done once its report was consumed", runs[0].Status)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 0 || e.herdr.runs != 0 {
		t.Fatalf("the resume launched work: %+v", e.herdr)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	if len(e.git.removed) != 1 || e.git.removed[0] != resumeDir(e) {
		t.Fatalf("removed = %v, want the stored worktree", e.git.removed)
	}
}

// TestResumeRefusesPaneGone is the D3b-ish case herdr can leave behind: the
// pane no longer exists under the stored id. The refusal says no pane is
// guessed and gives the manual close or land, records one escalate row, and
// keeps the worktree.
func TestResumeRefusesPaneGone(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	realWorktree(t, e)
	id := seedResume(t, e, "working")
	markerPath := marker(t, resumeDir(e))
	status := gitStatus(t, resumeDir(e))
	e.herdr.paneGone = true

	want := resumeRefused + "pane pane-1 no longer exists; herdr may have restored it under another id; no pane is guessed. " +
		"Find the restored pane with herdr pane list, continue the agent there (fake --continue in " + resumeDir(e) +
		"); the stored pane id cannot be changed in M3, so stop the task with anjir2 stop " + id + " \"<reason>\", then close it with anjir2 close " + id + " \"<reason>\", " +
		"or land its worktree by hand"

	_, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
	if err == nil {
		t.Fatal("Resume accepted a pane that no longer exists")
	}
	if err.Error() != want {
		t.Fatalf("error =\n%q\nwant\n%q", err, want)
	}
	escalates := eventLines(t, e.led, id, "escalate")
	if len(escalates) != 1 {
		t.Fatalf("escalate events = %q, want exactly one", escalates)
	}
	if escalates[0] != want {
		t.Fatalf("escalate line =\n%q\nwant the whole refusal\n%q", escalates[0], want)
	}
	wantStatus(t, e.led, id, "working")
	wantWorktreeIntact(t, e, markerPath, status)
	wantNothingLaunched(t, e)
}

// TestResumeRefusesUnreadablePaneState: a herdr failure while reading the pane
// is a refusal with the read error in the reason, one escalate row, and no
// launched work: an unknown pane is never guessed.
func TestResumeRefusesUnreadablePaneState(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	realWorktree(t, e)
	id := seedResume(t, e, "working")
	markerPath := marker(t, resumeDir(e))
	status := gitStatus(t, resumeDir(e))
	e.herdr.paneErr = errors.New("herdr: socket closed")

	want := resumeRefused + "cannot read the state of pane pane-1: herdr: socket closed"

	_, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
	if err == nil {
		t.Fatal("Resume accepted an unreadable pane state")
	}
	if err.Error() != want {
		t.Fatalf("error =\n%q\nwant\n%q", err, want)
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 || got[0] != want {
		t.Fatalf("escalate events = %q, want the one whole read-error row", got)
	}
	wantStatus(t, e.led, id, "working")
	wantWorktreeIntact(t, e, markerPath, status)
	wantNothingLaunched(t, e)
}

// TestResumeRefusalMessagesWithoutHarness: a run whose harness the ledger does
// not hold still yields a message the user can follow, naming the harness's
// --continue option instead of a broken "<harness> --continue".
func TestResumeRefusalMessagesWithoutHarness(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(e *env)
		want    string
	}{
		{
			name:    "pane exists without an agent",
			prepare: func(e *env) { e.herdr.noAgent = true },
			want:    "start it with the harness's --continue option), then send the prompt \"continue\" to the agent; 2) then run: anjir2 resume T-1",
		},
		{
			name:    "pane gone",
			prepare: func(e *env) { e.herdr.paneGone = true },
			want:    "continue the agent there (the harness's --continue option in ",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := resumeEnv(t)
			deadClient(&e)
			id := seedResumeHarness(t, e, "")
			c.prepare(&e)

			_, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
			if err == nil {
				t.Fatal("Resume: want a refusal")
			}
			if !strings.HasPrefix(err.Error(), resumeRefused) {
				t.Fatalf("error = %q, want the refusal prefix", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error = %q, want it to contain %q", err, c.want)
			}
			if strings.Contains(err.Error(), "with  --continue") {
				t.Fatalf("error = %q, want no broken harness name", err)
			}
			if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 {
				t.Fatalf("escalate events = %q, want exactly one", got)
			}
		})
	}
}
