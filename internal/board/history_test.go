package board

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestSnapshotHistoryHoldsEveryLanding: the snapshot's History lists every
// landing, newest first, and Landed is its first landedLimit.
func TestSnapshotHistoryHoldsEveryLanding(t *testing.T) {
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := 1; i <= 7; i++ {
		id, err := l.NewTask("task", "reviewed", "t/x")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "done"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(id, "merge", realLine(t, "merge", "landed t/754-")); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(ls []Landing) []string {
		var out []string
		for _, ld := range ls {
			out = append(out, ld.Task)
		}
		return out
	}
	// Landed in the same second or later, so the higher id comes first.
	if got, want := ids(snap.History), []string{"T-7", "T-6", "T-5", "T-4", "T-3", "T-2", "T-1"}; !slices.Equal(got, want) {
		t.Errorf("history %v, want %v", got, want)
	}
	if got, want := ids(snap.Landed), []string{"T-7", "T-6", "T-5", "T-4", "T-3"}; !slices.Equal(got, want) {
		t.Errorf("landed %v, want %v", got, want)
	}
	if snap.History[0].SHA != "5037a80" {
		t.Errorf("history[0] = %+v, want commit 5037a80", snap.History[0])
	}
}
