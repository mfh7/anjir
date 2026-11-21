package board

import (
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// loadFixture loads the TSV fixture file and returns events.
func loadFixture(t *testing.T) []ledger.Event {
	t.Helper()
	data, err := os.ReadFile("testdata/events_real.tsv")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	var events []ledger.Event
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			t.Fatalf("line %d: invalid format", i+1)
		}
		events = append(events, ledger.Event{
			ID:   int64(i + 1),
			Kind: parts[0],
			Line: parts[1],
		})
	}
	return events
}

// classifyEvent classifies an event line into known families for the CANARY test.
func classifyEvent(kind, line string) string {
	switch kind {
	case "tier":
		return "tier"
	case "dispatch":
		if strings.HasPrefix(line, "worker ") {
			return "worker"
		}
		if strings.HasPrefix(line, "reviewer ") {
			return "reviewer"
		}
		if strings.HasPrefix(line, "fix: re-prompted the worker with the failing test output") {
			return "fix-test"
		}
		if strings.HasPrefix(line, "fix: re-prompted the worker with the review findings") {
			return "fix-review"
		}
		if strings.HasPrefix(line, "verification reviewer ") {
			return "verification"
		}
		if strings.HasPrefix(line, "resume: ") {
			return "resume"
		}
		if strings.HasPrefix(line, "plan: ") {
			return "plan"
		}
		if strings.HasPrefix(line, "child ") {
			return "child"
		}
		if strings.HasPrefix(line, "not run: ") {
			return "not-run"
		}
	case "report":
		return "report"
	case "test":
		if strings.HasPrefix(line, "pass:") {
			return "test-pass"
		}
		if strings.HasPrefix(line, "fail:") {
			return "test-fail"
		}
		if strings.HasPrefix(line, "scope: fail:") {
			return "scope-fail"
		}
	case "verdict":
		if strings.HasPrefix(line, "VERDICT: OK") {
			return "verdict-ok"
		}
		if strings.HasPrefix(line, "VERDICT: blocking") {
			return "verdict-blocking"
		}
		if strings.HasPrefix(line, "verify: VERDICT: OK") {
			return "verify-ok"
		}
		if strings.HasPrefix(line, "verify: VERDICT: blocking") {
			return "verify-blocking"
		}
	case "merge":
		if strings.HasPrefix(line, "landed ") {
			return "merge"
		}
	case "escalate":
		return "escalate"
	case "close":
		return "close"
	case "watchdog":
		return "watchdog"
	}
	return ""
}

func TestOneShotHappyPath(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 4, Kind: "test", Line: "pass: go test ./..."},
		{ID: 5, Kind: "merge", Line: "landed t/99-correct-one-wrong-sentence-in-docs-release-md into main"},
	}

	stages := Stages("one-shot", "done", events)

	if len(stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(stages))
	}

	expected := []struct {
		name  string
		state StageState
	}{
		{"write", StateDone},
		{"test", StateDone},
		{"land", StateDone},
	}

	for i, exp := range expected {
		if stages[i].Name != exp.name {
			t.Errorf("stage %d: expected name %q, got %q", i, exp.name, stages[i].Name)
		}
		if stages[i].State != exp.state {
			t.Errorf("stage %d (%s): expected state %q, got %q", i, exp.name, exp.state, stages[i].State)
		}
	}
}

