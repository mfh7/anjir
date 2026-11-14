package report

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestWriteWaitNewestAndTrim(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, "T-1", "", " older "); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, "T-1", "", " newest "); err != nil {
		t.Fatal(err)
	}
	got, err := Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil || got != "newest" {
		t.Fatalf("Wait() = %q, %v", got, err)
	}
	got, err = Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil || got != "older" {
		t.Fatalf("Wait() = %q, %v", got, err)
	}
	// A report over the limit keeps its head and its tail, never splits a rune,
	// and so keeps the last line an agent wrote.
	long := strings.Repeat("h", 6000) + strings.Repeat("m", 5000) + strings.Repeat("é", 6000) + "\nVERDICT: OK"
	if err := Write(dir, "T-1", "", long); err != nil {
		t.Fatal(err)
	}
	got, err = Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, strings.Repeat("h", 6000)) || !strings.HasSuffix(got, "é\nVERDICT: OK") || !strings.Contains(got, cutMarker) {
		t.Fatalf("long report: head/tail/marker wrong; length %d runes", len([]rune(got)))
	}
	if want := maxReportRunes + len([]rune(cutMarker)); len([]rune(got)) != want {
		t.Fatalf("long report length = %d runes, want %d", len([]rune(got)), want)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("long report is not valid UTF-8")
	}
	// Exactly the limit is at the boundary and must be stored verbatim.
	if err := Write(dir, "T-1", "", strings.Repeat("y", maxReportRunes)); err != nil {
		t.Fatal(err)
	}
	got, err = Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil || got != strings.Repeat("y", maxReportRunes) {
		t.Fatalf("exactly the limit must be stored verbatim: %d runes, err = %v", len([]rune(got)), err)
	}
}

// TestWaitNonPositivePollUsesDefault pins the documented default poll: a non-positive
// poll must fall back to 100ms, so the report written mid-wait is only picked up at
// the next tick, roughly 100ms in. A poll of ~0 would return almost immediately.
func TestWaitNonPositivePollUsesDefault(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	type res struct {
		text string
		err  error
		took time.Duration
	}
	start := time.Now()
	done := make(chan res, 1)
	go func() {
		text, err := Wait(ctx, dir, "T-1", "", 0)
		done <- res{text, err, time.Since(start)}
	}()
	time.Sleep(30 * time.Millisecond) // the first directory read must see no report
	if err := Write(dir, "T-1", "", "poll default"); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil {
		t.Fatalf("Wait() error = %v", r.err)
	}
	if r.text != "poll default" {
		t.Fatalf("Wait() = %q", r.text)
	}
	if r.took < 60*time.Millisecond {
		t.Fatalf("Wait with poll=0 returned after %v; want the 100ms default poll", r.took)
	}
}

func TestWaitCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Wait(ctx, t.TempDir(), "T-1", "", time.Millisecond)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}
}

func TestConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	const n = 40
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := Write(dir, "T-1", "", fmt.Sprint(i)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	entries, err := os.ReadDir(filepath.Join(dir, "T-1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != n {
		t.Fatalf("files = %d, want %d", len(entries), n)
	}
}

// summaryRun is a run of 3 seconds with the given harness and status.
func summaryRun(status string) ledger.Run {
	return ledger.Run{Harness: "pi", Model: "model-a", Status: status, StartedAt: "2026-01-01T00:00:00Z", EndedAt: sql.NullString{String: "2026-01-01T00:00:03Z", Valid: true}}
}

// TestSummaryGolden pins the exact text of the end summary for done and
// stopped tasks, with and without run tokens and with and without a diffstat.
func TestSummaryGolden(t *testing.T) {
	doneTask := ledger.Task{ID: "T-1", Title: "Example", Tier: "one-shot", Status: "done"}
	doneEvents := []ledger.Event{{Kind: "tier", Line: "small task"}, {Kind: "test", Line: "pass: go test ./..."}, {Kind: "verdict", Line: "done"}, {Kind: "watchdog", Line: "nudged worker"}}
	stoppedTask := ledger.Task{ID: "T-2", Title: "Stopped", Tier: "reviewed", Status: "stopped"}
	stoppedEvents := []ledger.Event{{Kind: "verdict", Line: "blocked"}}

	cases := []struct {
		name     string
		task     ledger.Task
		runs     []ledger.Run
		events   []ledger.Event
		tokens   []RunTokens
		diffstat string
		want     string
	}{
		{
			name:     "done with tokens and diffstat",
			task:     doneTask,
			runs:     []ledger.Run{summaryRun("done")},
			events:   doneEvents,
			tokens:   []RunTokens{{Calls: 4, Input: 1200, Output: 300, CacheRead: 4000}},
			diffstat: "1 file changed, 2 insertions(+)",
			want:     "Task: T-1 — Example\nTier: one-shot\nStatus: done\nTier reason: small task\nRuns:\n- pi / model-a: 3s (done)\n  tokens: in 1200 / out 300 (cached 4000)\nTokens total: in 1200 / out 300 (cached 4000)\nTest result: pass: go test ./...\nVerdict: done\nWatchdog: nudged worker\nDiffstat:\n1 file changed, 2 insertions(+)",
		},
		{
			name:     "done without tokens, with diffstat",
			task:     doneTask,
			runs:     []ledger.Run{summaryRun("done")},
			events:   doneEvents,
			diffstat: "1 file changed, 2 insertions(+)",
			want:     "Task: T-1 — Example\nTier: one-shot\nStatus: done\nTier reason: small task\nRuns:\n- pi / model-a: 3s (done)\n  tokens: not measured\nTest result: pass: go test ./...\nVerdict: done\nWatchdog: nudged worker\nDiffstat:\n1 file changed, 2 insertions(+)",
		},
		{
			name:   "done with a token error and no diffstat",
			task:   doneTask,
			runs:   []ledger.Run{summaryRun("done")},
			events: doneEvents,
			tokens: []RunTokens{{Err: "usage: no readable pi session directory"}},
			want:   "Task: T-1 — Example\nTier: one-shot\nStatus: done\nTier reason: small task\nRuns:\n- pi / model-a: 3s (done)\n  tokens unavailable: usage: no readable pi session directory\nTokens total: in 0 / out 0 (cached 0) (1 of 1 runs unavailable)\nTest result: pass: go test ./...\nVerdict: done\nWatchdog: nudged worker\nDiffstat:\n",
		},
		{
			name:   "stopped with one of two runs without tokens",
			task:   stoppedTask,
			runs:   []ledger.Run{summaryRun("stopped"), summaryRun("stopped")},
			events: stoppedEvents,
			tokens: []RunTokens{{Input: 10, Output: 2}, {Err: "no session"}},
			want:   "Task: T-2 — Stopped\nTier: reviewed\nStatus: stopped\nRuns:\n- pi / model-a: 3s (stopped)\n  tokens: in 10 / out 2 (cached 0)\n- pi / model-a: 3s (stopped)\n  tokens unavailable: no session\nTokens total: in 10 / out 2 (cached 0) (1 of 2 runs unavailable)\nVerdict: blocked\nDiffstat:\n",
		},
		{
			name:   "stopped with no runs, tokens or diffstat",
			task:   stoppedTask,
			events: stoppedEvents,
			want:   "Task: T-2 — Stopped\nTier: reviewed\nStatus: stopped\nRuns:\nVerdict: blocked\nDiffstat:\n",
		},
		{
			name:     "closed with reason",
			task:     ledger.Task{ID: "T-3", Title: "Closed task", Tier: "one-shot", Status: "closed"},
			runs:     []ledger.Run{summaryRun("closed")},
			events:   []ledger.Event{{Kind: "close", Line: "no longer needed"}},
			tokens:   []RunTokens{{Calls: 2, Input: 500, Output: 100, CacheRead: 0}},
			diffstat: "1 file changed, 1 insertion(+)",
			want:     "Task: T-3 — Closed task\nTier: one-shot\nStatus: closed\nClosed: no longer needed\nRuns:\n- pi / model-a: 3s (closed)\n  tokens: in 500 / out 100 (cached 0)\nTokens total: in 500 / out 100 (cached 0)\nDiffstat:\n1 file changed, 1 insertion(+)",
		},
		{
			name:   "run with actor",
			task:   doneTask,
			runs:   []ledger.Run{{Role: "code-reviewer", Actor: sql.NullString{String: "Sule", Valid: true}, Harness: "pi", Model: "openai/gpt-6.1-sol", Status: "done", StartedAt: "2026-01-01T00:00:00Z", EndedAt: sql.NullString{String: "2026-01-01T00:00:45Z", Valid: true}}},
			events: doneEvents,
			want:   "Task: T-1 — Example\nTier: one-shot\nStatus: done\nTier reason: small task\nRuns:\n- code-reviewer (Sule) pi / openai/gpt-6.1-sol: 45s (done)\n  tokens: not measured\nTest result: pass: go test ./...\nVerdict: done\nWatchdog: nudged worker\nDiffstat:\n",
		},
		{
			name:   "run without actor",
			task:   doneTask,
			runs:   []ledger.Run{{Role: "code-writer", Actor: sql.NullString{Valid: false}, Harness: "claude", Model: "sonnet", Status: "done", StartedAt: "2026-01-01T00:00:00Z", EndedAt: sql.NullString{String: "2026-01-01T00:00:30Z", Valid: true}}},
			events: doneEvents,
			want:   "Task: T-1 — Example\nTier: one-shot\nStatus: done\nTier reason: small task\nRuns:\n- code-writer claude / sonnet: 30s (done)\n  tokens: not measured\nTest result: pass: go test ./...\nVerdict: done\nWatchdog: nudged worker\nDiffstat:\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got bytes.Buffer
			if err := Summary(&got, tc.task, tc.runs, tc.events, tc.tokens, tc.diffstat, nil); err != nil {
				t.Fatal(err)
			}
			if got.String() != tc.want {
				t.Fatalf("summary:\n%s\nwant:\n%s", got.String(), tc.want)
			}
		})
	}
}

