package app_test

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRunOpensTheBoardAndNotifiesTheManager checks the wiring in app.Run: with
// a pane id exported by herdr, a run tries to open the board before the flow
// starts (the fake cannot split, so the attempt prints one line and the run
// still lands), and the finished task's line goes to that pane.
func TestRunOpensTheBoardAndNotifiesTheManager(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	_, f, repo := readyRepo(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	var stderr bytes.Buffer
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: &stderr})
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(stderr.String(), "anjir2: board pane: ") {
		t.Errorf("stderr = %q, want the board attempt line", stderr.String())
	}
	want := "anjir2: " + id + " done (one-shot, "
	if !strings.HasPrefix(f.prompt, want) || !strings.HasSuffix(f.prompt, ". Details: anjir2 show "+id) {
		t.Errorf("manager prompt = %q, want %q...show %s", f.prompt, want, id)
	}
}

// TestRunStoresTheManagerPane checks that Run remembers the pane herdr
// exported as HERDR_PANE_ID under the manager.pane setting, so the watchdog
// observer can read the manager's state.
func TestRunStoresTheManagerPane(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	_, f, repo := readyRepo(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Stderr: io.Discard})
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	f.onRun = workerCommitsAndReports(t, a, repo)

	if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Manager", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	pane, ok, err := openLedger(t, repo).Setting("manager.pane")
	if err != nil {
		t.Fatalf("Setting: %v", err)
	}
	if !ok || pane != "w8:pA" {
		t.Fatalf("manager.pane = %q, %v, want w8:pA", pane, ok)
	}
}
