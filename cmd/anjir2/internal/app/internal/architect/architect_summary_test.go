package architect

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// summaryFixture is a ledger with the pane set, the cursor at 0 and the
// summary start at 0, so every task that ends is summarized. HOME and the
// Claude config folder point into temp directories.
func summaryFixture(t *testing.T) *ledger.Ledger {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	l := openTestLedger(t)
	for k, v := range map[string]string{PaneKey: "architect-pane", CursorKey: "0", summaryAfterKey: "0"} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func newTask(t *testing.T, l *ledger.Ledger, title, tier string) string {
	t.Helper()
	id, err := l.NewTask(title, tier, "")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func setStatus(t *testing.T, l *ledger.Ledger, id, status string) {
	t.Helper()
	if err := l.SetStatus(id, status); err != nil {
		t.Fatal(err)
	}
}

func feed(t *testing.T, send Notifier, l *ledger.Ledger, owner string) int {
	t.Helper()
	n, err := Feed(context.Background(), send, l, owner)
	if err != nil {
		t.Fatalf("Feed(%s): %v", owner, err)
	}
	return n
}

func cursorOf(t *testing.T, l *ledger.Ledger) int64 {
	t.Helper()
	v, ok, err := l.Setting(CursorKey)
	if err != nil || !ok {
		t.Fatalf("cursor = %q, %v, %v", v, ok, err)
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestFeedSendsNoEventAsItself: events of every kind send nothing, and the
// cursor still moves to the newest event.
func TestFeedSendsNoEventAsItself(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "work", "one-shot")
	for _, kind := range []string{"tier", "dispatch", "report", "verdict", "merge", "escalate", "close", "api-block", "api-clear"} {
		if err := l.AddEvent(id, kind, kind+" line"); err != nil {
			t.Fatal(err)
		}
	}
	_ = l.AddEvent(id, "test", "fail: boom")
	_ = l.AddEvent(id, "watchdog", "nudge w8:p2 you went idle")

	fake := &fakePaneSender{}
	if n := feed(t, fake, l, "a"); n != 0 || len(fake.calls) != 0 {
		t.Fatalf("sent %d summaries, calls = %v; want none", n, fake.calls)
	}
	maxID, _ := l.MaxEventID()
	if got := cursorOf(t, l); got != maxID {
		t.Errorf("cursor = %d, want %d", got, maxID)
	}
}

// TestFeedDoneTaskSendsOneSummary: a done task sends id, title, tier, landed,
// the merge line and the last verdict line, flattened.
func TestFeedDoneTaskSendsOneSummary(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "add login", "reviewed")
	_ = l.AddEvent(id, "verdict", "VERDICT: blocking\nold")
	_ = l.AddEvent(id, "verdict", "VERDICT: ok\nno findings")
	_ = l.AddEvent(id, "merge", `landed t/1 into main as "add login"`)
	setStatus(t, l, id, "done")

	fake := &fakePaneSender{}
	if n := feed(t, fake, l, "a"); n != 1 || len(fake.calls) != 1 {
		t.Fatalf("sent %d, calls = %v; want 1", n, fake.calls)
	}
	want := `T-1 add login | tier reviewed | landed | landed t/1 into main as "add login" | VERDICT: ok no findings`
	if fake.calls[0].text != want || fake.calls[0].pane != "architect-pane" {
		t.Errorf("call = %+v, want %q", fake.calls[0], want)
	}
	if n := feed(t, fake, l, "a"); n != 0 || len(fake.calls) != 1 {
		t.Errorf("second pass sent again: %v", fake.calls)
	}
}

// TestFeedStoppedSendsOnceAcrossProcesses: a stopped task is told once, by a
// second pass and by a second process over the same ledger alike, and says
// there was no verdict.
func TestFeedStoppedSendsOnceAcrossProcesses(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "fix", "one-shot")
	_ = l.AddEvent(id, "escalate", "stopped: tests fail")
	setStatus(t, l, id, "stopped")

	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	feed(t, fake, l, "a")
	feed(t, fake, l, "other-process")
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want one", fake.calls)
	}
	want := "T-1 fix | tier one-shot | stopped | no commit | no review verdict"
	if fake.calls[0].text != want {
		t.Errorf("text = %q, want %q", fake.calls[0].text, want)
	}
}

