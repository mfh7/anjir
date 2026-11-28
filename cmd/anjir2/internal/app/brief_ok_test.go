package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// noBriefLane is the line a run prints when no harness of the brief-reviewer
// seat's built-in order is installed and the seat has no lane of its own.
const noBriefLane = "seat \"brief-reviewer\" has no lane of its own and no available lane in its built-in order (pi/openai/gpt-6.2-sol: harness pi is not installed; claude/opus: harness claude is not installed; pi/zai/glm-5.3: harness pi is not installed): ask the user which lane it gets, then set it with \"anjir2 set seat.brief-reviewer.harness <name>\"; the brief round has no reviewer\n"

// briefTask is a brief as run's task holds it: the file's text with its final
// newline trimmed, which is what `anjir2 run "$(cat <file>)"` passes. Its size
// section estimates under the default ticket cap, so the size check lets it
// launch.
const briefTask = "THIS TICKET BUILDS ONLY X\n\n## Brief questions\n\n1 Goal: x\n\n## Size\n\nEstimate: 10 changed lines (code 4, tests 6)."

// briefSetup makes a clean temporary repository with an App wired like a run:
// a fake herdr, the worker lane stored, the architect pane stored when pane is
// not empty, and the decisions prepare records. ran reports whether the fake
// worker was launched.
func briefSetup(t *testing.T, o Opts, pane string, prepare func(*ledger.Ledger)) (a *App, repo string, stderr *bytes.Buffer, ran *bool) {
	t.Helper()
	testenv.TempDir(t)
	repo = archRepo(t)
	// No manager pane: these tests read stderr, and the run then only writes
	// the brief line there.
	t.Setenv("HERDR_PANE_ID", "")
	stderr = &bytes.Buffer{}
	f := &archHerdr{repo: repo}
	o.Herdr = f
	o.HerdrBin = "/nonexistent/anjir2-tests-must-not-run-herdr"
	o.Stderr = stderr
	o.NoBoard = true
	o.NoWatchdog = true
	a = New(o)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	if pane != "" {
		if err := a.Set(repo, architectPaneKey, pane); err != nil {
			t.Fatalf("Set architect.pane: %v", err)
		}
	}
	if prepare != nil {
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatal(err)
		}
		prepare(l)
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
	}
	worked := false
	ran = &worked
	f.onRun = func(cwd, cmd string) {
		worked = true
		archWorker(t, a, repo, nil)(cwd, cmd)
	}
	return a, repo, stderr, ran
}