func TestOneShotMidRun(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
	}

	stages := Stages("one-shot", "working", events)

	if len(stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(stages))
	}

	if stages[0].Name != "write" || stages[0].State != StateActive {
		t.Errorf("write: expected active, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateWaiting {
		t.Errorf("test: expected waiting, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}

	name, ok := ActiveStage(stages)
	if !ok || name != "write" {
		t.Errorf("ActiveStage: expected (\"write\", true), got (%q, %v)", name, ok)
	}
}

func TestOneShotTestFailThenFixThenPass(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 4, Kind: "test", Line: "fail: test -z \"$(gofmt -l .)\" && go vet ./... && go test ./..."},
		{ID: 5, Kind: "dispatch", Line: "fix: re-prompted the worker with the failing test output"},
		{ID: 6, Kind: "report", Line: "Fixed formatting"},
		{ID: 7, Kind: "test", Line: "pass: test -z \"$(gofmt -l .)\" && go vet ./... && go test ./..."},
		{ID: 8, Kind: "merge", Line: "landed t/99 into main"},
	}

	stages := Stages("one-shot", "done", events)

	// Should have: write, test, fix, land
	if len(stages) != 4 {
		t.Fatalf("expected 4 stages (with fix inserted), got %d: %v", len(stages), stages)
	}

	expected := []struct {
		name  string
		state StageState
	}{
		{"write", StateDone},
		{"test", StateDone},
		{"fix", StateDone},
		{"land", StateDone},
	}

	for i, exp := range expected {
		if stages[i].Name != exp.name {
			t.Errorf("stage %d: expected name %q, got %q", i, exp.name, stages[i].Name)
		}
		if stages[i].State != exp.state {
			t.Errorf("stage %d (%s): expected state %q, got %q", i, exp.name, exp.state, stages[i].State)
		}
	}
}

func TestReviewedHappyPath(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "user asks review"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 4, Kind: "test", Line: "pass: go test ./..."},
		{ID: 5, Kind: "dispatch", Line: "reviewer pi/openai/gpt-6.1-sol pane w8:p69"},
		{ID: 6, Kind: "verdict", Line: "VERDICT: OK"},
		{ID: 7, Kind: "merge", Line: "landed t/99 into main"},
	}

	stages := Stages("reviewed", "done", events)

	if len(stages) != 4 {
		t.Fatalf("expected 4 stages, got %d", len(stages))
	}

	expected := []struct {
		name  string
		state StageState
		note  string
	}{
		{"write", StateDone, ""},
		{"test", StateDone, ""},
		{"review", StateDone, "ok"},
		{"land", StateDone, ""},
	}

	for i, exp := range expected {
		if stages[i].Name != exp.name {
			t.Errorf("stage %d: expected name %q, got %q", i, exp.name, stages[i].Name)
		}
		if stages[i].State != exp.state {
			t.Errorf("stage %d (%s): expected state %q, got %q", i, exp.name, exp.state, stages[i].State)
		}
		if stages[i].Note != exp.note {
			t.Errorf("stage %d (%s): expected note %q, got %q", i, exp.name, exp.note, stages[i].Note)
		}
	}
}

func TestReviewedWithBlockingVerdictThenFixThenVerify(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "user asks review"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 4, Kind: "test", Line: "pass: go test ./..."},
		{ID: 5, Kind: "dispatch", Line: "reviewer pi/openai/gpt-6.1-sol pane w8:p69"},
		{ID: 6, Kind: "verdict", Line: "VERDICT: blocking: close validation is outside the transaction"},
		{ID: 7, Kind: "dispatch", Line: "fix: re-prompted the worker with the review findings"},
		{ID: 8, Kind: "report", Line: "Fixed validation"},
		{ID: 9, Kind: "dispatch", Line: "verification reviewer pi/openai/gpt-6.1-sol pane w8:p6S"},
		{ID: 10, Kind: "verdict", Line: "verify: VERDICT: OK"},
		{ID: 11, Kind: "merge", Line: "landed t/99 into main"},
	}

	stages := Stages("reviewed", "done", events)

	// Should have: write, test, review, fix, verify, land
	if len(stages) != 6 {
		t.Fatalf("expected 6 stages, got %d: %v", len(stages), stages)
	}

	expected := []struct {
		name  string
		state StageState
		note  string
	}{
		{"write", StateDone, ""},
		{"test", StateDone, ""},
		{"review", StateDone, "blocking"},
		{"fix", StateDone, ""},
		{"verify", StateDone, ""},
		{"land", StateDone, ""},
	}

	for i, exp := range expected {
		if stages[i].Name != exp.name {
			t.Errorf("stage %d: expected name %q, got %q", i, exp.name, stages[i].Name)
		}
		if stages[i].State != exp.state {
			t.Errorf("stage %d (%s): expected state %q, got %q", i, exp.name, exp.state, stages[i].State)
		}
		if stages[i].Note != exp.note {
			t.Errorf("stage %d (%s): expected note %q, got %q", i, exp.name, exp.note, stages[i].Note)
		}
	}
}

