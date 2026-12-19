package flow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// claudeReviewer adds a claude reviewer harness that takes a model and starts
// as fake-claude, the reviewer lane the seat-home tests use.
func claudeReviewer(e *env) {
	e.deps.Harnesses["claude"] = harness.Harness{
		Name:       "claude",
		Cmd:        "fake-claude",
		ModelArgs:  []string{"--model", "{model}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

// reviewerHomeEnv is claudeEnv with the claude reviewer harness and the other
// lane: the writer runs on fake, the reviewer on claude/opus.
func reviewerHomeEnv(t *testing.T) env {
	t.Helper()
	e := claudeEnv(t)
	withOther(&e)
	claudeReviewer(&e)
	return e
}

// reviewedClaudeReq is a reviewed-tier request whose reviewer pane is claude.
func reviewedClaudeReq() Request {
	r := reviewedReq()
	r.Reviewer = Lane{Harness: "claude", Model: "opus"}
	r.ReviewerSeat = "doc-reviewer"
	return r
}

// launchedArgvs returns the argv of the launches whose prompt carries the
// reviewer marker, and of the launches that do not, in launch order.
func launchedArgvs(e env) (reviewer, other [][]string) {
	for _, argv := range e.herdr.argvs {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewer = append(reviewer, argv)
			continue
		}
		other = append(other, argv)
	}
	return reviewer, other
}

func TestReviewerLaunchCarriesSeatClaudeHome(t *testing.T) {
	e := reviewerHomeEnv(t)
	var asked []string
	e.deps.ReviewerClaudeHome = func(seat string) (string, error) {
		asked = append(asked, seat)
		if seat == "doc-reviewer" {
			return "/profiles/rev home", nil
		}
		return "", nil
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedClaudeReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	reviewer, other := launchedArgvs(e)
	if len(reviewer) != 1 || len(other) != 1 {
		t.Fatalf("launches = %d reviewer, %d other; want one each", len(reviewer), len(other))
	}
	want := []string{"env", "TMPDIR=" + wantScratchDir(e, id), "CLAUDE_CONFIG_DIR=/profiles/rev home", "fake-claude"}
	if len(reviewer[0]) < len(want) || !reflect.DeepEqual(reviewer[0][:len(want)], want) {
		t.Fatalf("reviewer argv = %q, want prefix %q", reviewer[0], want)
	}
	for _, a := range other[0] {
		if strings.HasPrefix(a, "CLAUDE_CONFIG_DIR=") {
			t.Fatalf("the writer got %q: %q", a, other[0])
		}
	}
	if len(asked) != 1 || asked[0] != "doc-reviewer" {
		t.Fatalf("home asked for %q, want one read of doc-reviewer", asked)
	}
}

// TestBriefRoundUsesRunReviewerSeatHome is the T-721 case: a doc-writer run
// whose brief round is claude. The brief pane runs with the run's reviewer
// seat's profile, never with the ledger role of the brief round.
func TestBriefRoundUsesRunReviewerSeatHome(t *testing.T) {
	e := claudeEnv(t)
	withOther(&e)
	claudeReviewer(&e)
	var asked []string
	e.deps.ReviewerClaudeHome = func(seat string) (string, error) {
		asked = append(asked, seat)
		if seat == "doc-reviewer" {
			return "/profiles/rev home", nil
		}
		return "", nil
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	r := briefReq()
	r.ReviewerSeat = "doc-reviewer"
	r.BriefReviewer = Lane{Harness: "claude", Model: "opus"}
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, r); err != nil {
		t.Fatalf("Run: %v", err)
	}
	reviewer, _ := launchedArgvs(e)
	if len(reviewer) != 1 {
		t.Fatalf("reviewer launches = %d, want the brief round only", len(reviewer))
	}
	argv := reviewer[0]
	if len(argv) < 4 || argv[0] != "env" || !strings.HasPrefix(argv[1], "TMPDIR=") || argv[2] != "CLAUDE_CONFIG_DIR=/profiles/rev home" || argv[3] != "fake-claude" {
		t.Fatalf("brief argv = %q, want env TMPDIR=... CLAUDE_CONFIG_DIR=/profiles/rev home fake-claude", argv)
	}
	if len(asked) != 1 || asked[0] != "doc-reviewer" {
		t.Fatalf("home asked for %q, want doc-reviewer and never the brief seat", asked)
	}
}

func TestReviewerLaunchWithoutHomeIsUnchanged(t *testing.T) {
	cases := []struct {
		name string
		fn   func(seat string) (string, error)
	}{
		{"no func", nil},
		{"empty home", func(string) (string, error) { return "", nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// WATCHHOME, D-2809: with neither a seat profile nor a process
			// CLAUDE_CONFIG_DIR the pane keeps its own environment.
			t.Setenv("CLAUDE_CONFIG_DIR", "")
			e := reviewerHomeEnv(t)
			e.deps.ReviewerClaudeHome = c.fn
			e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
			id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedClaudeReq())
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			reviewer, _ := launchedArgvs(e)
			if len(reviewer) != 1 {
				t.Fatalf("reviewer launches = %d, want 1", len(reviewer))
			}
			want := []string{"env", "TMPDIR=" + wantScratchDir(e, id), "fake-claude"}
			argv := reviewer[0]
			if len(argv) < len(want) || !reflect.DeepEqual(argv[:len(want)], want) {
				t.Fatalf("reviewer argv = %q, want prefix %q", argv, want)
			}
		})
	}
}

// TestReviewerNonClaudeLaunchGetsNoProfile: a pi, codex or opencode reviewer
// keeps its own environment, as the writer does.
func TestReviewerNonClaudeLaunchGetsNoProfile(t *testing.T) {
	e := reviewerHomeEnv(t)
	e.deps.ReviewerClaudeHome = func(string) (string, error) { return "/profiles/rev home", nil }
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	r := reviewedClaudeReq()
	r.Reviewer = Lane{Harness: "other", Model: "rev-model"}
	if _, err := Run(context.Background(), e.deps, e.repo, e.project, r); err != nil {
		t.Fatalf("Run: %v", err)
	}
	reviewer, _ := launchedArgvs(e)
	if len(reviewer) != 1 {
		t.Fatalf("reviewer launches = %d, want 1", len(reviewer))
	}
	for _, a := range reviewer[0] {
		if strings.HasPrefix(a, "CLAUDE_CONFIG_DIR=") {
			t.Fatalf("the non-claude reviewer got %q: %q", a, reviewer[0])
		}
	}
}

func TestReviewerHomeReadErrorStopsOutside(t *testing.T) {
	e := reviewerHomeEnv(t)
	e.deps.ReviewerClaudeHome = func(string) (string, error) {
		return "", errors.New("ledger is locked")
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedClaudeReq())
	if err == nil {
		t.Fatal("Run succeeded; want the home read error to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %v, want outside", got)
	}
	escalate := eventLines(t, e.led, id, "escalate")
	if len(escalate) != 1 || !strings.Contains(escalate[0], "read the claude home of doc-reviewer") {
		t.Fatalf("escalate = %q, want the claude home read named", escalate)
	}
	if reviewer, _ := launchedArgvs(e); len(reviewer) != 0 {
		t.Fatalf("reviewer launches = %d, want none", len(reviewer))
	}
	if e.herdr.panes != 1 {
		t.Fatalf("panes = %d, want the writer's only", e.herdr.panes)
	}
}

func TestReviewerAPIErrorReadsSeatHome(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	claudeReviewer(&e)
	withHome := make(chan string, 4)
	e.deps.ReviewerClaudeHome = func(string) (string, error) { return "/profiles/rev home", nil }
	e.deps.ReviewerAPIErrorIn = func(home, harness, dir string, since time.Time) (APIRecord, bool, error) {
		select {
		case withHome <- home:
		default:
		}
		return APIRecord{ID: "e1", Status: 403, Code: "forbidden"}, true, nil
	}
	e.herdr.onRun = reviewerSilent(e)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedClaudeReq())
	if err == nil {
		t.Fatal("Run succeeded; want the provider error to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	select {
	case got := <-withHome:
		if got != "/profiles/rev home" {
			t.Fatalf("API read home = %q, want the seat home", got)
		}
	default:
		t.Fatal("ReviewerAPIErrorIn was never called")
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %v, want outside", got)
	}
}
