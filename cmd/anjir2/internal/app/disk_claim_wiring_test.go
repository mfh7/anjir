package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestWatchdogLoopSharesDiskClaims: two watchdog loops over two repositories of
// one volume share the low-disk record under the temporary home, so one tick of
// each sends one low-disk prompt in all and the second repository's mark names
// the first. The claims are wired in dry-run mode too, and an unreadable home
// leaves the field a nil interface.
func TestWatchdogLoopSharesDiskClaims(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	worktrees := filepath.Join(t.TempDir(), "worktrees")
	root := literalRepo(t)
	repos := []string{filepath.Join(root, "a"), filepath.Join(root, "b")}
	for _, repo := range repos {
		if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	p := config.Project{MinFreeDiskGB: 5, WorktreesDir: worktrees}
	var loops []*loop.Loop
	var runners []*diskDrainRunner
	var ledgers []*ledger.Ledger
	for _, repo := range repos {
		l, err := ledgerFor(repo)
		if err != nil {
			t.Fatalf("ledgerFor %s: %v", repo, err)
		}
		defer l.Close()
		ledgers = append(ledgers, l)
		if err := l.SetSetting(managerPaneKey, "m1"); err != nil {
			t.Fatal(err)
		}
		runner := &diskDrainRunner{seatPaneRunner: seatPaneRunner{
			dirs:   map[string]string{"m1": repo},
			status: map[string]string{"m1": "idle"},
		}}
		runners = append(runners, runner)
		var stderr bytes.Buffer
		app := New(Opts{Herdr: runner, Stderr: &stderr})
		lp := app.watchdogLoop(l, repo, p, WatchdogOpts{})
		lp.Disk.Free = func(string) (uint64, error) { return diskGiB, nil }
		loops = append(loops, lp)
	}

	for i, lp := range loops {
		if err := lp.Tick(context.Background()); err != nil {
			t.Fatalf("loop %d Tick: %v", i, err)
		}
	}

	prompts := 0
	for _, r := range runners {
		for _, text := range r.promptTexts() {
			if strings.HasPrefix(text, loop.DiskNoticePrefix) {
				prompts++
			}
		}
	}
	if prompts != 1 {
		t.Fatalf("low-disk prompts = %d, want 1; all prompts = %q", prompts, runners[0].promptTexts())
	}
	if got, ok, err := ledgers[1].Setting("disk.low-noticed"); err != nil || !ok || got != "by "+repos[0] {
		t.Fatalf("second repository mark = %q, %v, %v; want %q", got, ok, err, "by "+repos[0])
	}
	entries, err := os.ReadDir(filepath.Join(home, ".anjir2", "disk-low"))
	if err != nil {
		t.Fatalf("read record dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("record files = %d, want 1", len(entries))
	}

	dry := New(Opts{Herdr: runners[0], Stderr: &bytes.Buffer{}})
	lpDry := dry.watchdogLoop(ledgers[0], repos[0], p, WatchdogOpts{DryRun: true})
	if lpDry.Disk.Claims == nil {
		t.Fatal("dry-run loop has nil Disk.Claims, want the shared record")
	}

	testenv.Home(t, "")
	noHome := New(Opts{Herdr: runners[1], Stderr: &bytes.Buffer{}})
	lpNoHome := noHome.watchdogLoop(ledgers[1], repos[1], p, WatchdogOpts{})
	if lpNoHome.Disk.Claims != nil {
		t.Fatalf("loop without a home has Disk.Claims = %#v, want nil interface", lpNoHome.Disk.Claims)
	}
}
