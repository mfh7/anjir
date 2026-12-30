package loop_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// decisionLedger is the idle settings store plus the open decisions the
// observer reads, with a read error the test switches on.
type decisionLedger struct {
	*idleLedger
	open []int64
	err  error
}

func (d *decisionLedger) OpenDecisionIDs() ([]int64, error) { return d.open, d.err }

// TestObserverDecisionOpen: the input reports an open decision, a failed read
// is a warning and no hold, and an observer without the all-idle store never
// reads one.
func TestObserverDecisionOpen(t *testing.T) {
	e := newIdleEnv(t)
	d := &decisionLedger{idleLedger: e.set, open: []int64{418}}
	e.f.obs.WithAllIdle(d, "architect.pane", "manager", "architect")

	if res := e.tick(t); !res.Input.DecisionOpen {
		t.Error("DecisionOpen = false with D-418 open, want true")
	}

	d.open = nil
	if res := e.tick(t); res.Input.DecisionOpen {
		t.Error("DecisionOpen = true with no open decision, want false")
	}

	d.err = errors.New("ledger unavailable")
	res := e.tick(t)
	if res.Input.DecisionOpen {
		t.Error("DecisionOpen = true after a failed read, want false")
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "open decisions") {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %q, want one naming open decisions", res.Warnings)
	}

	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	f := newObserverFixture(t, time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC))
	res = f.tick(t)
	if res.Input.DecisionOpen {
		t.Error("DecisionOpen = true without WithAllIdle, want false")
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "open decisions") {
			t.Errorf("warnings = %q, want none about open decisions", res.Warnings)
		}
	}
}
