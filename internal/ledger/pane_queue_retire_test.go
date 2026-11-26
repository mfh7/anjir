package ledger

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// retireLedger opens a ledger with n queued messages on pane "p" and returns it
// with their ids, oldest first.
func retireLedger(t *testing.T, n int) (*Ledger, []int64) {
	t.Helper()
	l, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i := range n {
		if err := l.EnqueuePaneMessage("p", "manager", fmt.Sprintf("message %d", i+1), t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatalf("enqueue %d: %v", i+1, err)
		}
	}
	msgs, err := l.PendingPaneMessages("p")
	if err != nil || len(msgs) != n {
		t.Fatalf("pending after enqueue = %d messages, %v; want %d", len(msgs), err, n)
	}
	ids := make([]int64, len(msgs))
	for i, m := range msgs {
		ids[i] = m.ID
	}
	return l, ids
}

// paneQueueRows reads every pane_queue row as text, for a comparison of the
// rows before and after a retire.
func paneQueueRows(t *testing.T, l *Ledger) []string {
	t.Helper()
	rows, err := l.db.Query(
		`SELECT id, pane, seat, text, queued_at, IFNULL(delivered_at, '') FROM pane_queue ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id, pane, seat, text, queued, delivered string
		if err := rows.Scan(&id, &pane, &seat, &text, &queued, &delivered); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join([]string{id, pane, seat, text, queued, delivered}, "\x00"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// retiredRecord reads the retirement record of message id.
func retiredRecord(t *testing.T, l *Ledger, id int64) (paneRetiredRecord, bool) {
	t.Helper()
	value, ok, err := l.Setting(paneRetiredKey(id))
	if err != nil {
		t.Fatalf("read the retirement record of %d: %v", id, err)
	}
	if !ok {
		return paneRetiredRecord{}, false
	}
	var rec paneRetiredRecord
	if err := json.Unmarshal([]byte(value), &rec); err != nil {
		t.Fatalf("retirement record of %d is not JSON: %v", id, err)
	}
	return rec, true
}

// TestRetirePaneMessages: a delivered row and a row retired earlier keep what
// they have, the pending rows of the range get the record of this call, and no
// pane_queue row changes.
func TestRetirePaneMessages(t *testing.T) {
	l, ids := retireLedger(t, 5)
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	if err := l.MarkPaneMessageDelivered(ids[1], at); err != nil {
		t.Fatalf("mark row 2 delivered: %v", err)
	}
	if _, _, err := l.RetirePaneMessages(ids[3], ids[3], "first reason", "D-1", at, false); err != nil {
		t.Fatalf("first retire of row 4: %v", err)
	}
	first, ok := retiredRecord(t, l, ids[3])
	if !ok {
		t.Fatal("row 4 has no retirement record after its first retire")
	}
	before := paneQueueRows(t, l)

	rows, n, err := l.RetirePaneMessages(ids[0], ids[4], "stale after restart", "D-955", at.Add(time.Hour), false)
	if err != nil {
		t.Fatalf("RetirePaneMessages: %v", err)
	}
	if n != 3 {
		t.Errorf("count = %d, want 3 (rows 1, 3 and 5)", n)
	}
	wantStates := []string{"retired", "delivered", "retired", "retired", "retired"}
	if len(rows) != len(wantStates) {
		t.Fatalf("got %d rows, want %d: %+v", len(rows), len(wantStates), rows)
	}
	for i, want := range wantStates {
		if rows[i].ID != ids[i] {
			t.Errorf("row %d has id %d, want %d (oldest first)", i, rows[i].ID, ids[i])
		}
		if rows[i].State != want {
			t.Errorf("row %d state = %q, want %q", rows[i].ID, rows[i].State, want)
		}
	}
	for _, i := range []int{0, 2, 4} {
		rec, ok := retiredRecord(t, l, ids[i])
		if !ok {
			t.Fatalf("row %d has no retirement record", ids[i])
		}
		if rec.Reason != "stale after restart" || rec.Decision != "D-955" {
			t.Errorf("record of row %d = %+v, want the reason and the decision of the call", ids[i], rec)
		}
	}
	if got, _ := retiredRecord(t, l, ids[3]); got != first {
		t.Errorf("record of row 4 = %+v, want its first record %+v", got, first)
	}
	if _, ok := retiredRecord(t, l, ids[1]); ok {
		t.Error("the delivered row 2 has a retirement record")
	}
	if after := paneQueueRows(t, l); !slices.Equal(before, after) {
		t.Errorf("pane_queue changed:\nbefore %q\nafter  %q", before, after)
	}

	// A range without rows lists nothing and writes nothing.
	empty, _, err := l.RetirePaneMessages(ids[4]+100, ids[4]+200, "stale", "D-955", at, false)
	if err != nil || len(empty) != 0 {
		t.Fatalf("retire of a range without rows = %+v, %v; want an empty list", empty, err)
	}
	if after := paneQueueRows(t, l); !slices.Equal(before, after) {
		t.Error("a retire of a range without rows changed pane_queue")
	}
}

// TestRetiredRowsAreNotPending: a retired row is no longer pending, so the
// watchdog never delivers it.
func TestRetiredRowsAreNotPending(t *testing.T) {
	l, ids := retireLedger(t, 3)
	if _, _, err := l.RetirePaneMessages(ids[0], ids[1], "stale", "D-955", time.Now(), false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	msgs, err := l.PendingPaneMessages("p")
	if err != nil {
		t.Fatalf("PendingPaneMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].ID != ids[2] {
		t.Fatalf("pending = %+v, want only row %d", msgs, ids[2])
	}
	if n, err := l.PendingPaneCount("p"); err != nil || n != 1 {
		t.Fatalf("PendingPaneCount = %d, %v; want 1", n, err)
	}
}

// TestRetirePaneMessagesDryRunWritesNothing: a dry run lists the rows as they
// are and leaves the ledger alone.
func TestRetirePaneMessagesDryRunWritesNothing(t *testing.T) {
	l, ids := retireLedger(t, 2)
	before := paneQueueRows(t, l)
	rows, _, err := l.RetirePaneMessages(ids[0], ids[1], "stale", "D-955", time.Now(), true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("dry run listed %d rows, want 2: %+v", len(rows), rows)
	}
	for _, r := range rows {
		if r.State != "pending" {
			t.Errorf("dry run lists row %d as %q, want \"pending\"", r.ID, r.State)
		}
	}
	for _, id := range ids {
		if _, ok := retiredRecord(t, l, id); ok {
			t.Errorf("the dry run wrote a retirement record for row %d", id)
		}
	}
	if after := paneQueueRows(t, l); !slices.Equal(before, after) {
		t.Error("the dry run changed pane_queue")
	}
	if n, err := l.PendingPaneCount("p"); err != nil || n != 2 {
		t.Fatalf("PendingPaneCount after the dry run = %d, %v; want 2", n, err)
	}
}

// TestRetirePaneMessagesRefusals: a bad range or an empty reason or decision is
// refused, and nothing is written.
func TestRetirePaneMessagesRefusals(t *testing.T) {
	l, ids := retireLedger(t, 2)
	now := time.Now()
	cases := []struct {
		name     string
		from, to int64
		reason   string
		decision string
	}{
		{"from below 1", 0, ids[1], "stale", "D-955"},
		{"to below from", ids[1], ids[0], "stale", "D-955"},
		{"empty reason", ids[0], ids[1], "", "D-955"},
		{"empty decision", ids[0], ids[1], "stale", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, _, err := l.RetirePaneMessages(tc.from, tc.to, tc.reason, tc.decision, now, false)
			if err == nil {
				t.Fatalf("retire %d-%d %q %q = %+v, want an error", tc.from, tc.to, tc.reason, tc.decision, rows)
			}
		})
	}
	for _, id := range ids {
		if _, ok := retiredRecord(t, l, id); ok {
			t.Errorf("a refused retire wrote a record for row %d", id)
		}
	}
	if n, err := l.PendingPaneCount("p"); err != nil || n != 2 {
		t.Fatalf("PendingPaneCount = %d, %v; want 2", n, err)
	}
}

// TestRetirePaneMessagesDeliveredWins: a row retired first and delivered later
// reads "delivered", is not pending, and keeps its first record.
func TestRetirePaneMessagesDeliveredWins(t *testing.T) {
	l, ids := retireLedger(t, 1)
	id := ids[0]
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	if _, _, err := l.RetirePaneMessages(id, id, "stale", "D-955", now, false); err != nil {
		t.Fatalf("retire: %v", err)
	}
	first, ok := retiredRecord(t, l, id)
	if !ok {
		t.Fatal("no retirement record after the retire")
	}
	if err := l.MarkPaneMessageDelivered(id, now.Add(time.Minute)); err != nil {
		t.Fatalf("mark delivered after a retire: %v", err)
	}

	rows, _, err := l.RetirePaneMessages(id, id, "second", "D-2", now.Add(time.Hour), true)
	if err != nil {
		t.Fatalf("dry run over the delivered row: %v", err)
	}
	if len(rows) != 1 || rows[0].State != "delivered" {
		t.Fatalf("dry run over the delivered row = %+v, want one row \"delivered\"", rows)
	}
	if msgs, err := l.PendingPaneMessages("p"); err != nil || len(msgs) != 0 {
		t.Fatalf("pending = %+v, %v; want none", msgs, err)
	}
	if n, err := l.PendingPaneCount("p"); err != nil || n != 0 {
		t.Fatalf("PendingPaneCount = %d, %v; want 0", n, err)
	}
	if _, _, err := l.RetirePaneMessages(id, id, "second", "D-2", now.Add(time.Hour), false); err != nil {
		t.Fatalf("second retire: %v", err)
	}
	if got, _ := retiredRecord(t, l, id); got != first {
		t.Errorf("record = %+v, want the first one %+v", got, first)
	}
}

// TestRetirePaneMessagesCountsInserts: the count is the records the call
// inserted, so a second retire of the same row counts 0.
func TestRetirePaneMessagesCountsInserts(t *testing.T) {
	l, ids := retireLedger(t, 1)
	id := ids[0]
	now := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	_, n, err := l.RetirePaneMessages(id, id, "stale", "D-955", now, false)
	if err != nil || n != 1 {
		t.Fatalf("first retire count = %d, %v; want 1", n, err)
	}
	first, ok := retiredRecord(t, l, id)
	if !ok {
		t.Fatal("no retirement record after the first retire")
	}
	_, n, err = l.RetirePaneMessages(id, id, "again", "D-2", now.Add(time.Hour), false)
	if err != nil || n != 0 {
		t.Fatalf("repeat retire count = %d, %v; want 0", n, err)
	}
	if got, _ := retiredRecord(t, l, id); got != first {
		t.Errorf("record = %+v, want the first one %+v", got, first)
	}
	rows, n, err := l.RetirePaneMessages(id, id, "again", "D-2", now.Add(time.Hour), true)
	if err != nil || n != 0 || len(rows) != 1 || rows[0].State != "retired" {
		t.Fatalf("dry run after the retires = %+v, count %d, %v; want one row \"retired\" and count 0", rows, n, err)
	}
}