func TestReviewedStoppedAtVerification(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "user asks review"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "report", Line: "Added Neg function"},
		{ID: 4, Kind: "test", Line: "pass: go test ./..."},
		{ID: 5, Kind: "dispatch", Line: "reviewer pi/openai/gpt-6.1-sol pane w8:p69"},
		{ID: 6, Kind: "verdict", Line: "VERDICT: blocking: close validation is outside the transaction"},
		{ID: 7, Kind: "dispatch", Line: "fix: re-prompted the worker with the review findings"},
		{ID: 8, Kind: "report", Line: "Fixed validation"},
		{ID: 9, Kind: "dispatch", Line: "verification reviewer pi/openai/gpt-6.1-sol pane w8:p6S"},
		{ID: 10, Kind: "verdict", Line: "verify: VERDICT: blocking: CLOSED row fix unnecessarily truncates titles that fit"},
		{ID: 11, Kind: "escalate", Line: "verification: VERDICT: blocking: CLOSED row fix unnecessarily truncates titles that fit; worktree kept"},
	}

	stages := Stages("reviewed", "stopped", events)

	// Should have: write, test, review, fix, verify, land
	if len(stages) != 6 {
		t.Fatalf("expected 6 stages, got %d: %v", len(stages), stages)
	}

	// Verify should be failed, land should be waiting
	var verifyStage, landStage *Stage
	for i := range stages {
		if stages[i].Name == "verify" {
			verifyStage = &stages[i]
		}
		if stages[i].Name == "land" {
			landStage = &stages[i]
		}
	}

	if verifyStage == nil {
		t.Fatal("verify stage not found")
	}
	if verifyStage.State != StateFailed {
		t.Errorf("verify: expected failed, got %q", verifyStage.State)
	}

	if landStage == nil {
		t.Fatal("land stage not found")
	}
	if landStage.State != StateWaiting {
		t.Errorf("land: expected waiting, got %q", landStage.State)
	}
}

func TestClosedAfterWorkerDispatch(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "close", Line: "superseded by T-5"},
	}

	stages := Stages("one-shot", "closed", events)

	if len(stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(stages))
	}

	// Write should be failed, rest waiting
	if stages[0].Name != "write" || stages[0].State != StateFailed {
		t.Errorf("write: expected failed, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateWaiting {
		t.Errorf("test: expected waiting, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}

func TestSpecParent(t *testing.T) {
	t.Run("plan done children active", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "tier", Line: "touches several modules"},
			{ID: 2, Kind: "dispatch", Line: "plan: 2 tickets: min3, span"},
			{ID: 3, Kind: "dispatch", Line: "child min3 -> T-8 (one-shot)"},
		}

		stages := Stages("spec", "working", events)

		if len(stages) != 3 {
			t.Fatalf("expected 3 stages, got %d", len(stages))
		}

		// Plan should be done
		if stages[0].Name != "plan" || stages[0].State != StateDone {
			t.Errorf("plan: expected done, got %v", stages[0])
		}

		// Children should be active with note 0/1
		if stages[1].Name != "children" || stages[1].State != StateActive {
			t.Errorf("children: expected active, got %v", stages[1])
		}
		if stages[1].Note != "0/1" {
			t.Errorf("children note: expected \"0/1\", got %q", stages[1].Note)
		}
	})

	t.Run("children done after report", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "tier", Line: "touches several modules"},
			{ID: 2, Kind: "dispatch", Line: "plan: 2 tickets: min3, span"},
			{ID: 3, Kind: "dispatch", Line: "child min3 -> T-8 (one-shot)"},
			{ID: 4, Kind: "report", Line: "child min3 T-8 done"},
		}

		stages := Stages("spec", "working", events)

		// Children should be done with note 1/1
		if stages[1].Name != "children" || stages[1].State != StateDone {
			t.Errorf("children: expected done, got %v", stages[1])
		}
		if stages[1].Note != "1/1" {
			t.Errorf("children note: expected \"1/1\", got %q", stages[1].Note)
		}
	})

	t.Run("children failed with stopped and not run", func(t *testing.T) {
		events := []ledger.Event{
			{ID: 1, Kind: "tier", Line: "touches several modules"},
			{ID: 2, Kind: "dispatch", Line: "plan: 2 tickets: min3, span"},
			{ID: 3, Kind: "dispatch", Line: "child clamp-function -> T-6"},
			{ID: 4, Kind: "dispatch", Line: "not run: max-function"},
			{ID: 5, Kind: "report", Line: "child clamp-function T-6 stopped: out of scope after the fix"},
		}

		stages := Stages("spec", "stopped", events)

		// Children should be failed
		if stages[1].Name != "children" || stages[1].State != StateFailed {
			t.Errorf("children: expected failed, got %v", stages[1])
		}
	})
}

