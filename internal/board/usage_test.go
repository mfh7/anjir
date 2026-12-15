package board

import (
	"context"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// fakeUsage counts its reads and returns lines; with gate set, each read waits
// for one receive on it.
type fakeUsage struct {
	reads chan struct{}
	gate  chan struct{}
	lines []quota.Line
}

func newFakeUsage(gated bool) *fakeUsage {
	f := &fakeUsage{reads: make(chan struct{}, 16), lines: []quota.Line{{Lane: "claude", Account: "a", Window: "5h", UsedPct: 27, HasUsedPct: true}}}
	if gated {
		f.gate = make(chan struct{})
	}
	return f
}

func (f *fakeUsage) Usage(context.Context) []quota.Line {
	f.reads <- struct{}{}
	if f.gate != nil {
		<-f.gate
	}
	return f.lines
}

// TestUsageCacheWaitReadsEveryFiveMinutes: with wait, the first get reads and
// returns the lines; frames inside five minutes read nothing; at five minutes,
// and at a clock that went back, it reads again.
func TestUsageCacheWaitReadsEveryFiveMinutes(t *testing.T) {
	f := newFakeUsage(false)
	c := NewUsageCache(f, true)
	if got := c.get(t0); len(got) != 1 || got[0].Lane != "claude" {
		t.Fatalf("first get = %+v, want the reader's line", got)
	}
	c.get(t0.Add(4*time.Minute + 59*time.Second))
	if n := len(f.reads); n != 1 {
		t.Fatalf("reads inside five minutes = %d, want 1", n)
	}
	c.get(t0.Add(5 * time.Minute))
	if n := len(f.reads); n != 2 {
		t.Fatalf("reads at five minutes = %d, want 2", n)
	}
	c.get(t0)
	if n := len(f.reads); n != 3 {
		t.Fatalf("reads after the clock went back = %d, want 3", n)
	}
}

// TestUsageCacheBackgroundNeverBlocks: without wait, a get returns at once,
// while the read is still running, with no lines; no second read starts while
// one runs; the lines show once the read finished.
func TestUsageCacheBackgroundNeverBlocks(t *testing.T) {
	f := newFakeUsage(true)
	c := NewUsageCache(f, false)
	if got := c.get(t0); got != nil {
		t.Fatalf("get during the first read = %+v, want nil", got)
	}
	<-f.reads
	if got := c.get(t0.Add(6 * time.Minute)); got != nil {
		t.Fatalf("second get during the read = %+v, want nil", got)
	}
	if n := len(f.reads); n != 0 {
		t.Fatalf("a second read started while one runs (%d)", n)
	}
	f.gate <- struct{}{}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if got := c.get(t0.Add(time.Minute)); len(got) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the finished read's lines never showed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestBuildReadsUsageOnlyWithProviders: a board with a provider of today
// carries the cache's lines in Snapshot.Usage; a board without one reads
// nothing and carries none.
func TestBuildReadsUsageOnlyWithProviders(t *testing.T) {
	f := newFakeUsage(false)
	empty := buildWith("/r", nil, nil, nil, nil, Options{Now: mainNow, Usage: NewUsageCache(f, true)})
	if empty.Usage != nil || len(f.reads) != 0 {
		t.Fatalf("no provider: Usage = %+v after %d reads, want none and no read", empty.Usage, len(f.reads))
	}
	runs, events := mainLedger()
	tasks := []ledger.Task{task("T-571", "working", ""), task("T-572", "working", "")}
	s := buildWith("/r", tasks, runs, events, nil, Options{Now: mainNow, Usage: NewUsageCache(f, true)})
	if len(s.Usage) != 1 || s.Usage[0].Lane != "claude" || len(f.reads) != 1 {
		t.Fatalf("with providers: Usage = %+v after %d reads, want the reader's line after 1", s.Usage, len(f.reads))
	}
}

// TestBuildClearsRecoveredProviderFromUsage: the snapshot retires a block from
// the same lines the providers box shows. A cache whose lines hold one ok
// reading of the blocked model's lane, newer than the block, clears the
// provider; the same ledger with a cache that returns no lines keeps it; a
// board without a provider reads nothing and carries no lines.
func TestBuildClearsRecoveredProviderFromUsage(t *testing.T) {
	runs, events := blockedLedger()
	tasks := []ledger.Task{task("T-1", "working", "")}
	f := newFakeUsage(false)
	f.lines = []quota.Line{okRead("zai", blockAt.Add(time.Minute))}
	s := buildWith("/r", tasks, runs, events, nil, Options{Now: mainNow, Usage: NewUsageCache(f, true)})
	checkProviders(t, s.Providers, []Provider{clearedWant()})
	if len(s.Usage) != 1 || s.Usage[0].Lane != "zai" || len(f.reads) != 1 {
		t.Errorf("usage = %+v after %d reads, want the reader's zai line after 1", s.Usage, len(f.reads))
	}

	none := &fakeUsage{reads: make(chan struct{}, 16)}
	kept := buildWith("/r", tasks, runs, events, nil, Options{Now: mainNow, Usage: NewUsageCache(none, true)})
	checkProviders(t, kept.Providers, []Provider{blockedWant()})

	emptyReader := &fakeUsage{reads: make(chan struct{}, 16)}
	empty := buildWith("/r", nil, nil, nil, nil, Options{Now: mainNow, Usage: NewUsageCache(emptyReader, true)})
	if empty.Usage != nil || len(emptyReader.reads) != 0 {
		t.Fatalf("no provider: Usage = %+v after %d reads, want none and no read", empty.Usage, len(emptyReader.reads))
	}
}

// TestProviderLaneFromNewestRun: a provider's Lane is the quota lane anjir2
// quota prints for its newest run: the claude harness gives "claude", an
// openai model "openai", kenari and zai their own; a model with no lane keeps
// its provider part, or itself when it has none; the newest run decides.
func TestProviderLaneFromNewestRun(t *testing.T) {
	at := func(h int) string { return time.Date(2026, 11, 21, 23, h, 0, 0, time.UTC).Format(time.RFC3339Nano) }
	runs := map[string][]ledger.Run{"T-1": {
		provRun(1, "T-1", "code-reviewer", "claude", "opus", "done", at(1), at(2), ""),
		provRun(2, "T-1", "code-reviewer", "pi", "openai/gpt-6.1-sol", "done", at(3), at(4), ""),
		provRun(3, "T-1", "code-writer", "pi", "kenari/deepseek-v4-1-flash", "done", at(5), at(6), ""),
		provRun(4, "T-1", "code-reviewer", "pi", "zai/glm-5.3", "done", at(7), at(8), ""),
		provRun(5, "T-1", "code-writer", "pi", "other/model", "done", at(9), at(10), ""),
		provRun(6, "T-1", "code-writer", "pi", "plain", "done", at(11), at(12), ""),
		provRun(7, "T-1", "code-writer", "codex", "gpt-x", "done", at(13), at(14), ""),
		provRun(8, "T-1", "code-writer", "claude", "gpt-x", "done", at(15), at(16), ""),
	}}
	want := map[string]string{
		"opus": "claude", "openai/gpt-6.1-sol": "openai", "kenari/deepseek-v4-1-flash": "kenari",
		"zai/glm-5.3": "zai", "other/model": "other", "plain": "plain", "gpt-x": "claude",
	}
	got := providersOf(runs, nil, nil, mainNow)
	if len(got) != len(want) {
		t.Fatalf("providers = %+v, want %d", got, len(want))
	}
	for _, p := range got {
		if p.Lane != want[p.Model] {
			t.Errorf("%s: Lane = %q, want %q", p.Model, p.Lane, want[p.Model])
		}
	}
}

// TestUsageCacheWaitIsBounded: with wait, a read that ignores its context
// (gated, never cancelled) holds a get for the bound only, and so does a
// second get that finds the read running; neither starts a second read, and
// the lines show once the read ends.
func TestUsageCacheWaitIsBounded(t *testing.T) {
	f := newFakeUsage(true)
	c := NewUsageCache(f, true)
	c.timeout = 50 * time.Millisecond
	start := time.Now()
	results := make(chan []quota.Line, 2)
	for range 2 {
		go func() { results <- c.get(t0) }()
	}
	for range 2 {
		if got := <-results; got != nil {
			t.Fatalf("get during a hung read = %+v, want nil", got)
		}
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("two gets took %v, want about the 50 ms bound", d)
	}
	if n := len(f.reads); n != 1 {
		t.Fatalf("reads = %d, want 1", n)
	}
	f.gate <- struct{}{}
	if got := c.get(t0); len(got) != 1 {
		t.Fatalf("get after the read ended = %+v, want the reader's line", got)
	}
}
