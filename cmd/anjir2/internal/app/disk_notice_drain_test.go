package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// diskDrainRunner is a herdr.Runner for the queued disk notice test. It embeds
// seatPaneRunner for the pane rows and records the text of every agent prompt
// call.
type diskDrainRunner struct {
	seatPaneRunner
	pmu     sync.Mutex
	prompts []string
}

func (r *diskDrainRunner) Run(ctx context.Context, args ...string) (string, error) {
	if len(args) >= 4 && args[0] == "agent" && args[1] == "prompt" {
		r.pmu.Lock()
		r.prompts = append(r.prompts, args[3])
		r.pmu.Unlock()
	}
	return r.seatPaneRunner.Run(ctx, args...)
}

func (r *diskDrainRunner) setStatus(pane, status string) {
	r.seatPaneRunner.mu.Lock()
	r.seatPaneRunner.status[pane] = status
	r.seatPaneRunner.mu.Unlock()
}

func (r *diskDrainRunner) promptTexts() []string {
	r.pmu.Lock()
	defer r.pmu.Unlock()
	return append([]string(nil), r.prompts...)
}

// TestQueuedDiskNoticeAfterRecovery proves watchdogLoop wires the low-disk drop
// rule into the seat drain: a queued notice is marked delivered without typing
// once its episode is over, and typed unchanged while the episode still runs
// (GitHub #70).
func TestQueuedDiskNoticeAfterRecovery(t *testing.T) {
	const pane = "m1"
	const text = "anjir2: low disk space: /work/worktrees has 3.0 GiB free (floor 5.0 GiB, measured 2026-12-27T08:58:51+07:00); anjir2 run refuses new tasks until space is free (min_free_disk_gb)"
	for _, tc := range []struct {
		name      string
		recovered bool
		wantTyped int
	}{
		{"episode over before the pane is free", true, 0},
		{"episode still low when the pane is free", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Home(t, t.TempDir())
			repo := literalRepo(t)
			if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
				t.Fatal(err)
			}
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatalf("ledgerFor: %v", err)
			}
			defer l.Close()
			if err := l.SetSetting(managerPaneKey, pane); err != nil {
				t.Fatal(err)
			}
			if err := l.SetSetting(loop.DiskLowSinceKey, "2026-12-27T01:58:51Z"); err != nil {
				t.Fatal(err)
			}
			if err := l.EnqueuePaneMessage(pane, "manager", text, time.Now()); err != nil {
				t.Fatal(err)
			}
			runner := &diskDrainRunner{seatPaneRunner: seatPaneRunner{
				dirs:   map[string]string{pane: repo},
				status: map[string]string{pane: "blocked"},
			}}
			var stderr bytes.Buffer
			app := New(Opts{Herdr: runner, Stderr: &stderr})
			lp := app.watchdogLoop(l, repo, config.Project{}, WatchdogOpts{})
			tick := func() {
				t.Helper()
				if _, err := lp.Observer.Tick(context.Background()); err != nil {
					t.Fatalf("observer Tick: %v", err)
				}
			}
			tick()
			if got := runner.promptTexts(); len(got) != 0 {
				t.Fatalf("typed with the pane blocked = %q, want none", got)
			}
			if n, err := l.PendingPaneCount(pane); err != nil || n != 1 {
				t.Fatalf("pending with the pane blocked = %d, %v; want 1", n, err)
			}
			if tc.recovered {
				if err := l.SetSetting(loop.DiskLowSinceKey, ""); err != nil {
					t.Fatal(err)
				}
			}
			runner.setStatus(pane, "idle")
			tick()
			got := runner.promptTexts()
			if len(got) != tc.wantTyped {
				t.Fatalf("typed with the pane free = %q, want %d text(s)", got, tc.wantTyped)
			}
			if tc.wantTyped == 1 && got[0] != text {
				t.Fatalf("typed text = %q, want %q", got[0], text)
			}
			if n, err := l.PendingPaneCount(pane); err != nil || n != 0 {
				t.Fatalf("pending after the pane is free = %d, %v; want 0", n, err)
			}
			tick()
			if got := runner.promptTexts(); len(got) != tc.wantTyped {
				t.Fatalf("typed after one more tick = %q, want %d text(s)", got, tc.wantTyped)
			}
		})
	}
}