func TestCanaryAllLinesClassified(t *testing.T) {
	events := loadFixture(t)

	unclassified := []string{}
	for _, ev := range events {
		class := classifyEvent(ev.Kind, ev.Line)
		if class == "" {
			unclassified = append(unclassified, ev.Kind+": "+ev.Line)
		}
	}

	if len(unclassified) > 0 {
		t.Errorf("unclassified lines (%d):", len(unclassified))
		for _, line := range unclassified {
			t.Errorf("  %s", line)
		}
	}
}

func TestUnknownLinesIgnored(t *testing.T) {
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "dispatch", Line: "something new"},
		{ID: 4, Kind: "report", Line: "Added Neg function"},
		{ID: 5, Kind: "test", Line: "pass: go test ./..."},
		{ID: 6, Kind: "merge", Line: "landed t/99 into main"},
	}

	stages := Stages("one-shot", "done", events)

	// Should still work normally: write, test, land all done
	if len(stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(stages))
	}

	for i, s := range stages {
		if s.State != StateDone {
			t.Errorf("stage %d (%s): expected done, got %q", i, s.Name, s.State)
		}
	}
}

func TestCurrentStage(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stages []Stage
		want   string
		ok     bool
	}{
		{"active first", []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateActive},
			{Name: "land", State: StateWaiting},
		}, "test", true},
		{"failed before waiting", []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateFailed},
			{Name: "land", State: StateWaiting},
		}, "test", true},
		{"first waiting", []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateDone},
			{Name: "land", State: StateWaiting},
		}, "land", true},
		{"all done keeps the last", []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateDone},
			{Name: "land", State: StateDone},
		}, "land", true},
		{"no stages", nil, "", false},
		{"empty stages", []Stage{}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := CurrentStage(tc.stages)
			if ok != tc.ok || got.Name != tc.want {
				t.Errorf("CurrentStage = (%+v, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestActiveStage(t *testing.T) {
	t.Run("returns active stage", func(t *testing.T) {
		stages := []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateActive},
			{Name: "land", State: StateWaiting},
		}

		name, ok := ActiveStage(stages)
		if !ok || name != "test" {
			t.Errorf("ActiveStage: expected (\"test\", true), got (%q, %v)", name, ok)
		}
	})

	t.Run("returns failed stage", func(t *testing.T) {
		stages := []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateFailed},
			{Name: "land", State: StateWaiting},
		}

		name, ok := ActiveStage(stages)
		if !ok || name != "test" {
			t.Errorf("ActiveStage: expected (\"test\", true), got (%q, %v)", name, ok)
		}
	})

	t.Run("returns false when none", func(t *testing.T) {
		stages := []Stage{
			{Name: "write", State: StateDone},
			{Name: "test", State: StateDone},
			{Name: "land", State: StateDone},
		}

		name, ok := ActiveStage(stages)
		if ok {
			t.Errorf("ActiveStage: expected (\"\", false), got (%q, %v)", name, ok)
		}
	})
}