// TestSummaryTokensMustAlignWithRuns refuses token entries that do not match
// the runs one to one, so a line can never show another run's usage.
func TestSummaryTokensMustAlignWithRuns(t *testing.T) {
	var got bytes.Buffer
	task := ledger.Task{ID: "T-3", Title: "Mismatch", Tier: "one-shot", Status: "done"}
	runs := []ledger.Run{summaryRun("done"), summaryRun("done")}
	err := Summary(&got, task, runs, nil, []RunTokens{{Input: 1}}, "", nil)
	if err == nil {
		t.Fatalf("Summary with 1 token entry for 2 runs succeeded:\n%s", got.String())
	}
}

// TestSummaryPrintsTheSeatBeforeTheHarness checks the run line names the seat
// first, and that a run recorded under an older role prints that stored role.
func TestSummaryPrintsTheSeatBeforeTheHarness(t *testing.T) {
	task := ledger.Task{ID: "T-1", Title: "Seat", Tier: "one-shot", Status: "done"}
	writer := summaryRun("done")
	writer.Role = "code-writer"
	old := summaryRun("done")
	old.Role = "worker"
	var b bytes.Buffer
	if err := Summary(&b, task, []ledger.Run{writer, old}, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- code-writer pi / model-a: 3s (done)\n", "- worker pi / model-a: 3s (done)\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("summary lacks %q:\n%s", want, b.String())
		}
	}
}