// TestFeedStoppedThenClosedSendsNothingMore: one summary per ticket.
func TestFeedStoppedThenClosedSendsNothingMore(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "fix", "one-shot")
	setStatus(t, l, id, "stopped")
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if err := l.CloseTask(id, "gave up"); err != nil {
		t.Fatal(err)
	}
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 || !strings.Contains(fake.calls[0].text, "| stopped |") {
		t.Fatalf("calls = %v, want the one stopped summary", fake.calls)
	}
}

// TestFeedClosedWhileOpenSendsClosed: a task closed while open sends one closed.
func TestFeedClosedWhileOpenSendsClosed(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "idea", "one-shot")
	if err := l.CloseTask(id, "not needed"); err != nil {
		t.Fatal(err)
	}
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 || fake.calls[0].text != "T-1 idea | tier one-shot | closed | no commit | no review verdict" {
		t.Fatalf("calls = %v", fake.calls)
	}
}

// TestFeedEscalateOfRunningTaskIsNotAnEnd: the watchdog writes escalate for a
// task that still runs; nothing is sent until the task lands.
func TestFeedEscalateOfRunningTaskIsNotAnEnd(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "slow", "one-shot")
	setStatus(t, l, id, "working")
	_ = l.AddEvent(id, "escalate", "stalled 30 minutes")
	_ = l.AddEvent(id, "escalate", "stalled 60 minutes")
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 0 {
		t.Fatalf("calls = %v, want none for a running task", fake.calls)
	}
	_ = l.AddEvent(id, "merge", "landed b into main as \"slow\"")
	setStatus(t, l, id, "done")
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 || !strings.Contains(fake.calls[0].text, "| landed |") {
		t.Fatalf("calls = %v, want one landed", fake.calls)
	}
}

// TestFeedTimingGap: the merge event is written first and the status on a
// later pass; exactly one summary results.
func TestFeedTimingGap(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "gap", "one-shot")
	setStatus(t, l, id, "working")
	_ = l.AddEvent(id, "merge", "landed b into main as \"gap\"")
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 0 {
		t.Fatalf("sent before the status was set: %v", fake.calls)
	}
	setStatus(t, l, id, "done")
	feed(t, fake, l, "a")
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want one", fake.calls)
	}
}

// TestFeedFirstStartSendsNothingForOlderTasks: the first pass stores the
// highest task number and sends nothing for it or any older task.
func TestFeedFirstStartSendsNothingForOlderTasks(t *testing.T) {
	l := summaryFixture(t)
	if err := l.DeleteSetting(summaryAfterKey); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"old1", "old2"} {
		setStatus(t, l, newTask(t, l, title, "one-shot"), "done")
	}
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if v, ok, _ := l.Setting(summaryAfterKey); !ok || v != "2" {
		t.Fatalf("%s = %q, %v; want 2", summaryAfterKey, v, ok)
	}
	setStatus(t, l, newTask(t, l, "new", "one-shot"), "done")
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 || !strings.HasPrefix(fake.calls[0].text, "T-3 new |") {
		t.Fatalf("calls = %v, want only T-3", fake.calls)
	}
}

// blockingSender blocks in Notify until its context is done, and counts calls.
type blockingSender struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
}

func (b *blockingSender) Notify(ctx context.Context, _, _ string) error {
	b.mu.Lock()
	b.calls++
	first := b.calls == 1
	b.mu.Unlock()
	if first {
		close(b.entered)
	}
	<-ctx.Done()
	return ctx.Err()
}

