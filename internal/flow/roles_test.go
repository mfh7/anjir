package flow

import (
	"context"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/assets"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestRolesFollowTheProject: a project whose reviewer role names another seat
// records that seat on the reviewer run, and the stored rolesOf reads the four
// roles from the project's data.
func TestRolesFollowTheProject(t *testing.T) {
	isolateHome(t)
	p := config.Project{
		Seats: map[string]config.SeatOverride{"alt-reviewer": {Position: "R", Duties: "d", Does: "review"}},
		Roles: assets.Roles{Reviewer: "alt-reviewer"},
	}
	if got := rolesOf(p); got != (Roles{Writer: "code-writer", Reviewer: "alt-reviewer", Spec: "spec-writer", Plan: "plan-writer"}) {
		t.Fatalf("rolesOf = %+v", got)
	}
	e := newEnv(t)
	withOther(&e)
	e.project.Seats, e.project.Roles = p.Seats, p.Roles
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[0].Role != "code-writer" || runs[1].Role != "alt-reviewer" {
		t.Fatalf("runs = %+v, want the writer seat then the reviewer role's seat", runs)
	}
}

// TestEmptyTextRuleIsAnError: a rule that the run's prompts use must be set;
// the error names the field. A rule the tier never uses may be empty.
func TestEmptyTextRuleIsAnError(t *testing.T) {
	isolateHome(t)
	full := ruled(Request{})
	cases := []struct {
		name   string
		mutate func(*Request)
		want   string
	}{
		{"writer, one-shot", func(r *Request) { r.WriterTextRule = "" }, "WriterTextRule"},
		{"reviewer, reviewed", func(r *Request) { r.Tier = TierReviewed; r.ReviewerTextRule = "" }, "ReviewerTextRule"},
		{"reviewer, spec", func(r *Request) { r.Tier = TierSpec; r.ReviewerTextRule = "" }, "ReviewerTextRule"},
		{"spec, spec", func(r *Request) { r.Tier = TierSpec; r.SpecTextRule = "" }, "SpecTextRule"},
		{"plan, spec", func(r *Request) { r.Tier = TierSpec; r.PlanTextRule = "" }, "PlanTextRule"},
		{"spec rule, one-shot", func(r *Request) { r.SpecTextRule, r.PlanTextRule, r.ReviewerTextRule = "", "", "" }, ""},
		{"plan rule, reviewed", func(r *Request) { r.Tier = TierReviewed; r.SpecTextRule, r.PlanTextRule = "", "" }, ""},
	}
	for _, c := range cases {
		r := full
		c.mutate(&r)
		err := validateRules(r)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: unexpected error %v", c.name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error = %v, want one naming %s", c.name, err, c.want)
		}
	}
}

// TestResumeFillsRulesFromTheProject: a stored request with an empty rule takes
// the project's rule of that seat; a rule the request holds is kept.
func TestResumeFillsRulesFromTheProject(t *testing.T) {
	isolateHome(t)
	p := config.Project{SeatDefaults: assets.Defaults{
		Write:  assets.DefaultKeys{TextRule: "PROJECT WRITE"},
		Review: assets.DefaultKeys{TextRule: "PROJECT REVIEW"},
	}}
	var d Deps
	got := d.withProjectRules(p, Request{ReviewerTextRule: "KEPT"})
	if got.WriterTextRule != "PROJECT WRITE" || got.ReviewerTextRule != "KEPT" || got.SpecTextRule != "PROJECT WRITE" || got.PlanTextRule != "PROJECT WRITE" {
		t.Errorf("rules = %q, %q, %q, %q", got.WriterTextRule, got.ReviewerTextRule, got.SpecTextRule, got.PlanTextRule)
	}
	if got := d.withProjectRules(p, Request{}); got.ReviewerTextRule != "PROJECT REVIEW" {
		t.Errorf("reviewer rule = %q", got.ReviewerTextRule)
	}
}