func TestIsRealEscalate(t *testing.T) {
	t.Run("real escalate returns true", func(t *testing.T) {
		ev := ledger.Event{
			Kind: "escalate",
			Line: "test failed twice: test -z \"$(gofmt -l .)\" && go vet ./... && go test ./...",
		}
		if !isRealEscalate(ev) {
			t.Error("isRealEscalate: expected true for real escalate")
		}
	})

	t.Run("dry-run escalate returns false", func(t *testing.T) {
		ev := ledger.Event{
			Kind: "escalate",
			Line: "T-59 w8:pA4: agent done without report after nudge [run:116] [dry-run]",
		}
		if isRealEscalate(ev) {
			t.Error("isRealEscalate: expected false for dry-run escalate")
		}
	})

	t.Run("dry-run with trailing space returns false", func(t *testing.T) {
		ev := ledger.Event{
			Kind: "escalate",
			Line: "T-59 w8:pA4: agent done without report after nudge [run:116] [dry-run]   ",
		}
		if isRealEscalate(ev) {
			t.Error("isRealEscalate: expected false for dry-run escalate with trailing spaces")
		}
	})

	t.Run("non-escalate event returns false", func(t *testing.T) {
		ev := ledger.Event{
			Kind: "dispatch",
			Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K",
		}
		if isRealEscalate(ev) {
			t.Error("isRealEscalate: expected false for non-escalate event")
		}
	})
}

func TestDryRunEscalateIgnored(t *testing.T) {
	// Test (a): a working ticket with worker dispatch and the real dry-run escalate line:
	// write is active (not failed), ActiveStage returns "write"
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "T-59 w8:pA4: agent done without report after nudge [run:116] [dry-run]"},
	}

	stages := Stages("one-shot", "working", events)

	if len(stages) != 3 {
		t.Fatalf("expected 3 stages, got %d", len(stages))
	}

	// Write should be active, not failed
	if stages[0].Name != "write" || stages[0].State != StateActive {
		t.Errorf("write: expected active, got %v", stages[0])
	}

	name, ok := ActiveStage(stages)
	if !ok || name != "write" {
		t.Errorf("ActiveStage: expected (\"write\", true), got (%q, %v)", name, ok)
	}
}

func TestResumeAfterEscalate(t *testing.T) {
	// Test (b): a done ticket with the sequence worker dispatch, escalate,
	// dispatch "resume: reattached ...", report, test pass, merge: all stages done
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "cancelled while waiting for the worker report; worktree kept at /Users/u/.anjir/worktrees/anjir2/T-27"},
		{ID: 4, Kind: "dispatch", Line: "resume: reattached to the writer on pane w8:pB0"},
		{ID: 5, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 6, Kind: "test", Line: "pass: go test ./..."},
		{ID: 7, Kind: "merge", Line: "landed t/99-correct-one-wrong-sentence-in-docs-release-md into main"},
	}

	stages := Stages("one-shot", "done", events)

	// All stages should be done
	expected := []struct {
		name  string
		state StageState
	}{
		{"write", StateDone},
		{"test", StateDone},
		{"land", StateDone},
	}

	for i, exp := range expected {
		if stages[i].Name != exp.name {
			t.Errorf("stage %d: expected name %q, got %q", i, exp.name, stages[i].Name)
		}
		if stages[i].State != exp.state {
			t.Errorf("stage %d (%s): expected state %q, got %q", i, exp.name, exp.state, stages[i].State)
		}
	}
}

