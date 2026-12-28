package app

import (
	"bytes"
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/config"
)

// warnObserverFunc adapts a function to loop.LoopObserver.
type warnObserverFunc func(context.Context) (loop.TickResult, error)

func (f warnObserverFunc) Tick(ctx context.Context) (loop.TickResult, error) {
	return f(ctx)
}

// TestWatchdogLoopWritesWarnings: the loop watchdogLoop builds carries the
// warning sink to the app's error output, one line per warning.
func TestWatchdogLoopWritesWarnings(t *testing.T) {
	repo := watchdogRepo(t, "")
	p, err := config.Load(repo)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatalf("ledgerFor: %v", err)
	}
	defer l.Close()

	var stderr bytes.Buffer
	lp := New(Opts{Herdr: &watchdogRunner{}, Stderr: &stderr}).watchdogLoop(l, repo, p, WatchdogOpts{})
	const warning = "wired warning"
	lp.Observer = warnObserverFunc(func(context.Context) (loop.TickResult, error) {
		return loop.TickResult{Warnings: []string{warning}}, nil
	})
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	want := "anjir2: watchdog: " + warning + "\n"
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
}
