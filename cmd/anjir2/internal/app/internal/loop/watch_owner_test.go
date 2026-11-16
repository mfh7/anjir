package loop

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// TestFailedNudgeLeavesTheOnceOnlyMarkUnset: a send the owner check refuses
// comes back from the prompter as an error. The executor returns it, stores no
// manager.nudged-after, and the next tick nudges for the same finished task
// again, so one refused send costs nothing but a retry.
func TestFailedNudgeLeavesTheOnceOnlyMarkUnset(t *testing.T) {
	ctx := context.Background()
	f := newFinFixture(t)
	finNewTask(t, f.l, "done") // T-1
	prompter := &fakePrompter{fail: true}
	exec := &Executor{Prompter: prompter, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: f.l, Settings: f.l, Manager: "mgr"}

	finLoop(t, f.obs, exec) // first sighting starts the idle clock
	f.clock.now = f.start.Add(11 * time.Minute)
	res, err := f.obs.Tick(ctx)
	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if err := exec.Apply(ctx, watchdog.Evaluate(res.Input)); err == nil {
		t.Fatal("a refused nudge: Apply returned no error")
	}
	if got, ok, _ := f.l.Setting(managerNudgedAfterKey); ok && got != "" {
		t.Fatalf("manager.nudged-after = %q after a failed send, want unset", got)
	}

	prompter.fail = false
	f.clock.now = f.start.Add(12 * time.Minute)
	finLoop(t, f.obs, exec)
	if len(prompter.prompts) != 1 || prompter.prompts[0].pane != "mgr" {
		t.Fatalf("retry after the failed send: prompts = %+v, want one to mgr", prompter.prompts)
	}
	if got, _, _ := f.l.Setting(managerNudgedAfterKey); got != "T-1" {
		t.Fatalf("manager.nudged-after = %q after the retry, want T-1", got)
	}
}
