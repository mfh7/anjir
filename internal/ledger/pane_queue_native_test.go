package ledger

import (
	"path/filepath"
	"testing"
	"time"
)

// nativeLedger opens a ledger with one queued message and returns it with the
// message id.
func nativeLedger(t *testing.T) (*Ledger, int64) {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if err := l.EnqueuePaneMessage("p1", "manager", "first", now); err != nil {
		t.Fatal(err)
	}
	msgs, err := l.PendingPaneMessages("p1")
	if err != nil || len(msgs) != 1 {
		t.Fatalf("PendingPaneMessages = %v, %v", msgs, err)
	}
	return l, msgs[0].ID
}

// TestPaneMessageNativeClaimIsReservedOnce: the first reservation wins and a
// second one writes nothing, so an attempt is never overwritten.
func TestPaneMessageNativeClaimIsReservedOnce(t *testing.T) {
	l, id := nativeLedger(t)
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	ok, err := l.ClaimPaneMessageNative(id, "/s/a.jsonl", "id-a", now)
	if err != nil || !ok {
		t.Fatalf("ClaimPaneMessageNative = %v, %v; want the reservation", ok, err)
	}
	ok, err = l.ClaimPaneMessageNative(id, "/s/b.jsonl", "id-b", now)
	if err != nil || ok {
		t.Fatalf("second ClaimPaneMessageNative = %v, %v; want no overwrite", ok, err)
	}
	rec, found, err := l.PaneMessageNativeClaim(id)
	if err != nil || !found {
		t.Fatalf("PaneMessageNativeClaim = %+v, %v, %v", rec, found, err)
	}
	if rec.Session != "/s/a.jsonl" || rec.DeliveryID != "id-a" || rec.Sent {
		t.Fatalf("record = %+v, want the first attempt, unconfirmed", rec)
	}
}

// TestPaneMessageNativeSentNeedsARecord: a mark cannot invent an attempt.
func TestPaneMessageNativeSentNeedsARecord(t *testing.T) {
	l, id := nativeLedger(t)
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if err := l.MarkPaneMessageNativeSent(id, "/s/a.jsonl", "id-a", now); err == nil {
		t.Fatal("MarkPaneMessageNativeSent without a record must fail")
	}
	if _, err := l.ClaimPaneMessageNative(id, "/s/a.jsonl", "id-a", now); err != nil {
		t.Fatal(err)
	}
	if err := l.MarkPaneMessageNativeSent(id, "/s/a.jsonl", "id-a", now); err != nil {
		t.Fatalf("MarkPaneMessageNativeSent: %v", err)
	}
	rec, found, err := l.PaneMessageNativeClaim(id)
	if err != nil || !found || !rec.Sent {
		t.Fatalf("record = %+v, %v, %v; want it sent", rec, found, err)
	}
}

// TestPaneMessageNativeDeliveredDropsTheRecord: the mark and the record go in
// one step, so a crash cannot leave one without the other.
func TestPaneMessageNativeDeliveredDropsTheRecord(t *testing.T) {
	l, id := nativeLedger(t)
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if _, err := l.ClaimPaneMessageNative(id, "/s/a.jsonl", "id-a", now); err != nil {
		t.Fatal(err)
	}
	if err := l.MarkPaneMessageNativeDelivered(id, now); err != nil {
		t.Fatalf("MarkPaneMessageNativeDelivered: %v", err)
	}
	if n, err := l.PendingPaneCount("p1"); err != nil || n != 0 {
		t.Errorf("pending = %d, %v; want the row delivered", n, err)
	}
	if _, found, err := l.PaneMessageNativeClaim(id); err != nil || found {
		t.Errorf("record found = %v, %v; want it dropped", found, err)
	}
	if err := l.MarkPaneMessageNativeDelivered(id, now); err == nil {
		t.Error("a second mark of the same row must fail")
	}
}

// TestPaneMessageNativeRelease: a safe pre-send failure releases the record and
// a release without one is not an error.
func TestPaneMessageNativeRelease(t *testing.T) {
	l, id := nativeLedger(t)
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	if _, err := l.ClaimPaneMessageNative(id, "/s/a.jsonl", "id-a", now); err != nil {
		t.Fatal(err)
	}
	if err := l.ReleasePaneMessageNative(id); err != nil {
		t.Fatalf("ReleasePaneMessageNative: %v", err)
	}
	if _, found, err := l.PaneMessageNativeClaim(id); err != nil || found {
		t.Errorf("record found = %v, %v; want it released", found, err)
	}
	if err := l.ReleasePaneMessageNative(id); err != nil {
		t.Errorf("a second release = %v, want no error", err)
	}
	if n, _ := l.PendingPaneCount("p1"); n != 1 {
		t.Errorf("pending = %d, want the row kept", n)
	}
}

// TestPaneMessageNativeRefusesEmptyIdentity: an empty id, session or delivery id
// fails closed instead of writing a record nobody can name.
func TestPaneMessageNativeRefusesEmptyIdentity(t *testing.T) {
	l, id := nativeLedger(t)
	now := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		id      int64
		session string
		deliver string
	}{
		{"empty id", 0, "/s/a.jsonl", "id-a"},
		{"empty session", id, "", "id-a"},
		{"empty delivery id", id, "/s/a.jsonl", ""},
	} {
		if _, err := l.ClaimPaneMessageNative(tc.id, tc.session, tc.deliver, now); err == nil {
			t.Errorf("%s: ClaimPaneMessageNative must fail", tc.name)
		}
	}
	if _, _, err := l.PaneMessageNativeClaim(0); err == nil {
		t.Error("PaneMessageNativeClaim(0) must fail")
	}
	if err := l.ReleasePaneMessageNative(0); err == nil {
		t.Error("ReleasePaneMessageNative(0) must fail")
	}
}

// TestPaneMessageNativeCorruptRecordFailsClosed: a record that cannot be read is
// an error, never an absent attempt.
func TestPaneMessageNativeCorruptRecordFailsClosed(t *testing.T) {
	l, id := nativeLedger(t)
	if err := l.SetSetting(paneNativeKey(id), "not json"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := l.PaneMessageNativeClaim(id); err == nil || found {
		t.Fatalf("PaneMessageNativeClaim = %v, %v; want an error", found, err)
	}
}