// addBriefOK records an architect decision that starts with "OK" and names
// hash in its question, as the architect writes it today.
func addBriefOK(t *testing.T, l *ledger.Ledger, hash string) int64 {
	t.Helper()
	id, err := l.AddDecision("msgs/BRIEFOK-task.md sha256 "+hash+"?", "OK. Launch it.", "architect", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	return id
}

// briefRefusal is the exact text a run refuses a brief with, for the brief
// text task.
func briefRefusal(task string) string {
	file, text := briefSHAs(task)
	return fmt.Sprintf(`run: brief has no architect OK: no decision by the architect starts with "OK" and names sha256 %s (the brief file) or sha256 %s (the task text); a patched brief needs a new OK`, file[:8], text[:8])
}

// briefPassLine is the exact stderr line of a brief that starts, for the brief
// text task and the architect decision id.
func briefPassLine(task string, id int64) string {
	file, _ := briefSHAs(task)
	return fmt.Sprintf("anjir2: brief sha256 %s: architect OK D-%d\n", file[:8], id)
}

// TestBriefSHAs: the file form is the hash of the task plus one newline, the
// text form the hash of the task, both in lower-case hex.
func TestBriefSHAs(t *testing.T) {
	file, text := briefSHAs("abc")
	fileSum := sha256.Sum256([]byte("abc\n"))
	textSum := sha256.Sum256([]byte("abc"))
	if want := hex.EncodeToString(fileSum[:]); file != want {
		t.Errorf("file hash = %q, want %q", file, want)
	}
	if want := hex.EncodeToString(textSum[:]); text != want {
		t.Errorf("text hash = %q, want %q", text, want)
	}
}

// TestBriefOKDecisionMatch: only an answered architect decision whose answer
// starts with "OK" as a word and whose question or answer names at least 8 hex
// digits of one of the brief's hashes lets a brief start, and the newest such
// decision wins.
func TestBriefOKDecisionMatch(t *testing.T) {
	file, text := briefSHAs(briefTask)
	// other starts a hash the brief does not have.
	other := strings.Repeat("0", 16)
	dec := func(id int64, question, answer, by string, open bool) ledger.Decision {
		return ledger.Decision{ID: id, Question: question, Answer: answer, DecidedBy: by, Open: open}
	}
	tests := []struct {
		name string
		ds   []ledger.Decision
		want int64
	}{
		{"file hash in question", []ledger.Decision{
			dec(1, "b-task.md sha256 "+file[:8]+"?", "OK. launch", "architect", false),
		}, 1},
		{"text hash in question", []ledger.Decision{
			dec(1, "sha256 "+text[:8], "OK", "architect", false),
		}, 1},
		{"full 64 hex", []ledger.Decision{
			dec(1, "sha256 "+file, "OK", "architect", false),
		}, 1},
		{"upper-case hex", []ledger.Decision{
			dec(1, "sha256 "+strings.ToUpper(file[:8]), "OK", "architect", false),
		}, 1},
		{"sha256 colon", []ledger.Decision{
			dec(1, "sha256: "+file[:8], "OK", "architect", false),
		}, 1},
		{"lower-case ok with comma", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "ok, launch", "architect", false),
		}, 1},
		{"OKAY", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "OKAY. launch", "architect", false),
		}, 0},
		{"Not OK", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "Not OK", "architect", false),
		}, 0},
		{"No with digits", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "No: fix flag 2", "architect", false),
		}, 0},
		{"decided by user", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "OK. launch", "user", false),
		}, 0},
		{"decided by delegate", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "OK. launch", "delegate", false),
		}, 0},
		{"open decision", []ledger.Decision{
			dec(1, "sha256 "+file[:8], "OK. launch", "architect", true),
		}, 0},
		{"7 hex digits", []ledger.Decision{
			dec(1, "sha256 "+file[:7], "OK", "architect", false),
		}, 0},
		{"prefix of another hash", []ledger.Decision{
			dec(1, "sha256 "+other[:8], "OK", "architect", false),
		}, 0},
		{"hash in answer", []ledger.Decision{
			dec(1, "approve the launch?", "OK. sha256 "+file[:8], "architect", false),
		}, 1},
		{"two matches take the higher id", []ledger.Decision{
			dec(5, "sha256 "+text[:8], "OK", "architect", false),
			dec(2, "sha256 "+file[:8], "OK", "architect", false),
		}, 5},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := briefOKDecision(tc.ds, file, text); got != tc.want {
				t.Errorf("briefOKDecision = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestRunRefusesBriefWithoutOK: with an architect pane and no decision, a run
// of a brief returns the refusal, records nothing and starts no worker.
func TestRunRefusesBriefWithoutOK(t *testing.T) {
	a, repo, stderr, ran := briefSetup(t, Opts{}, "arch:pane", nil)
	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask})
	if err == nil {
		t.Fatalf("Run of a brief with no OK: no error, id %q", id)
	}
	if want := briefRefusal(briefTask); err.Error() != want {
		t.Errorf("Run error = %q, want %q", err.Error(), want)
	}
	if id != "" {
		t.Errorf("refused run returned id %q, want none", id)
	}
	if n := taskCount(t, repo); n != 0 {
		t.Errorf("refused run left %d tasks, want none", n)
	}
	if *ran {
		t.Error("refused run started a worker")
	}
	if stderr.Len() != 0 {
		t.Errorf("refused run printed %q", stderr.String())
	}
}

// TestRunBriefPatchNeedsNewOK: an OK names one version of the brief; adding a
// word changes its sha256, so the patched brief is refused until a new OK
// names the new hash.
func TestRunBriefPatchNeedsNewOK(t *testing.T) {
	patched := briefTask + " more"
	oldFile, _ := briefSHAs(briefTask)
	newFile, _ := briefSHAs(patched)

	t.Run("first OK starts", func(t *testing.T) {
		a, repo, stderr, _ := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
			addBriefOK(t, l, oldFile[:8])
		})
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask})
		if err != nil || id == "" {
			t.Fatalf("Run of an OK brief = %q, %v; want a task id", id, err)
		}
		if got, want := stderr.String(), briefPassLine(briefTask, 1)+noBriefLane; got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})

	t.Run("patched brief is refused", func(t *testing.T) {
		a, repo, _, ran := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
			addBriefOK(t, l, oldFile[:8])
		})
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: patched})
		if err == nil {
			t.Fatalf("Run of a patched brief with the old OK: no error, id %q", id)
		}
		if want := briefRefusal(patched); err.Error() != want {
			t.Errorf("Run error = %q, want %q", err.Error(), want)
		}
		if id != "" || taskCount(t, repo) != 0 || *ran {
			t.Errorf("refused patched brief left id %q, %d tasks, ran %v", id, taskCount(t, repo), *ran)
		}
	})

	t.Run("second OK starts the patched brief", func(t *testing.T) {
		a, repo, stderr, _ := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
			addBriefOK(t, l, oldFile[:8])
			addBriefOK(t, l, newFile[:8])
		})
		id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: patched})
		if err != nil || id == "" {
			t.Fatalf("Run of a patched brief with a new OK = %q, %v; want a task id", id, err)
		}
		if got, want := stderr.String(), briefPassLine(patched, 2)+noBriefLane; got != want {
			t.Errorf("stderr = %q, want %q", got, want)
		}
	})
}

