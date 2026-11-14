package app_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// A run whose lane the seat does not take is refused with one line, and no
// task row exists afterwards.
func TestRunRefusedByModelsCreatesNoTask(t *testing.T) {
	testenv.TempDir(t)
	a, _, repo := rosterRepo(t, "", "\n[seats.code-writer]\nmodels = [\"opus\"]\n", io.Discard)
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "T", Prompt: "work", Harness: "pi", Model: "m2"})
	want := "seat code-writer takes only the models opus; the lane gives pi/m2"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Run error = %v, want it to hold %q", err, want)
	}
	tasks, err := openLedger(t, repo).Tasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 0 {
		t.Fatalf("tasks after a refusal = %+v, want none", tasks)
	}
}