func TestWorkingWithEscalateThenResume(t *testing.T) {
	// Test (c): the same sequence with status working but stopped before the report:
	// write active, nothing failed
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "cancelled while waiting for the worker report; worktree kept at /Users/u/.anjir/worktrees/anjir2/T-27"},
		{ID: 4, Kind: "dispatch", Line: "resume: reattached to the writer on pane w8:pB0"},
	}

	stages := Stages("one-shot", "working", events)

	// Write should be active, nothing failed
	if stages[0].Name != "write" || stages[0].State != StateActive {
		t.Errorf("write: expected active, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateWaiting {
		t.Errorf("test: expected waiting, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}

func TestWorkingWithResumeReportTestPass(t *testing.T) {
	// Test (d): the same sequence ending at the report and test pass with status working:
	// write done, test done, land waiting
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "cancelled while waiting for the worker report; worktree kept at /Users/u/.anjir/worktrees/anjir2/T-27"},
		{ID: 4, Kind: "dispatch", Line: "resume: reattached to the writer on pane w8:pB0"},
		{ID: 5, Kind: "report", Line: "Added Neg function to add.go and TestNeg test to add_test.go"},
		{ID: 6, Kind: "test", Line: "pass: go test ./..."},
	}

	stages := Stages("one-shot", "working", events)

	if stages[0].Name != "write" || stages[0].State != StateDone {
		t.Errorf("write: expected done, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateDone {
		t.Errorf("test: expected done, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}

func TestStoppedWithTwoEscalatesAroundResume(t *testing.T) {
	// Test (e): a stopped ticket with two real escalates around a resume:
	// the derivation stops at the LAST one, with the failed stage the one that was active then
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "first escalate; worktree kept"},
		{ID: 4, Kind: "dispatch", Line: "resume: reattached to the writer on pane w8:pB0"},
		{ID: 5, Kind: "report", Line: "Added Neg function"},
		{ID: 6, Kind: "escalate", Line: "second escalate after report; worktree kept"},
	}

	stages := Stages("one-shot", "stopped", events)

	// Should stop at the second escalate (index 5), so write is done, test is failed
	if stages[0].Name != "write" || stages[0].State != StateDone {
		t.Errorf("write: expected done, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateFailed {
		t.Errorf("test: expected failed (active at last escalate), got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}

func TestStoppedWithOnlyDryRunEscalate(t *testing.T) {
	// Test (f): a stopped ticket whose only escalate is a dry-run row:
	// the first active stage is failed because the status is stopped
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "T-59 w8:pA4: agent done without report after nudge [run:116] [dry-run]"},
	}

	stages := Stages("one-shot", "stopped", events)

	// Write should be failed because status is stopped (no real escalate)
	if stages[0].Name != "write" || stages[0].State != StateFailed {
		t.Errorf("write: expected failed (stopped without real escalate), got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateWaiting {
		t.Errorf("test: expected waiting, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}

func TestClosedWithEscalate(t *testing.T) {
	// Test (g): a closed ticket still fails its active stage
	events := []ledger.Event{
		{ID: 1, Kind: "tier", Line: "default: one session, requirement clear"},
		{ID: 2, Kind: "dispatch", Line: "worker pi/kenari/qwen3-5-397b-a17b:free pane w8:p6K"},
		{ID: 3, Kind: "escalate", Line: "test failed twice; worktree kept"},
	}

	stages := Stages("one-shot", "closed", events)

	// Write should be failed
	if stages[0].Name != "write" || stages[0].State != StateFailed {
		t.Errorf("write: expected failed, got %v", stages[0])
	}
	if stages[1].Name != "test" || stages[1].State != StateWaiting {
		t.Errorf("test: expected waiting, got %v", stages[1])
	}
	if stages[2].Name != "land" || stages[2].State != StateWaiting {
		t.Errorf("land: expected waiting, got %v", stages[2])
	}
}
