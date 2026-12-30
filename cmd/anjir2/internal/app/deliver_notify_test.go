package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/seathold"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// feedFixture returns a repository whose ledger has an architect pane and one
// ended task that has no summary yet.
func feedFixture(t *testing.T) (string, *ledger.Ledger) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	for k, v := range map[string]string{architectPaneKey: "arch-pane", "architect.summary.after": "0", "architect.cursor": "0"} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	id, err := l.NewTask(strings.Repeat("long title ", 100), "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatal(err)
	}
	return repo, l
}

// The feed's one summary goes through Deliver once: one file, one pointer line.
func TestFeedSummaryGoesThroughDeliverOnce(t *testing.T) {
	repo, l := feedFixture(t)
	fake := &fakeSayPanes{}
	n, err := architect.Feed(context.Background(), architectSender(repo, fake, l), l, "test")
	if err != nil || n != 1 {
		t.Fatalf("Feed = %d, %v; want one summary", n, err)
	}
	path := onePointer(t, fake, "arch-pane", "anjir2: message, read ")
	if got := readFile(t, path); !strings.HasPrefix(got, "T-1 long title") || !strings.Contains(got, "| landed |") {
		t.Errorf("summary file = %q", got)
	}
	if v, _, _ := l.Setting("architect.summary.T-1"); v != "sent" {
		t.Errorf("marker = %q, want sent", v)
	}
	// A second pass sends nothing more.
	if n, err := architect.Feed(context.Background(), architectSender(repo, fake, l), l, "test"); err != nil || n != 0 || len(fake.notified) != 1 {
		t.Errorf("second Feed = %d, %v, sends %d; want none", n, err, len(fake.notified))
	}
}

// A clear failure leaves the summary unmarked so the next pass retries; a
// timed-out delivery keeps the sending marker and is never resent.
func TestFeedSummaryMarkerFollowsTheDeliverError(t *testing.T) {
	repo, l := feedFixture(t)
	fake := &fakeSayPanes{sendErr: errors.New("herdr refused")}
	if _, err := architect.Feed(context.Background(), architectSender(repo, fake, l), l, "test"); err == nil {
		t.Fatal("want the send error")
	}
	if v, _, _ := l.Setting("architect.summary.T-1"); v == "sending" || v == "sent" {
		t.Errorf("marker = %q after a clear failure, want none", v)
	}

	fake.sendErr = fmt.Errorf("herdr: %w", context.DeadlineExceeded)
	if _, err := architect.Feed(context.Background(), architectSender(repo, fake, l), l, "test"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Feed error = %v, want the deadline error", err)
	}
	if v, _, _ := l.Setting("architect.summary.T-1"); v != "sending" {
		t.Errorf("marker = %q after a timeout, want sending", v)
	}
	sends := len(fake.notified)
	time.Sleep(10 * time.Millisecond)
	if _, err := architect.Feed(context.Background(), architectSender(repo, fake, l), l, "test"); err != nil || len(fake.notified) != sends {
		t.Errorf("a timed-out summary was sent again: %v, %d sends", err, len(fake.notified)-sends)
	}
}

// The open-decision line goes through Deliver: one file for the question, one
// pointer line; the socket settings are read from the ledger.
func TestOpenDecisionLineGoesThroughDeliver(t *testing.T) {
	repo, _ := feedFixture(t)
	fake := &fakeSayPanes{}
	sn, ok := decisionNotifier(New(Opts{}), repo, mustLedger(t, repo)).(seatNotifier)
	if !ok || sn.seat != "architect" {
		t.Fatalf("decisionNotifier = %T, want the architect seatNotifier", sn)
	}
	sn.panes = fake
	if err := sn.Notify(context.Background(), "arch-pane", "decision D-1 open: q?"); err != nil {
		t.Fatal(err)
	}
	path := onePointer(t, fake, "arch-pane", "anjir2: message, read ")
	if got := readFile(t, path); got != "decision D-1 open: q?\n" {
		t.Errorf("file = %q", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "inbox", "architect")); err != nil {
		t.Error(err)
	}
}

func mustLedger(t *testing.T, repo string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// The feed's Notify to a seat being refreshed writes no socket byte: the whole
// message goes to the inbox and the pointer line is queued (Result.Held).
func TestNotifierHeldQueues(t *testing.T) {
	repo, l := feedFixture(t)
	sock, received := listenFake(t)
	for k, v := range map[string]string{
		"architect.socket":             sock,
		"architect.socket-pane":        "arch-pane",
		"architect.socket-session":     "sess-a",
		seathold.StateKey("architect"): seathold.StateWrapRequested,
		seathold.SinceKey("architect"): time.Now().UTC().Format(time.RFC3339Nano),
	} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	session := herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "sess-a"}
	fake := &fakeSayPanes{session: session, result: herdr.QueuedHold}
	sn := seatNotifier{repo: repo, seat: "architect", panes: fake, settings: l}
	if err := sn.Notify(context.Background(), "arch-pane", "hello"); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if got := received(); got != "" {
		t.Errorf("the socket received %q, want nothing while the seat is refreshed", got)
	}
	path := onePointer(t, fake, "arch-pane", "anjir2: message, read ")
	if got := readFile(t, path); got != "hello\n" {
		t.Errorf("file = %q", got)
	}

	inbox, err := inboxDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	tgt, err := deliver.TargetFor(l, repo, "architect", "arch-pane", inbox, time.Now())
	if err != nil || !tgt.Hold {
		t.Fatalf("TargetFor = %+v, %v; want Hold true", tgt, err)
	}
	res, err := deliver.Deliver(context.Background(), fake, tgt, "", "hello")
	if err != nil || !res.Held {
		t.Fatalf("Deliver = %+v, %v; want Held true", res, err)
	}
}

// The refresher's notifier delivers to the seat each call names: one inbox
// file under that seat and one pointer line in its pane.
func TestRefreshNotifierGoesThroughDeliver(t *testing.T) {
	repo, l := feedFixture(t)
	fake := &fakeSayPanes{}
	n := seatNotifiers{repo: repo, panes: fake, settings: l}
	if err := n.Notify(context.Background(), "manager", "mgr-pane", "not measured"); err != nil {
		t.Fatal(err)
	}
	path := onePointer(t, fake, "mgr-pane", "anjir2: message, read ")
	if got := readFile(t, path); got != "not measured\n" {
		t.Errorf("file = %q", got)
	}
	inbox, err := inboxDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filepath.Dir(path), filepath.Join(inbox, "manager"); got != want {
		t.Errorf("inbox folder = %s, want %s", got, want)
	}
}

// The refresher's claimer stores a setting only when it is absent.
func TestRefreshClaimIsInsertIfAbsent(t *testing.T) {
	_, l := feedFixture(t)
	claim := settingClaimer(l)
	for i, want := range []bool{true, false} {
		won, err := claim("refresh.unmeasured.k", fmt.Sprintf("v%d", i))
		if err != nil || won != want {
			t.Fatalf("claim %d = %v, %v, want %v", i, won, err, want)
		}
	}
	if v, ok, err := l.Setting("refresh.unmeasured.k"); err != nil || !ok || v != "v0" {
		t.Fatalf("setting = %q, %v, %v, want the first value", v, ok, err)
	}
}
