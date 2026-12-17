package board

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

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
		if strings.HasPrefix(line, "apply: ") {
			return "apply"
		}
		if strings.HasPrefix(line, "brief-reviewer ") {
			return "brief-reviewer"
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
		if strings.HasPrefix(line, "brief: ") {
			return "brief-verdict"
		}
	case "merge":
		if strings.HasPrefix(line, "landed ") {
			return "merge"
		}
		if strings.HasPrefix(line, "ready: ") {
			return "ready"
		}
		if strings.HasPrefix(line, "applied ") {
			return "applied"
		}
	case "lane":
		return "lane"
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

// realLine is the fixture line of that kind whose text starts with prefix, so
// a test reads the same rows the canary checks.
func realLine(t *testing.T, kind, prefix string) string {
	t.Helper()
	for _, ev := range loadFixture(t) {
		if ev.Kind == kind && strings.HasPrefix(ev.Line, prefix) {
			return ev.Line
		}
	}
	t.Fatalf("no %s line with prefix %q in testdata/events_real.tsv", kind, prefix)
	return ""
}

// stageNamed is the stage of that name, or the zero stage when the list has
// none.
func stageNamed(stages []Stage, name string) Stage {
	for _, s := range stages {
		if s.Name == name {
			return s
		}
	}
	return Stage{}
}

// addEvent is events with one more event, numbered after them.
func addEvent(events []ledger.Event, kind, line string) []ledger.Event {
	out := slices.Clone(events)
	return append(out, ledger.Event{ID: int64(len(out) + 1), Kind: kind, Line: line})
}

// readyEvents is a one-shot task that reached ready: verified, and waiting for
// a clean checkout.
func readyEvents(t *testing.T) []ledger.Event {
	t.Helper()
	return []ledger.Event{
		{ID: 1, Kind: "tier", Line: realLine(t, "tier", "default: ")},
		{ID: 2, Kind: "dispatch", Line: realLine(t, "dispatch", "worker ")},
		{ID: 3, Kind: "report", Line: realLine(t, "report", "")},
		{ID: 4, Kind: "test", Line: realLine(t, "test", "pass: ")},
		{ID: 5, Kind: "merge", Line: realLine(t, "merge", "ready: ")},
	}
}

// TestStagesReadyLandNote: a ready task's land stage waits with the note
// "ready", which is what the board draws; the note comes from the status only.
func TestStagesReadyLandNote(t *testing.T) {
	reviewed := addEvent(addEvent(readyEvents(t), "dispatch", realLine(t, "dispatch", "reviewer ")),
		"verdict", realLine(t, "verdict", "VERDICT: OK"))
	for _, tc := range []struct {
		name, tier, status              string
		events                          []ledger.Event
		wantWrite, wantTest, wantReview StageState
		wantReviewNote, wantLandNote    string
	}{
		{"one-shot ready", "one-shot", "ready", readyEvents(t), StateDone, StateDone, "", "", NoteReady},
		{"reviewed ready", "reviewed", "ready", reviewed, StateDone, StateDone, StateDone, "ok", NoteReady},
		{"working has no ready note", "one-shot", "working", readyEvents(t), StateDone, StateDone, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stages := Stages(tc.tier, tc.status, tc.events)
			for _, want := range []struct {
				name  string
				state StageState
			}{{"write", tc.wantWrite}, {"test", tc.wantTest}} {
				if got := stageNamed(stages, want.name); got.State != want.state {
					t.Errorf("%s stage %+v, want state %q", want.name, got, want.state)
				}
			}
			if tc.wantReview != "" {
				if got := stageNamed(stages, "review"); got.State != tc.wantReview || got.Note != tc.wantReviewNote {
					t.Errorf("review stage %+v, want state %q note %q", got, tc.wantReview, tc.wantReviewNote)
				}
			}
			land := stageNamed(stages, "land")
			if land.State != StateWaiting || land.Note != tc.wantLandNote {
				t.Errorf("land stage %+v, want waiting with note %q", land, tc.wantLandNote)
			}
			if cur, ok := CurrentStage(stages); !ok || cur.Name != "land" {
				t.Errorf("current stage %+v/%t, want land", cur, ok)
			}
		})
	}

	// An apply line that gave the land a time leaves none behind when the task
	// goes back to ready: the land waits again.
	applying := addEvent(readyEvents(t), "dispatch", realLine(t, "dispatch", "apply: onto "))
	applying[len(applying)-1].Time = "2026-11-21T11:00:00Z"
	land := stageNamed(Stages("one-shot", "ready", applying), "land")
	if land.State != StateWaiting || land.Note != NoteReady || !land.Start.IsZero() || !land.End.IsZero() {
		t.Errorf("ready after an apply: land %+v, want waiting with note %q and no time", land, NoteReady)
	}
}

