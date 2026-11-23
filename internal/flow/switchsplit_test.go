package flow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// splitLaneLine is the split line of a switch split on beta/m-b with the split
// tests' counts: 512 changed lines over beta's cap 400, A 300 lines, B 212.
const splitLaneLine = "lane review beta/m-b split: 512 changed lines over cap 400; A 300 lines in 1 files, B 212 lines in 1 files"

// splitStopRun runs a reviewed task whose review moves off alpha/m-a and whose
// alternative is over the cap, and fails unless the stop names want and the
// alternative never started.
func splitStopRun(t *testing.T, e env, bl *blockLanes, want string) {
	t.Helper()
	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err == nil {
		t.Fatal("Run succeeded; want the no-lane-left stop")
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)
	if slices.Contains(bl.launched, "beta/m-b") {
		t.Fatalf("launched = %v, want the over-cap alternative never started", bl.launched)
	}
}

func TestSwitchSplitAfterLiveBlock(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the primary then both parts on the alternative %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
		splitLaneLine,
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the switch line then the split line %q", got, want)
	}
	var parts []string
	for _, line := range eventLines(t, e.led, id, "dispatch") {
		if strings.HasPrefix(line, "reviewer part ") {
			parts = append(parts, line)
		}
	}
	if len(parts) != 2 ||
		!strings.HasPrefix(parts[0], "reviewer part A beta/m-b pane ") ||
		!strings.HasPrefix(parts[1], "reviewer part B beta/m-b pane ") {
		t.Fatalf("part dispatches = %q, want part A then part B on beta", parts)
	}
	if got, want := eventLines(t, e.led, id, "verdict"), []string{"VERDICT: OK"}; !slices.Equal(got, want) {
		t.Fatalf("verdict events = %q, want one combined verdict %q", got, want)
	}
	if e.git.changedLinesCalls != 2 {
		t.Fatalf("ChangedLines calls = %d, want the stage start and nextReviewLane", e.git.changedLinesCalls)
	}
	if e.git.linesByFileCalls != 1 {
		t.Fatalf("ChangedLinesByFile calls = %d, want one", e.git.linesByFileCalls)
	}
}

func TestSwitchSplitAfterStoredBlock(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts on the alternative %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
		splitLaneLine,
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the skip, the switch and the split %q", got, want)
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 0 {
		t.Fatalf("escalate events = %q, want none", got)
	}
}

func TestSwitchSplitAfterIdle(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := idleLanesEnv(t, bl)
	withCaps(&e, map[string]int{"m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the idle lane then both parts on the alternative %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a -> beta/m-b: reviewer idle twice (stall after 50ms)",
		splitLaneLine,
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the idle switch then the split line %q", got, want)
	}
}

func TestSwitchSplitWholeFitWins(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-c": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneC, laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the uncapped lane that covers the whole diff %v", bl.launched, want)
	}
	for _, line := range eventLines(t, e.led, id, "lane") {
		if strings.Contains(line, " split: ") {
			t.Fatalf("lane events = %q, want no split line when one lane covers the diff", eventLines(t, e.led, id, "lane"))
		}
	}
	if e.git.linesByFileCalls != 0 {
		t.Fatalf("ChangedLinesByFile calls = %d, want none", e.git.linesByFileCalls)
	}
}