// TestFeedHungSendNeverDuplicates: a send that outlives its bound keeps the
// marker "sending", writes one warning, and no other feed process sends the
// summary during or after the hang.
func TestFeedHungSendNeverDuplicates(t *testing.T) {
	saved := summarySendTimeout
	summarySendTimeout = 300 * time.Millisecond
	t.Cleanup(func() { summarySendTimeout = saved })

	l := summaryFixture(t)
	id := newTask(t, l, "hang", "one-shot")
	setStatus(t, l, id, "stopped")

	hung := &blockingSender{entered: make(chan struct{})}
	done := make(chan error, 1)
	go func() {
		_, err := Feed(context.Background(), hung, l, "first")
		done <- err
	}()
	<-hung.entered

	second := &fakePaneSender{}
	feed(t, second, l, "second") // during the hang: the claim is held
	if err := <-done; err == nil {
		t.Fatal("hung Feed returned nil, want the timeout error")
	}
	feed(t, second, l, "second") // after it: the marker holds
	feed(t, second, l, "third")

	if len(second.calls) != 0 || hung.calls != 1 {
		t.Fatalf("second process sent %v, hung sender calls = %d; want 0 and 1", second.calls, hung.calls)
	}
	if v, _, _ := l.Setting(summaryKeyPrefix + id); v != "sending" {
		t.Errorf("marker = %q, want sending", v)
	}
	events, _ := l.Events(id)
	warnings := 0
	for _, e := range events {
		if e.Kind == "watchdog" && strings.Contains(e.Line, id) {
			warnings++
		}
	}
	if warnings != 1 {
		t.Errorf("warning lines = %d, want 1", warnings)
	}
}

// TestFeedClearSendErrorRetries: a clear error clears the marker and keeps the
// cursor; the next pass sends exactly one.
func TestFeedClearSendErrorRetries(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "retry", "one-shot")
	_ = l.AddEvent(id, "report", "r")
	setStatus(t, l, id, "done")

	fail := &fakePaneSender{notifyFunc: func(context.Context, string, string) error { return errors.New("pane busy") }}
	if _, err := Feed(context.Background(), fail, l, "a"); err == nil {
		t.Fatal("Feed: want the send error")
	}
	if _, ok, _ := l.Setting(summaryKeyPrefix + id); ok {
		t.Error("marker kept after a clear error")
	}
	if got := cursorOf(t, l); got != 0 {
		t.Errorf("cursor = %d after a failed send, want 0", got)
	}
	ok := &fakePaneSender{}
	feed(t, ok, l, "a")
	feed(t, ok, l, "a")
	if len(ok.calls) != 1 {
		t.Fatalf("calls = %v, want exactly one", ok.calls)
	}
}

// TestFeedSummaryFitsInTheCut: a long title gives one message within the whole-summary cut.
func TestFeedSummaryFitsIn600Runes(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, strings.Repeat("é", 900), "one-shot")
	_ = l.AddEvent(id, "merge", strings.Repeat("m", 500))
	_ = l.AddEvent(id, "verdict", strings.Repeat("v", 500))
	setStatus(t, l, id, "done")
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 1 || utf8Len(fake.calls[0].text) > summaryMaxRunes || !strings.HasSuffix(fake.calls[0].text, " | "+strings.Repeat("v", 200)) {
		t.Fatalf("calls = %v; want one message within %d runes ending with the findings", fake.calls, summaryMaxRunes)
	}
}

// TestFeedMergeAndVerdictLinesAreCut: the merge line is cut to 120 runes and
// the verdict line to 200.
func TestFeedMergeAndVerdictLinesAreCut(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "t", "one-shot")
	_ = l.AddEvent(id, "merge", strings.Repeat("m", 300))
	_ = l.AddEvent(id, "verdict", strings.Repeat("v", 300))
	setStatus(t, l, id, "done")
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	want := "T-1 t | tier one-shot | landed | " + strings.Repeat("m", 120) + " | " + strings.Repeat("v", 200)
	if len(fake.calls) != 1 || fake.calls[0].text != want {
		t.Fatalf("calls = %v", fake.calls)
	}
}

func utf8Len(s string) int { return len([]rune(s)) }

// TestFeedLockHeldByAnotherSendsNothing: a summary whose reservation another
// process holds is not sent, even when the marker reads empty (the process
// that held the old feed claim woke up late).
func TestFeedLockHeldByAnotherSendsNothing(t *testing.T) {
	l := summaryFixture(t)
	id := newTask(t, l, "late", "one-shot")
	setStatus(t, l, id, "done")
	if won, err := l.Claim(summaryKeyPrefix+id+summaryLockSuffix, "other", summaryLockTTL); err != nil || !won {
		t.Fatalf("lock: %v, %v", won, err)
	}
	fake := &fakePaneSender{}
	feed(t, fake, l, "a")
	if len(fake.calls) != 0 {
		t.Fatalf("calls = %v, want none", fake.calls)
	}
}
