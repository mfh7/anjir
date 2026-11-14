package ledger

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// TestPushClaimFinish: a pending push holds its approval, a failed one frees
// it, an ok one keeps it, and a claim on a held approval is refused.
func TestPushClaimFinish(t *testing.T) {
	l := openTestLedger(t)
	sha := strings.Repeat("a", 40)

	if used, err := l.PushUsed(3); err != nil || used {
		t.Fatalf("PushUsed on an empty ledger = %v, %v", used, err)
	}
	first, err := l.ClaimPush(3, sha, "origin", "main")
	if err != nil {
		t.Fatal(err)
	}
	if used, _ := l.PushUsed(3); !used {
		t.Fatal("a pending push does not hold the approval")
	}
	if _, err := l.ClaimPush(3, sha, "origin", "main"); !errors.Is(err, ErrApprovalUsed) {
		t.Fatalf("second claim error = %v, want ErrApprovalUsed", err)
	}
	if err := l.FinishPush(first, false, "no network"); err != nil {
		t.Fatal(err)
	}
	if used, _ := l.PushUsed(3); used {
		t.Fatal("a failed push left the approval used")
	}
	second, err := l.ClaimPush(3, sha, "origin", "main")
	if err != nil {
		t.Fatalf("claim after a failure: %v", err)
	}
	if err := l.FinishPush(second, true, ""); err != nil {
		t.Fatal(err)
	}
	if used, _ := l.PushUsed(3); !used {
		t.Fatal("a successful push did not keep the approval used")
	}
	if _, err := l.ClaimPush(3, sha, "origin", "main"); !errors.Is(err, ErrApprovalUsed) {
		t.Fatalf("claim after success error = %v, want ErrApprovalUsed", err)
	}
	if used, _ := l.PushUsed(4); used {
		t.Fatal("another approval is marked used")
	}

	rows, err := l.Pushes()
	if err != nil || len(rows) != 2 {
		t.Fatalf("Pushes = %+v, %v; want two rows", rows, err)
	}
	if rows[0].State != PushFailed || rows[0].Error != "no network" || rows[1].State != PushOK || rows[1].SHA != sha || rows[1].Time.IsZero() {
		t.Errorf("rows = %+v", rows)
	}
	if _, err := l.ClaimPush(0, sha, "origin", "main"); err == nil {
		t.Error("a claim with no approval was recorded")
	}
}

// TestMigrateToPushesKeepsDecisions: a v6 ledger gets the pushes table and
// keeps its rows, and the read-only open of it still works.
func TestMigrateToPushesKeepsDecisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v6.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Frozen v6: the decisions table as steps v5 and v6 leave it, nothing else
	// the push needs.
	if _, err := raw.Exec(schemaV4Frozen + `;
CREATE TABLE decisions (id INTEGER PRIMARY KEY AUTOINCREMENT, time TEXT NOT NULL, question TEXT NOT NULL, answer TEXT NOT NULL, decided_by TEXT NOT NULL, why TEXT NOT NULL DEFAULT '', open INTEGER NOT NULL DEFAULT 0, answered_at TEXT);
INSERT INTO decisions (time, question, answer, decided_by) VALUES ('2026-11-08T10:00:00Z', 'Q', 'A', 'user');
PRAGMA user_version=6;`); err != nil {
		raw.Close()
		t.Fatalf("create v6 database: %v", err)
	}
	raw.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly of v6: %v", err)
	}
	if ds, err := ro.Decisions(); err != nil || len(ds) != 1 {
		t.Fatalf("read-only Decisions = %v, %v", ds, err)
	}
	ro.Close()

	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v6: %v", err)
	}
	defer l.Close()
	if ds, err := l.Decisions(); err != nil || len(ds) != 1 {
		t.Fatalf("Decisions after migration = %v, %v", ds, err)
	}
	id, err := l.ClaimPush(1, strings.Repeat("b", 40), "origin", "main")
	if err != nil {
		t.Fatalf("ClaimPush after migration: %v", err)
	}
	if err := l.FinishPush(id, true, ""); err != nil {
		t.Fatal(err)
	}
	if used, _ := l.PushUsed(1); !used {
		t.Error("approval not used after migration")
	}
}

// TestRecordPushNullApproval: a push without approval is stored with a NULL
// approval, never holds or collides with an approval, and two of them coexist.
func TestRecordPushNullApproval(t *testing.T) {
	l := openTestLedger(t)
	sha := strings.Repeat("c", 40)
	for i := 0; i < 2; i++ {
		id, err := l.RecordPush(sha, "origin", "main")
		if err != nil {
			t.Fatalf("RecordPush %d: %v", i, err)
		}
		if err := l.FinishPush(id, true, ""); err != nil {
			t.Fatal(err)
		}
	}
	var nulls int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM pushes WHERE approval IS NULL`).Scan(&nulls); err != nil || nulls != 2 {
		t.Fatalf("rows with NULL approval = %d, %v; want 2", nulls, err)
	}
	if used, _ := l.PushUsed(0); used {
		t.Error("approval 0 reads as used")
	}
	rows, err := l.Pushes()
	if err != nil || len(rows) != 2 || rows[0].Approval != 0 || rows[0].State != PushOK {
		t.Fatalf("Pushes = %+v, %v", rows, err)
	}
	if _, err := l.RecordPush("", "origin", "main"); err == nil {
		t.Error("RecordPush accepted an empty sha")
	}
}

// TestMigrateV8PushesKeepApproval: a ledger at v8 with an approved push gets
// the nullable approval, keeps the row and its single-use claim, and its
// read-only open works before and after.
func TestMigrateV8PushesKeepApproval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v8.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := raw.Exec(steps[i]); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
	}
	if _, err := raw.Exec(`INSERT INTO pushes (time, approval, sha, remote, branch, state) VALUES ('2026-11-08T10:00:00Z', 5, 'aaaaaaa', 'origin', 'main', 'ok'); PRAGMA user_version=8`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := ro.Pushes(); err != nil || len(rows) != 1 || rows[0].Approval != 5 {
		t.Fatalf("read-only Pushes at v8 = %+v, %v", rows, err)
	}
	ro.Close()

	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if used, _ := l.PushUsed(5); !used {
		t.Error("old approval no longer used after migration")
	}
	if _, err := l.ClaimPush(5, "bbbbbbb", "origin", "main"); !errors.Is(err, ErrApprovalUsed) {
		t.Errorf("claim of the old approval = %v, want ErrApprovalUsed", err)
	}
	if _, err := l.RecordPush("bbbbbbb", "origin", "main"); err != nil {
		t.Errorf("RecordPush after migration: %v", err)
	}
	if rows, _ := l.Pushes(); len(rows) != 2 || rows[0].Approval != 5 || rows[1].Approval != 0 {
		t.Errorf("rows = %+v", rows)
	}
}

// TestReadOnlyPushesWithoutTable: a read-only ledger with no pushes table
// answers with no rows.
func TestReadOnlyPushesWithoutTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v4.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(schemaV4Frozen + `; PRAGMA user_version=4`); err != nil {
		t.Fatal(err)
	}
	raw.Close()
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if rows, err := ro.Pushes(); err != nil || len(rows) != 0 {
		t.Fatalf("Pushes = %+v, %v; want none", rows, err)
	}
}
