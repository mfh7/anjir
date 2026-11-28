package ledger

import (
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestStartGateRefusesSecondRunning: one sha has at most one running gate row.
func TestStartGateRefusesSecondRunning(t *testing.T) {
	l := openTestLedger(t)
	sha := strings.Repeat("a", 40)
	first, err := l.StartGate(sha, 101)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartGate(sha, 102); !errors.Is(err, ErrGateRunning) {
		t.Fatalf("second StartGate error = %v, want ErrGateRunning", err)
	}
	gates, err := l.Gates()
	if err != nil || len(gates) != 1 || gates[0].ID != first || gates[0].Status != GateRunning || gates[0].Pid != 101 {
		t.Fatalf("gates = %+v, %v; want the first running row only", gates, err)
	}
}

// TestEndGateAndLatest: EndGate records pass and its time, and LatestGate
// returns the newest row of one sha.
func TestEndGateAndLatest(t *testing.T) {
	l := openTestLedger(t)
	shaA := strings.Repeat("a", 40)
	shaB := strings.Repeat("b", 40)
	a, err := l.StartGate(shaA, 201)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndGate(a, GatePass, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartGate(shaB, 202); err != nil {
		t.Fatal(err)
	}
	got, found, err := l.LatestGate(shaA)
	if err != nil || !found {
		t.Fatalf("LatestGate(%s) = %+v, %v, %v", shaA, got, found, err)
	}
	if got.ID != a || got.Status != GatePass || got.EndedAt.IsZero() || got.Detail != "" {
		t.Errorf("latest gate = %+v, want the ended pass row", got)
	}
	if _, found, err := l.LatestGate(strings.Repeat("c", 40)); err != nil || found {
		t.Errorf("LatestGate of an unknown sha = found %v, %v; want none", found, err)
	}
	all, err := l.Gates()
	if err != nil || len(all) != 2 || all[0].SHA != shaA || all[1].SHA != shaB || all[1].Status != GateRunning {
		t.Fatalf("gates = %+v, %v; want A then B", all, err)
	}
}

// TestEndGateOnlyWhileRunning: EndGate changes a row only while it runs, so a
// second end leaves the recorded result alone.
func TestEndGateOnlyWhileRunning(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.StartGate(strings.Repeat("d", 40), 301)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndGate(id, GatePass, ""); err != nil {
		t.Fatal(err)
	}
	if err := l.EndGate(id, GateFail, "second end"); err != nil {
		t.Fatal(err)
	}
	got, found, err := l.LatestGate(strings.Repeat("d", 40))
	if err != nil || !found {
		t.Fatalf("LatestGate = %+v, %v, %v", got, found, err)
	}
	if got.Status != GatePass || got.Detail != "" {
		t.Errorf("gate after two ends = %+v, want the first pass", got)
	}
}

// TestGatesMigrationFromCurrent: a ledger one version behind gets the gates
// table when it opens, and an empty one lists no gates.
func TestGatesMigrationFromCurrent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gates.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// A ledger at v11, the version before the gate step (v12), has no gates
	// table; the steps after it run too.
	if _, err := raw.Exec(`DROP TABLE gates; PRAGMA user_version=` + strconv.Itoa(stepGates-1)); err != nil {
		raw.Close()
		t.Fatalf("make a v%d ledger: %v", stepGates-1, err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	l, err = Open(path)
	if err != nil {
		t.Fatalf("Open the older ledger: %v", err)
	}
	defer l.Close()
	gates, err := l.Gates()
	if err != nil || len(gates) != 0 {
		t.Fatalf("Gates after migration = %+v, %v; want none", gates, err)
	}
	var version int
	if err := l.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(steps) {
		t.Errorf("user_version = %d, want %d", version, len(steps))
	}
}
