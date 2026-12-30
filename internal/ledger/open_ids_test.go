package ledger

import (
	"reflect"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestOpenDecisionIDs: only open decisions are listed, oldest first, and an
// answer removes one.
func TestOpenDecisionIDs(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	l := openTestLedger(t)
	ids, err := l.OpenDecisionIDs()
	if err != nil || len(ids) != 0 {
		t.Fatalf("empty ledger: %v, %v", ids, err)
	}
	if _, err := l.AddDecision("q", "a", "user", ""); err != nil {
		t.Fatal(err)
	}
	a, _ := l.AddOpenDecision("first", "")
	b, _ := l.AddOpenDecision("second", "")
	if ids, _ = l.OpenDecisionIDs(); !reflect.DeepEqual(ids, []int64{a, b}) {
		t.Errorf("got %v, want [%d %d]", ids, a, b)
	}
	if err := l.AnswerDecision(a, "done", "user"); err != nil {
		t.Fatal(err)
	}
	if ids, _ = l.OpenDecisionIDs(); !reflect.DeepEqual(ids, []int64{b}) {
		t.Errorf("after answer got %v, want [%d]", ids, b)
	}
}
