package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

const futureModelsKey = "\n[models.\"a/b\"]\nwindow = 1000\nfuture_key = 1\n"

func addUnknownKey(t *testing.T, repo string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(repo, ".anjir2", "project.toml"), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(futureModelsKey); err != nil {
		t.Fatal(err)
	}
}

func TestShowWarnsOnUnknownKey(t *testing.T) {
	_, _, repo := readyRepo(t)
	l := openLedger(t, repo)
	id, err := l.NewTask("Add marker", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	addUnknownKey(t, repo)

	var errOut, out bytes.Buffer
	a := app.New(app.Opts{Stderr: &errOut, Herdr: &fakeHerdr{t: t, repo: repo}, HerdrBin: noRealHerdr, SkipOverrideGuard: true})
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "Task: "+id) {
		t.Errorf("Show output lacks the summary:\n%s", out.String())
	}
	if n := strings.Count(errOut.String(), "anjir2: warning: "); n != 1 || !strings.Contains(errOut.String(), `"future_key"`) {
		t.Errorf("stderr has %d warnings, want one naming future_key:\n%s", n, errOut.String())
	}
}

func TestRunRefusesUnknownKey(t *testing.T) {
	a, _, repo := readyRepo(t)
	addUnknownKey(t, repo)
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Title", Prompt: "prompt"})
	if err == nil || !strings.Contains(err.Error(), `unknown key "future_key"`) || !strings.Contains(err.Error(), "update anjir2") {
		t.Fatalf("Run error = %v, want the unknown-key refusal with the hint", err)
	}
	tasks, err := openLedger(t, repo).Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Errorf("a refused run recorded %d tasks", len(tasks))
	}
}