func TestSwitchSplitNotWeighed(t *testing.T) {
	cases := []struct {
		name    string
		exclude []Lane
		setup   func(s *reviewStep)
	}{
		{name: "no caps", setup: func(s *reviewStep) { s.caps = nil }},
		{name: "split already planned", setup: func(s *reviewStep) {
			s.split = &reviewSplit{
				a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
				b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
				larger: 300,
			}
		}},
		{name: "over-cap waiver", setup: func(s *reviewStep) { s.req.ReviewerOverCap = "D-9" }},
		{name: "every untried lane off", setup: func(s *reviewStep) {
			s.off = func(string, time.Time) (string, bool) { return "Mon-Fri 13:00-17:00 +00:00", true }
		}},
		{name: "no untried lane", exclude: []Lane{laneB}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := blockEnv(t, &blockLanes{})
			e.git.linesByFile = splitFileLines()
			s := splitStep(t, e, blockReq(laneB), nil, map[string]int{"m-b": 400})
			if c.setup != nil {
				c.setup(&s)
			}
			lane, split, line, noSplit, ok := e.deps.switchSplit(s, c.exclude)
			if ok || split != nil || line != "" || noSplit != "" {
				t.Fatalf("switchSplit = (%s, %v, %q, %q, %v), want not weighed with no reason",
					laneID(lane), split, line, noSplit, ok)
			}
			if e.git.linesByFileCalls != 0 {
				t.Fatalf("ChangedLinesByFile calls = %d, want none when no split is weighed", e.git.linesByFileCalls)
			}
		})
	}
}

func TestSwitchSplitNoSplitStopText(t *testing.T) {
	const why = "no split: the larger part has 300 changed lines and no free lane's cap covers it"
	t.Run("no lane started", func(t *testing.T) {
		bl := &blockLanes{}
		e := blockEnv(t, bl)
		withCaps(&e, map[string]int{"m-b": 100})
		e.git.changedLines = 512
		e.git.linesByFile = splitFileLines()
		at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")

		splitStopRun(t, e, bl, "no reviewer lane started: alpha/m-a skipped by the provider block of "+
			blockAt(at)+" (usage_limit_reached); not picked: beta/m-b (changed-line cap or not_during); "+
			why+"; worktree kept")
	})
	t.Run("a lane tried", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
		e := blockEnv(t, bl)
		withCaps(&e, map[string]int{"m-b": 100})
		e.git.changedLines = 512
		e.git.linesByFile = splitFileLines()

		splitStopRun(t, e, bl, "provider error: usage_limit_reached; "+why+
			"; no reviewer lane left (tried: alpha/m-a); worktree kept")
	})
	t.Run("idle", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
		e := idleLanesEnv(t, bl)
		withCaps(&e, map[string]int{"m-b": 100})
		e.git.changedLines = 512
		e.git.linesByFile = splitFileLines()

		splitStopRun(t, e, bl, "stalled: reviewer idle for 50ms after the interrupt; "+why+
			"; no reviewer lane left (tried: alpha/m-a); worktree kept")
	})
	t.Run("per-file count fails", func(t *testing.T) {
		bl := &blockLanes{blocked: map[string]bool{"alpha": true}}
		e := blockEnv(t, bl)
		withCaps(&e, map[string]int{"m-b": 100})
		e.git.changedLines = 512
		e.git.linesByFileErr = errors.New("boom")

		splitStopRun(t, e, bl, "provider error: usage_limit_reached; "+
			"no split: count the changed lines per file: boom; no reviewer lane left (tried: alpha/m-a); worktree kept")
	})
}

func TestSwitchSplitVerifyKeepsLane(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true}, first: blockVerdict, second: verifyOK}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts then the verification on beta %v", bl.launched, want)
	}
	if e.git.changedLinesCalls != 2 {
		t.Fatalf("ChangedLines calls = %d, want the stage start and nextReviewLane, none at the verification", e.git.changedLinesCalls)
	}
}

func TestSwitchSplitPartBlockMovesOn(t *testing.T) {
	bl := &blockLanes{blocked: map[string]bool{"alpha": true, "beta": true}}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-b": 400, "m-c": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a", "beta/m-b", "gamma/m-c", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts redone on gamma after beta blocked %v", bl.launched, want)
	}
	lanes := eventLines(t, e.led, id, "lane")
	var splits int
	for _, line := range lanes {
		if strings.Contains(line, " split: ") {
			splits++
		}
	}
	if splits != 1 {
		t.Fatalf("lane events = %q, want exactly one split line", lanes)
	}
	if want := "lane review beta/m-b -> gamma/m-c: provider blocked (usage_limit_reached)"; !slices.Contains(lanes, want) {
		t.Fatalf("lane events = %q, want the switch after beta's block %q", lanes, want)
	}
}