// TestRoleIsolationWorkerNotSeenByReviewer proves a role-tagged report is
// invisible to a wait of the other role in both directions.
func TestRoleIsolationWorkerNotSeenByReviewer(t *testing.T) {
	dir := t.TempDir()
	// Worker report filed first
	if err := Write(dir, "T-1", "", "worker report"); err != nil {
		t.Fatal(err)
	}
	// Reviewer wait must not see the worker report
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Wait(ctx, dir, "T-1", "reviewer", time.Millisecond)
	if err == nil {
		t.Fatal("reviewer wait saw worker report")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("reviewer wait error = %v, want DeadlineExceeded", err)
	}
	// Worker report still on disk, unconsumed
	if err := Write(dir, "T-1", "", "second worker report"); err != nil {
		t.Fatal(err)
	}
	got, err := Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil || got != "second worker report" {
		t.Fatalf("worker wait = %q, %v, want second worker report", got, err)
	}
	// Now the older worker report
	got, err = Wait(context.Background(), dir, "T-1", "", time.Millisecond)
	if err != nil || got != "worker report" {
		t.Fatalf("worker wait = %q, %v, want worker report", got, err)
	}
}

// TestRoleIsolationReviewerNotSeenByWorker proves a reviewer report is
// invisible to a worker wait.
func TestRoleIsolationReviewerNotSeenByWorker(t *testing.T) {
	dir := t.TempDir()
	// Reviewer report filed first
	if err := Write(dir, "T-1", "reviewer", "reviewer verdict"); err != nil {
		t.Fatal(err)
	}
	// Worker wait must not see the reviewer report
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := Wait(ctx, dir, "T-1", "", time.Millisecond)
	if err == nil {
		t.Fatal("worker wait saw reviewer report")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("worker wait error = %v, want DeadlineExceeded", err)
	}
	// Reviewer report still on disk, unconsumed
	got, err := Wait(context.Background(), dir, "T-1", "reviewer", time.Millisecond)
	if err != nil || got != "reviewer verdict" {
		t.Fatalf("reviewer wait = %q, %v, want reviewer verdict", got, err)
	}
}

// TestRoleNewestFirstWithinRole proves ordering within a role is "newest first".
func TestRoleNewestFirstWithinRole(t *testing.T) {
	dir := t.TempDir()
	if err := Write(dir, "T-1", "reviewer", "older reviewer"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err := Write(dir, "T-1", "reviewer", "newer reviewer"); err != nil {
		t.Fatal(err)
	}
	got, err := Wait(context.Background(), dir, "T-1", "reviewer", time.Millisecond)
	if err != nil || got != "newer reviewer" {
		t.Fatalf("reviewer wait = %q, %v, want newer reviewer", got, err)
	}
	got, err = Wait(context.Background(), dir, "T-1", "reviewer", time.Millisecond)
	if err != nil || got != "older reviewer" {
		t.Fatalf("reviewer wait = %q, %v, want older reviewer", got, err)
	}
}

// TestConcurrentWritersDifferentRoles proves a concurrent writer of the
// other role does not disturb a wait.
func TestConcurrentWritersDifferentRoles(t *testing.T) {
	dir := t.TempDir()
	// File worker report
	if err := Write(dir, "T-1", "", "worker"); err != nil {
		t.Fatal(err)
	}
	// Start reviewer wait in background
	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		got, err := Wait(ctx, dir, "T-1", "reviewer", time.Millisecond)
		if err == nil {
			t.Errorf("reviewer wait saw report = %q", got)
		}
	}()
	// While reviewer waits, file more worker reports
	for i := 0; i < 5; i++ {
		time.Sleep(10 * time.Millisecond)
		if err := Write(dir, "T-1", "", fmt.Sprintf("worker %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	<-done
	// Reviewer report arrives and is consumed
	if err := Write(dir, "T-1", "reviewer", "reviewer verdict"); err != nil {
		t.Fatal(err)
	}
	got, err := Wait(context.Background(), dir, "T-1", "reviewer", time.Millisecond)
	if err != nil || got != "reviewer verdict" {
		t.Fatalf("reviewer wait = %q, %v", got, err)
	}
	// All worker reports still on disk
	for i := 0; i < 5; i++ {
		want := fmt.Sprintf("worker %d", 4-i)
		got, err := Wait(context.Background(), dir, "T-1", "", time.Millisecond)
		if err != nil || got != want {
			t.Fatalf("worker wait %d = %q, %v, want %q", i, got, err, want)
		}
	}
}