// TestPromptsTakeTheirOwnRule: the worker, spec and plan prompts carry the rule
// they are given and no other; the flow adds no sentence of its own.
func TestPromptsTakeTheirOwnRule(t *testing.T) {
	isolateHome(t)
	a := promptAgent("/bin/anjir2", "T-7")
	for name, p := range map[string]string{
		"worker":   workerPrompt("", "RULE-W", "do x", a, nil),
		"spec":     specPrompt("spec-writer", "", "RULE-W", "do x", a, nil),
		"plan":     planPrompt("plan-writer", "", "RULE-W", "do x", a, nil),
		"reviewer": reviewerPrompt("", "RULE-W", "do x", a, "main", nil, "a | 1 +"),
		"verify":   verifyPrompt("", "RULE-W", "do x", a, "main", nil, "a | 1 +", "found"),
	} {
		if !strings.Contains(p, "RULE-W") || strings.Contains(p, "Use antislop") {
			t.Errorf("%s prompt: rule missing or a fixed sentence present", name)
		}
	}
}

// TestReviewerRunRecordsTheTasksReviewerSeat: a request that names its own
// reviewer seat has that seat recorded on the reviewer run, not the role's.
func TestReviewerRunRecordsTheTasksReviewerSeat(t *testing.T) {
	isolateHome(t)
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := reviewedReq()
	r.ReviewerSeat = "own-reviewer"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "own-reviewer" {
		t.Fatalf("runs = %+v, want the reviewer run in own-reviewer", runs)
	}
}

// TestResumeFillsReviewerSeatFromTheProject: a stored request without a
// ReviewerSeat takes the seat its writer seat names, else the reviewer role; a
// request that has one keeps it. The filled seat is the one a stored review run
// resumes in, under the review report role.
func TestResumeFillsReviewerSeatFromTheProject(t *testing.T) {
	isolateHome(t)
	p := config.Project{
		Seats: map[string]config.SeatOverride{
			"own-writer":   {Position: "W", Duties: "d", Does: config.DoesWrite, Reviewer: "own-reviewer"},
			"own-reviewer": {Position: "R", Duties: "d", Does: config.DoesReview},
			"plain-writer": {Position: "W", Duties: "d", Does: config.DoesWrite},
		},
	}
	var d Deps
	own := d.withProjectRules(p, Request{Seat: "own-writer"})
	if own.ReviewerSeat != "own-reviewer" {
		t.Errorf("writer seat with a reviewer key: ReviewerSeat = %q, want own-reviewer", own.ReviewerSeat)
	}
	if got := d.reviewerSeat(own); got != "own-reviewer" {
		t.Errorf("run record and pane label seat = %q, want own-reviewer", got)
	}
	run := ledger.Run{ID: 1, Role: "own-reviewer"}
	if stage, role, reason := resumableRole(run, d.writerSeat(own), d.reviewerSeat(own)); stage != StageReviewer || role != reviewerReportRole {
		t.Errorf("stored review run resumes as stage %v role %q (%s), want the reviewer stage and role", stage, role, reason)
	}
	plain := d.withProjectRules(p, Request{Seat: "plain-writer"})
	if want := p.Role(config.RoleReviewer); plain.ReviewerSeat != want || want == "" {
		t.Errorf("writer seat without a reviewer key: ReviewerSeat = %q, want %q", plain.ReviewerSeat, want)
	}
	if kept := d.withProjectRules(p, Request{Seat: "own-writer", ReviewerSeat: "stored"}); kept.ReviewerSeat != "stored" {
		t.Errorf("stored ReviewerSeat = %q, want stored", kept.ReviewerSeat)
	}
}

// TestResumeRuleFollowsTheRetainedReviewerSeat: a stored ReviewerSeat with an
// empty rule takes that seat's rule, not the rule of the reviewer the writer
// names now.
func TestResumeRuleFollowsTheRetainedReviewerSeat(t *testing.T) {
	isolateHome(t)
	p := config.Project{Seats: map[string]config.SeatOverride{
		"w":     {Position: "W", Duties: "d", Does: config.DoesWrite, Reviewer: "rev-b"},
		"rev-a": {Position: "A", Duties: "d", Does: config.DoesReview, TextRule: "RULE A"},
		"rev-b": {Position: "B", Duties: "d", Does: config.DoesReview, TextRule: "RULE B"},
	}}
	var d Deps
	got := d.withProjectRules(p, Request{Seat: "w", ReviewerSeat: "rev-a"})
	if got.ReviewerSeat != "rev-a" || got.ReviewerTextRule != "RULE A" {
		t.Errorf("seat %q rule %q, want rev-a and RULE A", got.ReviewerSeat, got.ReviewerTextRule)
	}
}