// TestRunBriefOKPasses: an architect OK naming either hash lets the brief
// start, and the run prints the file hash and the decision.
func TestRunBriefOKPasses(t *testing.T) {
	file, text := briefSHAs(briefTask)
	for _, tc := range []struct{ name, hash string }{
		{"file hash", file[:8]},
		{"text hash", text[:8]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, repo, stderr, _ := briefSetup(t, Opts{}, "arch:pane", func(l *ledger.Ledger) {
				addBriefOK(t, l, tc.hash)
			})
			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if id == "" {
				t.Fatal("Run returned no task id")
			}
			if got, want := stderr.String(), briefPassLine(briefTask, 1)+noBriefLane; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

// TestRunBriefOKIgnoresLaneDecision: a delegate decision naming the hash and
// backing the lane flags is not an OK; with an architect OK the run starts and
// the task still records the delegate decision as its lane decision.
func TestRunBriefOKIgnoresLaneDecision(t *testing.T) {
	file, _ := briefSHAs(briefTask)
	a, repo, stderr, _ := briefSetup(t, Opts{Decision: "D-1"}, "arch:pane", func(l *ledger.Ledger) {
		if _, err := l.AddDecision("lane?", "OK. use test/model-x, sha256 "+file[:8], "delegate", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
	})
	req := flow.Request{Title: "Brief", Prompt: briefTask, Model: "test/model-x"}
	id, err := a.Run(context.Background(), repo, req)
	if err == nil {
		t.Fatalf("Run with only a delegate decision: no error, id %q", id)
	}
	if want := briefRefusal(briefTask); err.Error() != want {
		t.Errorf("Run error = %q, want %q", err.Error(), want)
	}
	if n := taskCount(t, repo); n != 0 || stderr.Len() != 0 {
		t.Errorf("refused run left %d tasks and printed %q", n, stderr.String())
	}

	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	okID := addBriefOK(t, l, file[:8])
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	id, err = a.Run(context.Background(), repo, req)
	if err != nil {
		t.Fatalf("Run with the architect OK: %v", err)
	}
	if id == "" {
		t.Fatal("Run returned no task id")
	}
	if got, want := stderr.String(), briefPassLine(briefTask, okID)+noBriefLane; got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	l, err = ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Decision != 1 {
		t.Errorf("task decision = %d, want 1", task.Decision)
	}
}

// TestRunBriefNoArchitectPane: a repository without an architect pane, or with
// a blank one, never refuses a brief.
func TestRunBriefNoArchitectPane(t *testing.T) {
	tests := []struct {
		name  string
		blank bool
	}{
		{"no pane", false},
		{"blank pane", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var prepare func(*ledger.Ledger)
			if tc.blank {
				prepare = func(l *ledger.Ledger) {
					if err := l.SetSetting(architectPaneKey, "  "); err != nil {
						t.Fatalf("SetSetting: %v", err)
					}
				}
			}
			a, repo, stderr, ran := briefSetup(t, Opts{}, "", prepare)
			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Brief", Prompt: briefTask})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if id == "" {
				t.Fatal("Run returned no task id")
			}
			if !*ran {
				t.Error("run started no worker")
			}
			if got := stderr.String(); got != noBriefLane {
				t.Errorf("stderr = %q, want only the brief-reviewer seat's line %q", got, noBriefLane)
			}
		})
	}
}

// TestRunPlainTaskWithArchitectPane: a task that is not a brief is never
// checked, even in a repository with an architect pane.
func TestRunPlainTaskWithArchitectPane(t *testing.T) {
	a, repo, stderr, ran := briefSetup(t, Opts{}, "arch:pane", nil)
	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Plain", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if id == "" {
		t.Fatal("Run returned no task id")
	}
	if !*ran {
		t.Error("run started no worker")
	}
	if got := stderr.String(); got != noBriefLane {
		t.Errorf("stderr = %q, want only the brief-reviewer seat's line %q", got, noBriefLane)
	}
}