// TestStagesHeldNote: a ready task whose newest "ready: "-merge line is
// "ready: held " gets the land stage waiting with note held and no time; a
// newer verified line puts it back to note ready.
func TestStagesHeldNote(t *testing.T) {
	held := addEvent(readyEvents(t), "merge", realLine(t, "merge", "ready: "))
	held[len(held)-1].Line = "ready: held b93adaf, continue lands it as a squash commit"
	for _, tc := range []struct {
		name   string
		events []ledger.Event
		want   string
	}{
		{"held line", held, NoteHeld},
		{"newer verified line wins", addEvent(held, "merge", realLine(t, "merge", "ready: ")), NoteReady},
	} {
		t.Run(tc.name, func(t *testing.T) {
			land := stageNamed(Stages("one-shot", "ready", tc.events), "land")
			if land.State != StateWaiting || land.Note != tc.want {
				t.Errorf("land stage %+v, want state %q note %q", land, StateWaiting, tc.want)
			}
			if !land.Start.IsZero() || !land.End.IsZero() {
				t.Errorf("land stage %+v, want zero times", land)
			}
		})
	}
}

// TestStagesApplyRunsTheLand: the "apply: onto " line starts the land stage, so
// a running apply shows it active and a stopped one failed; the other apply
// lines change nothing, and a done task has every stage done.
func TestStagesApplyRunsTheLand(t *testing.T) {
	ready := readyEvents(t)
	applying := addEvent(ready, "dispatch", realLine(t, "dispatch", "apply: onto "))
	for _, tc := range []struct {
		name, status string
		events       []ledger.Event
		wantState    StageState
		wantNote     string
		wantAllDone  bool
	}{
		{
			"apply runs", "working", applying, StateActive, "", false,
		},
		{
			"stopped apply fails the land", "stopped",
			addEvent(applying, "escalate", realLine(t, "escalate", "apply refused: ")), StateFailed, "", false,
		},
		{
			"moved main goes back to ready", "ready",
			addEvent(ready, "dispatch", realLine(t, "dispatch", "apply: main moved")), StateWaiting, NoteReady, false,
		},
		{
			"applied and done", "done",
			addEvent(addEvent(applying, "dispatch", realLine(t, "dispatch", "apply: writing onto ")),
				"merge", realLine(t, "merge", "applied ")), StateDone, "", true,
		},
		{
			"writing onto does not start the land", "working",
			addEvent(ready, "dispatch", realLine(t, "dispatch", "apply: writing onto ")), StateWaiting, "", false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stages := Stages("one-shot", tc.status, tc.events)
			land := stageNamed(stages, "land")
			if land.State != tc.wantState || land.Note != tc.wantNote {
				t.Errorf("land stage %+v, want state %q note %q", land, tc.wantState, tc.wantNote)
			}
			if !tc.wantAllDone {
				return
			}
			for _, st := range stages {
				if st.State != StateDone {
					t.Errorf("stage %+v, want done", st)
				}
			}
		})
	}
}

// stageTimeBase is 10:00 on the day of the stage-time tests; every time in
// them is that base plus some seconds.
var stageTimeBase = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)

// secs is the stage-time base plus n seconds.
func secs(n int) time.Time { return stageTimeBase.Add(time.Duration(n) * time.Second) }

// timed is one event of a stage-time test: the fixture line of that kind and
// prefix, at secs(sec).
type timed struct {
	kind, prefix string
	sec          int
}

// timeline numbers the steps from 1 and stamps their times.
func timeline(t *testing.T, steps ...timed) []ledger.Event {
	t.Helper()
	out := make([]ledger.Event, 0, len(steps))
	for i, s := range steps {
		out = append(out, ledger.Event{
			ID:   int64(i + 1),
			Kind: s.kind,
			Line: realLine(t, s.kind, s.prefix),
			Time: secs(s.sec).Format(time.RFC3339),
		})
	}
	return out
}

// withoutTimes is events with the same ledger time text on every event.
func withoutTimes(events []ledger.Event, text string) []ledger.Event {
	out := slices.Clone(events)
	for i := range out {
		out[i].Time = text
	}
	return out
}

// zeroTimes is stages with every Start and End zeroed.
func zeroTimes(stages []Stage) []Stage {
	out := slices.Clone(stages)
	for i := range out {
		out[i].Start, out[i].End = time.Time{}, time.Time{}
	}
	return out
}

// checkSpan checks the Start and End of one stage.
func checkSpan(t *testing.T, stages []Stage, name string, start, end time.Time) {
	t.Helper()
	s := stageNamed(stages, name)
	if !s.Start.Equal(start) || !s.End.Equal(end) {
		t.Errorf("%s stage starts %v ends %v, want starts %v ends %v", name, s.Start, s.End, start, end)
	}
}

// TestStageTimesOneShot: a one-shot task's write, test and land get the times
// of the events that changed them.
func TestStageTimesOneShot(t *testing.T) {
	events := timeline(t,
		timed{"dispatch", "worker ", 0},
		timed{"report", "", 912},
		timed{"test", "pass: ", 1032},
		timed{"merge", "landed ", 1080},
	)
	stages := Stages("one-shot", "done", events)
	checkSpan(t, stages, "write", secs(0), secs(912))
	checkSpan(t, stages, "test", secs(912), secs(1032))
	checkSpan(t, stages, "land", time.Time{}, secs(1080))
}

