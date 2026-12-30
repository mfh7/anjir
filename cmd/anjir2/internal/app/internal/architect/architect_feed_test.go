package architect

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakePaneSender is a test double that records Notify calls and can be told to fail.
type fakePaneSender struct {
	notifyFunc func(ctx context.Context, pane, text string) error
	calls      []call
}
type call struct {
	pane string
	text string
}

func (f *fakePaneSender) Notify(ctx context.Context, pane, text string) error {
	f.calls = append(f.calls, call{pane: pane, text: text})
	if f.notifyFunc != nil {
		return f.notifyFunc(ctx, pane, text)
	}
	return nil
}

func (f *fakePaneSender) reset() {
	f.calls = nil
}

// openTestLedger opens a fresh ledger in a temporary directory for app tests.
func openTestLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	l, err := ledger.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestFeedArchitectNoPaneSetting: no pane setting pushes nothing and leaves the cursor unset.
func TestFeedArchitectNoPaneSetting(t *testing.T) {
	l := openTestLedger(t)

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none", fake.calls)
	}

	// Cursor should be unset
	if _, ok, err := l.Setting(CursorKey); err != nil || ok {
		t.Errorf("cursor = %v, %v, want unset", ok, err)
	}
}

// TestFeedArchitectFirstUse: first use sets the cursor to the current max id and pushes nothing.
func TestFeedArchitectFirstUse(t *testing.T) {
	l := openTestLedger(t)

	// Add some events
	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "first report")
	_ = l.AddEvent(id, "merge", "merged")
	_ = l.AddEvent(id, "test", "pass")

	// Set the pane
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0 on first use", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none on first use", fake.calls)
	}

	// Cursor should be set to max event id (3)
	cursorStr, ok, err := l.Setting(CursorKey)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("cursor not set")
	}
	cursor, err := strconv.ParseInt(cursorStr, 10, 64)
	if err != nil {
		t.Fatalf("cursor is not a number: %v", err)
	}
	if cursor != 3 {
		t.Errorf("cursor = %d, want 3", cursor)
	}
}

// TestFeedArchitectClaimHeldByAnother: a claim held by another owner makes the call return 0, nil without reading events.
func TestFeedArchitectClaimHeldByAnother(t *testing.T) {
	l := openTestLedger(t)

	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "report")
	if err := l.SetSetting(CursorKey, "0"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	// Another owner holds the claim with a long TTL
	if won, err := l.Claim(claimKey, "other-owner", 10*time.Second); err != nil || !won {
		t.Fatalf("claim: %v, %v", won, err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
	if len(fake.calls) != 0 {
		t.Errorf("calls = %v, want none", fake.calls)
	}
}

// TestFeedArchitectCursorInvalid: a cursor that is not a number is an error.
func TestFeedArchitectCursorInvalid(t *testing.T) {
	l := openTestLedger(t)

	if err := l.SetSetting(CursorKey, "not-a-number"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	_, err := Feed(context.Background(), fake, l, "test-owner")
	if err == nil {
		t.Fatal("Feed: expected error for invalid cursor, got nil")
	}
}

// TestFeedArchitectEmptyPane: an empty pane setting returns 0, nil.
func TestFeedArchitectEmptyPane(t *testing.T) {
	l := openTestLedger(t)

	if err := l.SetSetting(PaneKey, ""); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	count, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}

// TestFeedArchitectReleasesClaimOnSuccess: the claim is released after successful feed.
func TestFeedArchitectReleasesClaimOnSuccess(t *testing.T) {
	l := openTestLedger(t)

	id, _ := l.NewTask("task", "one-shot", "")
	_ = l.AddEvent(id, "report", "report")
	if err := l.SetSetting(CursorKey, "0"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(PaneKey, "architect-pane"); err != nil {
		t.Fatal(err)
	}

	fake := &fakePaneSender{}
	_, err := Feed(context.Background(), fake, l, "test-owner")
	if err != nil {
		t.Fatalf("Feed: %v", err)
	}

	// Claim should be released, so another owner can take it
	if won, err := l.Claim(claimKey, "new-owner", 10); err != nil || !won {
		t.Errorf("claim after success = %v, %v, want true", won, err)
	}
}
