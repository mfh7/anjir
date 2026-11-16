package app

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/config"
)

// typedRunner answers `pane read` with a screen whose input line holds typed text.
type typedRunner struct{ *blockRunner }

func (r typedRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 2 && args[0] == "pane" && args[1] == "read" {
		return "❯ half a sentence", nil
	}
	return r.blockRunner.Run(ctx, args...)
}

// TestWatchdogNudgeQueuesOverTypedText: the watchdog's own client has the queue
// and the input guard, so a nudge for a seat pane with a draft is queued.
func TestWatchdogNudgeQueuesOverTypedText(t *testing.T) {
	a, r, repo := blockedFixture(t, false)
	a.opts.Herdr = typedRunner{r}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()
	lp := a.watchdogLoop(l, repo, config.Project{}, WatchdogOpts{})
	ex, ok := lp.Executor.(*loop.Executor)
	if !ok {
		t.Fatalf("executor is %T", lp.Executor)
	}
	if err := ex.Prompter.Prompt(context.Background(), "mgr-pane", "nudge"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	if len(r.prompts) != 0 {
		t.Errorf("agent prompts = %v, want none typed over the draft", r.prompts)
	}
	if got := pendingTexts(t, repo, "mgr-pane"); len(got) != 1 || got[0] != "nudge" {
		t.Errorf("queued = %v, want the nudge", got)
	}
}