// TestStageTimesReviewedFixVerify: review, fix and verify carry the times of
// their own events, and the test stage restarts on the report that follows a
// fix, so it never spans the review.
func TestStageTimesReviewedFixVerify(t *testing.T) {
	t.Run("one round", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "pass: ", 720},
			timed{"dispatch", "reviewer ", 1200},
			timed{"verdict", "VERDICT: blocking", 2100},
			timed{"dispatch", "fix: re-prompted the worker with the review findings", 2160},
			timed{"report", "", 3000},
			timed{"test", "pass: ", 3120},
			timed{"dispatch", "verification reviewer ", 3180},
			// The fixture has no verify OK row; a blocking verify ends the stage
			// through the same call.
			timed{"verdict", "verify: VERDICT: blocking", 3600},
		)
		stages := Stages("reviewed", "working", events)
		checkSpan(t, stages, "review", secs(1200), secs(2100))
		checkSpan(t, stages, "fix", secs(2160), secs(3000))
		checkSpan(t, stages, "test", secs(3000), secs(3120))
		checkSpan(t, stages, "verify", secs(3180), secs(3600))
	})

	t.Run("second fix dispatch keeps the first start", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "fail: ", 720},
			timed{"dispatch", "fix: re-prompted the worker with the failing test output", 2160},
			timed{"dispatch", "fix: re-prompted the worker with the failing test output", 2400},
			timed{"report", "", 3000},
		)
		stages := Stages("one-shot", "working", events)
		checkSpan(t, stages, "fix", secs(2160), secs(3000))
	})

	t.Run("fix after review runs again", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "fail: ", 720},
			timed{"dispatch", "fix: re-prompted the worker with the failing test output", 900},
			timed{"report", "", 1200},
			timed{"test", "pass: ", 1260},
			timed{"dispatch", "reviewer ", 1320},
			timed{"verdict", "VERDICT: blocking", 1500},
			timed{"dispatch", "fix: re-prompted the worker with the review findings", 1560},
		)
		stages := Stages("reviewed", "working", events)
		checkSpan(t, stages, "fix", secs(1560), time.Time{})
	})
}

// TestStageTimesRunningAndStopped: a running stage has a start and no end, and
// the events after the last real escalate of a stopped task give no time.
func TestStageTimesRunningAndStopped(t *testing.T) {
	t.Run("running review", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "pass: ", 720},
			timed{"dispatch", "reviewer ", 1200},
		)
		stages := Stages("reviewed", "working", events)
		checkSpan(t, stages, "review", secs(1200), time.Time{})
	})

	t.Run("running apply", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "pass: ", 720},
			timed{"merge", "ready: ", 800},
			timed{"dispatch", "apply: onto ", 3600},
		)
		stages := Stages("one-shot", "working", events)
		checkSpan(t, stages, "land", secs(3600), time.Time{})
	})

	t.Run("stopped skips the events after its escalate", func(t *testing.T) {
		events := timeline(t,
			timed{"dispatch", "worker ", 0},
			timed{"report", "", 600},
			timed{"test", "fail: ", 720},
			timed{"escalate", "test failed twice", 900},
			timed{"test", "pass: ", 1200},
			timed{"dispatch", "resume: ", 1260},
		)
		stages := Stages("one-shot", "stopped", events)
		checkSpan(t, stages, "write", secs(0), secs(600))
		checkSpan(t, stages, "test", secs(600), secs(720))
	})
}

// TestStageTimesNoEventTime: an event without a usable time gives no time, and
// it changes no state or note.
func TestStageTimesNoEventTime(t *testing.T) {
	timedList := timeline(t,
		timed{"dispatch", "worker ", 0},
		timed{"report", "", 600},
		timed{"test", "fail: ", 720},
		timed{"dispatch", "fix: re-prompted the worker with the failing test output", 900},
		timed{"report", "", 1200},
		timed{"test", "pass: ", 1260},
		timed{"dispatch", "reviewer ", 1320},
		timed{"verdict", "VERDICT: OK", 1500},
		timed{"merge", "landed ", 1560},
	)
	want := Stages("reviewed", "working", timedList)
	if !slices.ContainsFunc(want, func(s Stage) bool { return !s.Start.IsZero() }) {
		t.Fatal("the timed list gave no start time")
	}
	for _, text := range []string{"", "not a time"} {
		got := Stages("reviewed", "working", withoutTimes(timedList, text))
		if !slices.Equal(got, zeroTimes(want)) {
			t.Errorf("time %q: stages %+v, want %+v", text, got, zeroTimes(want))
		}
		for _, s := range got {
			if !s.Start.IsZero() || !s.End.IsZero() {
				t.Errorf("time %q: stage %+v has a time", text, s)
			}
		}
	}
}
