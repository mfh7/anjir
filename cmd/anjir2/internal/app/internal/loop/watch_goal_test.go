package loop_test

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// goalLedger is the idle settings store plus the goal reads the observer
// names, with switchable results and errors like decisionLedger.
type goalLedger struct {
	*idleLedger
	goal     ledger.Goal
	hasGoal  bool
	state    string
	goalErr  error
	stateErr error
}

func (g *goalLedger) ActiveGoal() (ledger.Goal, bool, error) { return g.goal, g.hasGoal, g.goalErr }
func (g *goalLedger) GoalState(ledger.Goal) (string, error)  { return g.state, g.stateErr }

// idleSettings is the all-idle settings store shape the observer takes.
type idleSettings interface {
	Setting(key string) (string, bool, error)
	SetSetting(key, value string) error
}

// TestObserverBlockedGoal: the input names an active blocked goal as
// "G-1: <target>" with the target flattened and cut to 120 runes; it stays
// empty for any other state, no goal, a store without the reads, an observer
// without the all-idle row, and a failed read, which is one warning.
func TestObserverBlockedGoal(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	const target = "ship v2.1"

	newStore := func() *goalLedger {
		return &goalLedger{
			idleLedger: &idleLedger{vals: map[string]string{}, readErr: map[string]error{}},
			goal:       ledger.Goal{ID: 1, Target: target},
			hasGoal:    true,
			state:      ledger.GoalBlocked,
		}
	}
	fixture := func(t *testing.T, settings idleSettings) *observerFixture {
		t.Helper()
		f := newObserverFixture(t, time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC))
		if settings != nil {
			f.obs.WithAllIdle(settings, "architect.pane", "manager", "architect")
		}
		return f
	}

	t.Run("blocked goal", func(t *testing.T) {
		res := fixture(t, newStore()).tick(t)
		if got, want := res.BlockedGoal, "G-1: "+target; got != want {
			t.Errorf("BlockedGoal = %q, want %q", got, want)
		}
	})

	for _, state := range []string{ledger.GoalActive, ledger.GoalMet} {
		t.Run(state, func(t *testing.T) {
			s := newStore()
			s.state = state
			res := fixture(t, s).tick(t)
			if res.BlockedGoal != "" {
				t.Errorf("BlockedGoal = %q for state %s, want \"\"", res.BlockedGoal, state)
			}
		})
	}

	t.Run("no active goal", func(t *testing.T) {
		s := newStore()
		s.hasGoal = false
		res := fixture(t, s).tick(t)
		if res.BlockedGoal != "" {
			t.Errorf("BlockedGoal = %q with no active goal, want \"\"", res.BlockedGoal)
		}
	})

	t.Run("store without the goal reads", func(t *testing.T) {
		plain := &idleLedger{vals: map[string]string{}, readErr: map[string]error{}}
		res := fixture(t, plain).tick(t)
		if res.BlockedGoal != "" {
			t.Errorf("BlockedGoal = %q for a store without the reads, want \"\"", res.BlockedGoal)
		}
	})

	t.Run("observer without WithAllIdle", func(t *testing.T) {
		res := fixture(t, nil).tick(t)
		if res.BlockedGoal != "" {
			t.Errorf("BlockedGoal = %q without WithAllIdle, want \"\"", res.BlockedGoal)
		}
	})

	t.Run("ActiveGoal error", func(t *testing.T) {
		s := newStore()
		s.goalErr = errors.New("ledger unavailable")
		res := fixture(t, s).tick(t)
		if res.BlockedGoal != "" {
			t.Errorf("BlockedGoal = %q after an ActiveGoal error, want \"\"", res.BlockedGoal)
		}
		if len(res.Warnings) != 1 || res.Warnings[0] != "blocked goal: ledger unavailable" {
			t.Errorf("warnings = %q, want one naming the blocked goal error", res.Warnings)
		}
	})

	t.Run("GoalState error", func(t *testing.T) {
		s := newStore()
		s.stateErr = errors.New("goal state: tasks down")
		res := fixture(t, s).tick(t)
		if res.BlockedGoal != "" {
			t.Errorf("BlockedGoal = %q after a GoalState error, want \"\"", res.BlockedGoal)
		}
		if len(res.Warnings) != 1 || res.Warnings[0] != "blocked goal: goal state: tasks down" {
			t.Errorf("warnings = %q, want one naming the blocked goal error", res.Warnings)
		}
	})

	t.Run("121-rune target cut to 120", func(t *testing.T) {
		s := newStore()
		s.goal.Target = strings.Repeat("é", 121)
		res := fixture(t, s).tick(t)
		want := "G-1: " + strings.Repeat("é", 120)
		if res.BlockedGoal != want {
			t.Errorf("BlockedGoal = %q, want %q", res.BlockedGoal, want)
		}
		if n := utf8.RuneCountInString(strings.TrimPrefix(res.BlockedGoal, "G-1: ")); n != 120 {
			t.Errorf("target runes = %d, want 120", n)
		}
	})

	t.Run("120-rune target unchanged", func(t *testing.T) {
		s := newStore()
		s.goal.Target = strings.Repeat("é", 120)
		res := fixture(t, s).tick(t)
		want := "G-1: " + strings.Repeat("é", 120)
		if res.BlockedGoal != want {
			t.Errorf("BlockedGoal = %q, want %q", res.BlockedGoal, want)
		}
		if n := utf8.RuneCountInString(strings.TrimPrefix(res.BlockedGoal, "G-1: ")); n != 120 {
			t.Errorf("target runes = %d, want 120", n)
		}
	})
}
